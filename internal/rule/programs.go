package rule

import (
	"slices"
	"strings"

	"testreach/internal/objects"
)

// programDiff is what differs between the two builds of one program, in the form the rule asks for.
type programDiff struct {
	main     string
	old, new *objects.Program
	users    []Reason        // reasons for every test that used the program
	funcs    map[string]bool // functions whose code or frame data changed, came or went
	lines    map[string]bool
	data     map[string]string   // key of changed data -> name to print
	types    map[string][]string // changed type, as reflect prints it -> names to print
	anyTypes []string            // changed types whose printed form we cannot tell
	reach    map[string][]string // function -> changed data it can reach
	askers   map[string]bool     // functions that ask for the module list, set only when it changed
	differs  bool
}

// These read the module list for others. The callers are what counts.
const (
	readBuildInfo = "runtime/debug.ReadBuildInfo"
	modinfo       = "runtime/debug.modinfo"
	moduleList    = "runtime.modinfo" // the variable that holds it
	// In every program this one looks whether the list is one byte long, which it never is: that
	// keeps the linker from dropping it.
	keepsModules = "runtime.schedinit"
)

func (d *decider) comparePrograms() {
	d.programs = map[string]*programDiff{}
	for _, main := range keysOf(d.in.Old.Programs, d.in.New.Programs) {
		o, n := d.in.Old.Programs[main], d.in.New.Programs[main]
		if o == nil || n == nil {
			d.everyone(RowBuild, "the program %s is in one version only", main)
			continue
		}
		p := compareProgram(main, o, n)
		p.reach = merge(o.Reach(d.counting(p.data)), n.Reach(d.counting(p.data)))
		d.programs[main] = p
	}
}

// counting gives the keys of the changed data that nobody excused. Reach keeps only a few keys for
// each function, so an excused one must not take the place of one that counts.
func (d *decider) counting(changed map[string]string) map[string]bool {
	keys := map[string]bool{}
	for key, name := range changed {
		if name == moduleList || !d.dropped(Reason{RowData, name}) {
			keys[key] = true
		}
	}
	return keys
}

func compareProgram(main string, o, n *objects.Program) *programDiff {
	p := &programDiff{main: main, old: o, new: n, funcs: map[string]bool{}, lines: map[string]bool{}, data: map[string]string{}, types: map[string][]string{}}
	diff := objects.Compare(o, n)
	if diff.InitOrder {
		p.user(RowInit, "order of start-up code in "+main)
	}
	if diff.GoDebug || diff.GoVersion {
		p.user(RowBuild, "Go version or GODEBUG of "+main)
	}
	for _, u := range diff.Unexplained {
		p.user(RowUnknown, "bytes we cannot explain in "+u)
	}
	if diff.Modules {
		p.modules()
	}
	for _, v := range diff.LinkVars {
		p.variable(v)
	}
	for _, c := range diff.Changed {
		p.symbol(c)
	}
	if (o.Body == "" || o.Body != n.Body) && nothing(diff) {
		p.user(RowUnknown, "the program "+main+" differs, and we found no difference")
	}
	p.differs = o.SHA256 == "" || o.SHA256 != n.SHA256
	return p
}

// nothing tells whether the comparison came out empty. If the programs differ all the same, the
// comparison has a hole, and this is the net under it.
func nothing(d *objects.Diff) bool {
	return len(d.Changed)+len(d.LinkVars)+len(d.Unexplained) == 0 && !d.InitOrder && !d.GoDebug && !d.GoVersion && !d.Modules
}

func (p *programDiff) user(row Row, what string) {
	p.users = append(p.users, Reason{row, what})
}

// modules deals with a changed module list. Libraries ask for it while they start, so the rule
// names who asked: one caller can then be excused in the settings, and others not.
func (p *programDiff) modules() {
	p.variable(moduleList)
	p.askers = map[string]bool{}
	for _, prog := range []*objects.Program{p.old, p.new} {
		for _, name := range []string{readBuildInfo, modinfo} {
			for _, f := range prog.Callers(name) {
				if f == objects.Unknown {
					p.user(RowBuildInfo, "someone we cannot name asks for the module list of "+p.main)
				} else if f != readBuildInfo {
					p.askers[f] = true
				}
			}
		}
	}
}

// variable marks a variable whose value the linker sets. If nobody can say where it lives, every
// test that used the program runs.
func (p *programDiff) variable(name string) {
	found := false
	for _, prog := range []*objects.Program{p.old, p.new} {
		if key, ok := prog.VarKey(name); ok {
			p.data[key] = name
			found = true
		}
	}
	if !found {
		p.user(RowBuildInfo, name)
	}
}

