package objects

// The names reflect prints for types, so the rule can match a type that came or went against
// what a program looked up.

import (
	"encoding/binary"
	"regexp"
	"strings"
)

// typeString reads the string out of a type descriptor, the one reflect.Type.String returns:
// internal/abi.Type has the flags at byte 20 and the name offset at byte 40 (64-bit). The
// name symbol holds a flag byte, a length and the text.
func (e *encoder) typeString(i int) string {
	const tflagAt, strAt, extraStar = 20, 40, 1 << 1
	name := e.o.syms[i].name
	d := e.o.data[i]
	if !strings.HasPrefix(name, "type:") || strings.HasPrefix(name, "type:.") || len(d) < strAt+8 {
		return ""
	}
	for _, r := range e.o.relocs[i] {
		k, ok := e.o.local(r.sym)
		if r.off != strAt || !ok || k >= e.o.defs || !strings.HasPrefix(e.o.syms[k].name, "type:.namedata.") {
			continue
		}
		b := e.o.data[k]
		if len(b) < 2 {
			return ""
		}
		n, used := binary.Uvarint(b[1:])
		if used <= 0 || n > uint64(len(b)-1-used) {
			return ""
		}
		s := string(b[1+used:][:n])
		if d[tflagAt]&extraStar != 0 {
			s = strings.TrimPrefix(s, "*")
		}
		return s
	}
	return ""
}

// TypeString gives what reflect prints for the type behind a symbol of this program, such as
// "type:*encoding/json.Decoder". It is read from the type descriptor, so it is exact. False
// means the name is not a type of this program with a known string.
func (p *Program) TypeString(symbolName string) (string, bool) {
	for _, l := range [][]Symbol{p.Symbols[symbolName+"<0>"], p.Symbols[symbolName]} {
		if len(l) > 0 && l[0].Str != "" {
			return l[0].Str, true
		}
	}
	return "", false
}

var (
	importPath = regexp.MustCompile(`(?:[\w.~%-]+/)+`)
	majorOnly  = regexp.MustCompile(`/v\d+\.`)
	generic    = regexp.MustCompile(`[^\s\[\]()*]\.\w+\[`)
)

// TypeString works the string out from the symbol name alone. A symbol name has import paths
// where reflect has package names, and only the standard library (no dot in the first element,
// no version folder) lets us be sure of the name. Everything else gives false, which the caller
// must treat as matching anything. Prefer Program.TypeString, which is exact.
func TypeString(symbolName string) (string, bool) {
	s, ok := strings.CutPrefix(symbolName, "type:")
	if !ok || s == "" || s[0] == '.' || strings.HasPrefix(s, "noalg.") {
		return "", false
	}
	// Structs and interfaces qualify unexported names, local types carry a number, and type
	// arguments keep their full path in reflect.
	if strings.Contains(s, "{ ") || strings.Contains(s, "·") || generic.MatchString(s) || majorOnly.MatchString(s) {
		return "", false
	}
	for _, path := range importPath.FindAllString(s, -1) {
		first, _, _ := strings.Cut(path, "/")
		if strings.ContainsAny(first, ".%-") {
			return "", false
		}
	}
	return strings.ReplaceAll(importPath.ReplaceAllString(s, ""), "%2e", "."), true
}
