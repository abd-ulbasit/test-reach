// Package stages is a list that start-up code fills.
package stages

var names []string

// Add appends a stage.
func Add(name string) { names = append(names, name) }

// All is the stages in the order they were added.
func All() []string { return names }
