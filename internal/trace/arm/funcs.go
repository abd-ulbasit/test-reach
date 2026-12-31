package arm

import (
	"debug/elf"
	"debug/gosym"
	"fmt"
	"slices"
	"strings"
)

type found struct {
	names []string
	inTab bool   // Go's own table has it, so it is Go code
	size  uint64 // largest size the symbol table gives
}

// varNames are the variables the recorder reads from a running program.
var varNames = []string{"runtime.allgs", "runtime.envs", "syscall.envs",
	// code the recorder uses to give a program its SIGTRAP handler back
	"runtime.sigtramp", "runtime.sigreturn__sigaction", "runtime.rt_sigaction"}

// functions takes the functions from the symbol table and checks them against pclntab,
// so that none is lost. It returns them by address.
func functions(f *elf.File, text *elf.Section) (map[uint64]*found, map[string]uint64, error) {
	syms, err := f.Symbols()
	if err != nil {
		return nil, nil, fmt.Errorf("no symbol table (stripped programs can not be armed): %w", err)
	}
	all := map[uint64]*found{}
	vars := map[string]uint64{}
	var textStart uint64
	for _, s := range syms {
		if s.Name == "runtime.text" {
			textStart = s.Value
		}
		if slices.Contains(varNames, strings.TrimSuffix(s.Name, ".abi0")) {
			// Where a function exists twice, the assembly one holds the real code.
			if name := strings.TrimSuffix(s.Name, ".abi0"); name != s.Name || vars[name] == 0 {
				vars[name] = s.Value
			}
		}
		if elf.ST_TYPE(s.Info) != elf.STT_FUNC || s.Value < text.Addr || s.Value >= text.Addr+text.Size || s.Size == 0 {
			continue
		}
		if all[s.Value] == nil {
			all[s.Value] = &found{}
		}
		all[s.Value].names = append(all[s.Value].names, s.Name)
		all[s.Value].size = max(all[s.Value].size, s.Size)
	}
	if textStart == 0 || vars["runtime.allgs"] == 0 {
		return nil, nil, fmt.Errorf("not a Go program: no runtime.text or runtime.allgs symbol")
	}
	table, err := pclntab(f, textStart)
	if err != nil {
		return nil, nil, err
	}
	for _, fn := range table.Funcs {
		if fn.Entry < text.Addr || fn.Entry >= text.Addr+text.Size || strings.HasPrefix(fn.Name, "go:textfips") {
			continue
		}
		if all[fn.Entry] == nil {
			all[fn.Entry] = &found{names: []string{fn.Name}}
		}
		all[fn.Entry].inTab = true
	}
	for _, v := range all {
		slices.Sort(v.names)
		v.names = slices.Compact(v.names)
	}
	return all, vars, nil
}

func pclntab(f *elf.File, textStart uint64) (*gosym.Table, error) {
	sec := f.Section(".gopclntab")
	if sec == nil {
		sec = f.Section(".data.rel.ro.gopclntab")
	}
	if sec == nil {
		return nil, fmt.Errorf("no .gopclntab section")
	}
	data, err := sec.Data()
	if err != nil {
		return nil, fmt.Errorf("read .gopclntab: %w", err)
	}
	t, err := gosym.NewTable(nil, gosym.NewLineTable(data, textStart))
	if err != nil {
		return nil, fmt.Errorf("read pclntab: %w", err)
	}
	if len(t.Funcs) == 0 {
		return nil, fmt.Errorf("read pclntab: no functions in it")
	}
	return t, nil
}
