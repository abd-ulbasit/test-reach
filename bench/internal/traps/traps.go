// Package traps holds the changes written by hand against the shop: one or more for each line
// of the rule, one for every hole that earlier prototypes had, and harmless ones as controls.
//
// Each names exactly the tests that must break. The runner checks that they really do; a trap
// that breaks nothing, or something else, proves nothing and is reported.
package traps

import (
	"strings"

	"testreach/bench/internal/change"
)

// trap builds one change. breaks is a space separated list of tests, "" for a control.
func trap(id, row, desc, breaks string, edits ...change.Edit) change.Change {
	return change.Change{ID: "trap-" + id, Project: "shop", Kind: "trap", Row: row, Desc: desc,
		Trap: true, Expect: strings.Fields(breaks), Edits: edits}
}

func replace(path, old, next string) change.Edit {
	return change.Edit{Op: change.Replace, Path: path, Old: old, New: next}
}

func write(path, content string) change.Edit {
	return change.Edit{Op: change.Write, Path: path, New: content}
}

func appendTo(path, text string) change.Edit {
	return change.Edit{Op: change.Append, Path: path, New: text}
}

// Shop is every trap for the shop.
func Shop() []change.Change {
	var all []change.Change
	for _, group := range [][]change.Change{code(), data(), startup(), files(), build(), controls()} {
		all = append(all, group...)
	}
	return all
}