func (p *programDiff) symbol(c objects.Change) {
	switch c.Kind {
	case objects.InitTask:
		p.user(RowInit, c.Name)
	case objects.TestList:
		// Every test runs alone, chosen by name. The list of the others is not an input.
	case objects.Func:
		if c.How == objects.Line || c.How == objects.LineVersion {
			p.lines[objects.PlainName(c.Name)] = true
			return
		}
		p.funcs[objects.PlainName(c.Name)] = true
		p.data[c.Key] = c.Name // it may be entered in the middle, see Symbol.Refs
	case objects.Type:
		p.data[c.Key] = c.Name
		p.byName(c.Name)
	case objects.Data:
		p.data[c.Key] = c.Name
	default:
		p.user(RowUnknown, "a symbol of a kind the rule does not know: "+c.Name)
	}
}

// byName notes a changed type under its printed name. A program can find it by that name, without
// any pointer from the code that asks (reflect.StructOf does).
func (p *programDiff) byName(name string) {
	if strings.HasPrefix(name, "type:.") {
		return // a piece that types point at (a name, an import path), not a type of its own
	}
	known := false
	for _, prog := range []*objects.Program{p.old, p.new} {
		if s, ok := prog.TypeString(name); ok {
			if !slices.Contains(p.types[s], name) {
				p.types[s] = append(p.types[s], name)
			}
			known = true
		}
	}
	if !known {
		p.anyTypes = append(p.anyTypes, name)
	}
}

func merge(a, b map[string][]string) map[string][]string {
	out := make(map[string][]string, len(a)+len(b))
	for _, m := range []map[string][]string{a, b} {
		for k, v := range m {
			out[k] = append(out[k], v...)
		}
	}
	return out
}

// anyType stands in a recording for a program that went through the list of its types itself.
const anyType = "*"

// programReasons compares the functions a test entered.
func (d *decider) programReasons(t *touched) []Reason {
	var out []Reason
	for main := range t.funcs {
		p := d.programs[main]
		if p == nil {
			out = append(out, Reason{RowUnknown, "the program " + main + " is not in both snapshots"})
			continue
		}
		out = append(out, p.users...)
		out = append(out, p.buildReasons(t, d.in.OtherBuild)...)
		for f := range t.funcs[main] {
			out = append(out, p.funcReasons(f)...)
		}
		for s := range t.types[main] {
			for printed, names := range p.types {
				for _, name := range names {
					if s == printed || s == anyType {
						out = append(out, Reason{RowData, name + ", looked up by name"})
					}
				}
			}
			for _, name := range p.anyTypes {
				out = append(out, Reason{RowData, name + ", perhaps looked up by name"})
			}
		}
		for f := range t.lines[main] {
			if f = objects.PlainName(f); p.lines[f] {
				out = append(out, Reason{RowLine, f})
			}
		}
	}
	return out
}

// asFileReasons is about programs under test that were read as files. An exception for a program
// that reads itself must not cover others, so the reason says who it was.
func (d *decider) asFileReasons(t *touched) []Reason {
	var out []Reason
	for r := range t.asFile {
		if p := d.programs[r.main]; p != nil && !p.differs {
			continue
		}
		who := "another program"
		if r.itself {
			who = "itself"
		}
		out = append(out, Reason{RowFile, "the program " + r.main + ", read as a file by " + who})
	}
	return out
}

// buildReasons checks that the recording fits the old version, counts functions the recorder could
// not watch as entered, and names who asked for a changed module list.
func (p *programDiff) buildReasons(t *touched, otherBuild bool) []Reason {
	var out []Reason
	for id := range t.builds[p.main] {
		if !otherBuild && (id == "" || id != p.old.SHA256) {
			out = append(out, Reason{RowUnknown, "the recording of " + p.main + " is from another build than the old snapshot"})
		}
	}
	for f := range t.noTrap[p.main] {
		for _, r := range p.funcReasons(f) {
			out = append(out, Reason{r.Row, r.What + ", through " + f + ", which cannot be watched"})
		}
	}
	if p.askers == nil || !t.funcs[p.main][readBuildInfo] && !t.funcs[p.main][modinfo] {
		return out
	}
	named := false
	for f := range t.funcs[p.main] {
		if p.askers[objects.PlainName(f)] {
			named = true
			out = append(out, Reason{RowBuildInfo, objects.PlainName(f)})
		}
	}
	if !named {
		out = append(out, Reason{RowBuildInfo, "someone we cannot name"})
	}
	return out
}

func (p *programDiff) funcReasons(f string) []Reason {
	f = objects.PlainName(f)
	if p.old.LinkerMade(f) {
		return nil // nothing to compare; if the new program lacks it, compareProgram says so
	}
	if !p.old.Has(f) {
		return []Reason{{RowUnknown, "function " + f + " was recorded but is not in the old snapshot"}}
	}
	if p.funcs[f] || !p.new.Has(f) {
		return []Reason{{RowFunc, f}}
	}
	var out []Reason
	for _, key := range p.reach[f] {
		switch name := p.data[key]; {
		case name != moduleList:
			out = append(out, Reason{RowData, name})
		case f != modinfo && f != keepsModules: // modinfo only hands it on, see buildReasons
			out = append(out, Reason{RowBuildInfo, f})
		}
	}
	return out
}
