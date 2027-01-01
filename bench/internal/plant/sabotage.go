package plant

import (
	"fmt"
	"strings"
)

// A Sabotage is the planted mistake that the judge must report as a wrong skip: after the plan
// has answered for one change, one test is taken out of the chosen ones. It is a switch of the
// judge only; the rule does not know it. It is only allowed on a list made for trials.
type Sabotage struct{ Change, Test string }

// ParseSabotage reads "change:test". The empty string is no sabotage.
func ParseSabotage(s string) (Sabotage, error) {
	if s == "" {
		return Sabotage{}, nil
	}
	c, t, ok := strings.Cut(s, ":")
	if !ok || c == "" || t == "" {
		return Sabotage{}, fmt.Errorf("sabotage %q is not like change:test", s)
	}
	return Sabotage{c, t}, nil
}

func (s Sabotage) String() string {
	if s == (Sabotage{}) {
		return ""
	}
	return s.Change + ":" + s.Test
}

// trial is the line in the header of a list that no study result comes from.
const trial = "A TRIAL, NOT THE ROUND"

// Refuse is an error if a sabotaged result is to be judged or added up with a list that is not
// for trials.
func Refuse(header string, sabotaged bool) error {
	if sabotaged && !strings.Contains(header, trial) {
		return fmt.Errorf("refused: sabotaged, and the header of the list does not say %q", trial)
	}
	return nil
}

// Sabotaged says whether any of the results comes from a sabotaged run.
func Sabotaged(results []Result) bool {
	for _, r := range results {
		if r.Sabotage != "" {
			return true
		}
	}
	return false
}

// warning is the first lines of the report of a sabotaged run.
func warning(results []Result) string {
	seen, out := map[string]bool{}, ""
	for _, r := range results {
		if r.Sabotage != "" && !seen[r.Sabotage] {
			seen[r.Sabotage] = true
			out += "SABOTAGED RUN, NOT A RESULT: the judge was told to take a test out of the chosen ones (" + r.Sabotage + ").\n"
		}
		if r.Removed != "" {
			out += "SABOTAGE DONE: " + r.Removed + " was chosen for " + r.Change.ID + " and was taken out after the plan answered.\n"
		}
	}
	return out
}
