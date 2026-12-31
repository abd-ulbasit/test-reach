//go:build linux && (arm64 || amd64)

package trace

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"testreach/internal/record"
	"testreach/internal/trace/isa"
)

// probe reads the arguments of a function at each of its calls.
type probe func(t *tracer, sp *space, c *isa.CPU)

// probeFor gives the probe for a function, if its arguments matter.
func probeFor(names []string) probe {
	for _, n := range names {
		// Exact names: an ".abi0" wrapper takes its arguments on the stack.
		switch n {
		case "syscall.Getenv", "runtime.gogetenv":
			return envByName
		case "syscall.Environ":
			// syscall.runtime_envs only fills the package's copy once at start; Environ is
			// the call by which a program gets the whole list.
			return envAll
		case "reflect.typesByString":
			return typeByName
		case "reflect.typelinks", "reflect.compiledTypelinks":
			return typeList
		case "runtime.funcline1":
			return lineLookup
		}
	}
	return nil
}

// lineLookup: funcline1(f funcInfo, targetpc uintptr, strict bool). funcInfo is two words,
// so targetpc is the third argument. An inlined function's lines are in the table of the
// function that holds the address, which is the one noted.
func lineLookup(_ *tracer, sp *space, c *isa.CPU) {
	ix := sp.prog.ix
	if i := ix.At(hostArch.Arg(c, 2) - sp.bias); i >= 0 {
		sp.proc.Line(ix.Funcs[i].Names...)
	}
}

// typeByName: reflect can find a type by its name, with nothing in the code pointing at it.
func typeByName(_ *tracer, sp *space, c *isa.CPU) {
	name, err := goString(sp, hostArch.Arg(c, 0), hostArch.Arg(c, 1))
	if err != nil {
		if sp.ending() {
			return
		}
		sp.proc.Stick("a type was asked for by name, which could not be read: %v", err)
		return
	}
	sp.proc.Type(name)
}

// typeList: a program can also go through the list of all types itself, and then nobody sees
// which name it looks for. reflect.typesByString does it too, and its own probe has the name.
func typeList(_ *tracer, sp *space, c *isa.CPU) {
	from, ok := linkRegister(c)
	if !ok { // the way back is on top of the stack
		from, _ = load(sp.mem, c.SP)
	}
	ix := sp.prog.ix
	if i := ix.At(from - sp.bias); i >= 0 && slices.Contains(ix.Funcs[i].Names, "reflect.typesByString") {
		return
	}
	sp.proc.Type("*")
}

func envByName(_ *tracer, sp *space, c *isa.CPU) {
	name, err := goString(sp, hostArch.Arg(c, 0), hostArch.Arg(c, 1))
	all, err2 := environment(sp)
	if err != nil || err2 != nil {
		if sp.ending() {
			return
		}
		sp.proc.Stick("an environment variable was asked for but could not be read: %v %v", err, err2)
		return
	}
	if name == "" {
		return
	}
	value := ""
	if i := slices.IndexFunc(all, func(s string) bool { return strings.HasPrefix(s, name+"=") }); i >= 0 {
		value = hash([]byte(all[i][len(name)+1:]))
	}
	sp.proc.Env(record.EnvRead{Name: name, Value: value})
}

func envAll(_ *tracer, sp *space, _ *isa.CPU) {
	all, err := environment(sp)
	if err != nil {
		if sp.ending() {
			return
		}
		sp.proc.Stick("the environment was read but could not be copied: %v", err)
		return
	}
	sp.proc.Env(record.EnvRead{Name: "*", Value: hash([]byte(strings.Join(all, "\x00")))})
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func goString(sp *space, ptr, n uint64) (string, error) {
	if n > 1<<16 {
		n = 1 << 16
	}
	b := make([]byte, n)
	if n == 0 {
		return "", nil
	}
	_, err := read(sp.mem, ptr, b)
	return string(b), err
}

// environment is the program's own list: syscall's copy, which Setenv changes, or the
// runtime's if syscall has not made one.
func environment(sp *space) ([]string, error) {
	for _, v := range []string{"syscall.envs", "runtime.envs"} {
		a := sp.prog.ix.Vars[v]
		if a == 0 {
			continue
		}
		ptr, err := load(sp.mem, a+sp.bias)
		if err != nil {
			return nil, err
		}
		n, err := load(sp.mem, a+sp.bias+8)
		if err != nil || ptr == 0 || n > 1<<16 {
			if err != nil {
				return nil, err
			}
			continue
		}
		b := make([]byte, 16*n)
		if _, err := read(sp.mem, ptr, b); err != nil {
			return nil, err
		}
		var out []string
		for i := range n {
			s, err := goString(sp, le(b[16*i:]), le(b[16*i+8:]))
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, nil
}
