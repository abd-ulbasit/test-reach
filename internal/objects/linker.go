package objects

// Runs the go tool link and reads what it says.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"testreach/internal/textid"
)

type keptNames map[string]bool

type linked struct {
	keptNames
	functions []string // functions in the linked program's symbol table
}

func link(p *Program, in Input) (*linked, error) {
	dir, err := os.MkdirTemp(in.TmpDir, "reach-link")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	var cfg strings.Builder
	for _, a := range in.Deps {
		fmt.Fprintf(&cfg, "packagefile %s=%s\n", a.Pkg, a.File)
	}
	cfgFile, bin := filepath.Join(dir, "importcfg"), filepath.Join(dir, "program")
	if err := os.WriteFile(cfgFile, []byte(cfg.String()), 0o600); err != nil {
		return nil, err
	}
	// Build information is left out, so that it cannot differ between versions. The module
	// list is compared on its own.
	args := []string{"tool", "link", "-importcfg", cfgFile, "-buildmode=exe", "-w", "-buildid=reach", "-X=runtime.godebugDefault=" + in.GoDebug, "-dumpdep", "-o", bin}
	// The caller's flags, except that the symbol table stays: we read it, and -s changes
	// nothing else.
	cmd := exec.Command(in.Go, append(append(args, in.LdFlags...), "-s=false", in.Main)...)
	cmd.Env = in.Env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	res := &linked{keptNames: keptNames{}}
	parseErr := res.parse(out, p)
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("go tool link: %w: %s", err, stderr.String())
	}
	if parseErr != nil {
		return nil, parseErr
	}
	if res.functions, err = elfFunctions(bin); err != nil {
		return nil, fmt.Errorf("reading the linked program: %w", err)
	}
	if err := sameFunctions(bin, in); err != nil {
		return nil, err
	}
	id, err := BuildID(in.Go, in.Env, in.Program)
	if err != nil {
		return nil, err
	}
	if p.SHA256, p.Body, err = hashes(in.Program, id); err != nil {
		return nil, err
	}
	return res, nil
}

// sameFunctions checks that our link made the program the go command made. Everything we say
// about the program is read from our link.
func sameFunctions(ours string, in Input) error {
	a, err := textid.Of(ours)
	if err != nil {
		return fmt.Errorf("identifying the program we linked: %w", err)
	}
	b, err := textid.Of(in.Symbols)
	if err != nil {
		return fmt.Errorf("identifying the program the go command built: %w", err)
	}
	if a != b {
		return fmt.Errorf("our link of %s is another program: its functions give %s, those of %s as the go command built it give %s", in.Root, a, in.Symbols, b)
	}
	return nil
}

// The linker writes its marks behind a name: one space, then every mark with nothing between.
var dumpFlags = []string{"<UsedInIface>", "<ReflectMethod>"}

func stripFlags(name string) string {
	for again := true; again; {
		again = false
		for _, f := range dumpFlags {
			if s, ok := strings.CutSuffix(name, f); ok {
				name, again = s, true
			}
		}
	}
	return strings.TrimSuffix(name, " ")
}

// splitEdge cuts one "from -> to" line of the linker. Names can hold the arrow: an unnamed
// struct type is named with its field tags, as quoted text. So only an arrow outside quotes
// parts two names, and the line is read only if there is exactly one and every quote closes.
func splitEdge(line string) (from, to string, err error) {
	const arrow = " -> "
	at, quoted := -1, false
	for i := 0; i < len(line); i++ {
		switch {
		case quoted && line[i] == '\\':
			i++
		case line[i] == '"':
			quoted = !quoted
		case !quoted && strings.HasPrefix(line[i:], arrow):
			if at >= 0 {
				return "", "", fmt.Errorf("a line from the linker with two arrows outside quotes: %q", line)
			}
			at = i
		}
	}
	if at < 0 || quoted {
		return "", "", fmt.Errorf("a line from the linker that cannot be read for certain: %q", line)
	}
	return line[:at], line[at+len(arrow):], nil
}

// parse reads "from -> to" lines. Each name appears as "to" once, when the linker first keeps
// it, and the start-up records are first reached from the linker's ordered lists.
func (res *linked) parse(r io.Reader, p *Program) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<26)
	for sc.Scan() {
		from, to, err := splitEdge(sc.Text())
		if err != nil {
			return err
		}
		to = stripFlags(to)
		if strings.HasPrefix(from, "go:main.inittasks") || strings.HasPrefix(from, "go:runtime.inittasks") {
			p.InitOrder = append(p.InitOrder, to)
		}
		if !strings.HasPrefix(to, "go:info.") && !strings.HasPrefix(to, "go:cuinfo") { // debug data
			res.keptNames[strings.Clone(to)] = true
		}
	}
	if len(p.InitOrder) == 0 && sc.Err() == nil {
		return fmt.Errorf("the linker reported no start-up order")
	}
	return sc.Err()
}
