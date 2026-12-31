package gen

import (
	"fmt"
	"go/token"
	"path/filepath"

	"testreach/bench/internal/change"
)

// span is a piece of source to replace.
type span struct {
	file     int
	from, to token.Pos
	new      string
	what     string
}

func (s *source) code(l *checked, x span) string {
	return l.text[x.file][s.offset(x.from):s.offset(x.to)]
}

// replace makes the change that puts x.new where the span is. nil if it does not type-check.
func (s *source) replace(l *checked, x span) *change.Change {
	old := s.code(l, x)
	text := l.text[x.file][:s.offset(x.from)] + x.new + l.text[x.file][s.offset(x.to):]
	if _, err := s.check(l.p, map[string]string{l.names[x.file]: text}); err != nil {
		return nil
	}
	path := s.rel(filepath.Join(l.p.Dir, l.names[x.file]))
	line := s.fset.Position(x.from).Line
	return &change.Change{Sub: x.what, Where: fmt.Sprintf("%s:%d", path, line),
		Desc:  clip(old) + "  =>  " + clip(x.new),
		Edits: []change.Edit{{Op: change.Sub, Path: path, Off: s.offset(x.from), Old: old, New: x.new}}}
}

// newFile adds a source file to the package. nil if it does not type-check.
func (s *source) newFile(l *checked, name, body, sub, desc string) *change.Change {
	text := "package " + l.p.Name + "\n\n" + body + "\n"
	if _, err := s.check(l.p, map[string]string{name: text}); err != nil {
		return nil
	}
	dir := s.rel(l.p.Dir)
	return &change.Change{Sub: sub, Where: dir, Desc: clip(desc),
		Edits: []change.Edit{{Op: change.Write, Path: dir + "/" + name, New: text}}}
}
