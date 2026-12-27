// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package drug

// LineKind classifies a UI line.
type LineKind uint8

const (
	LineAlcohol LineKind = iota
	LineHigh
	LineAddiction
	LineCraving
	LineWithdrawal
	// LineProtected (MED-07): a prophylactic still acting.
	LineProtected
)

// Line is one read-only row for the UI.
type Line struct {
	Kind    LineKind
	Label   string
	Name    string // the drug or habit Label names (LineAlcohol: none)
	Percent int32  // 0..100
}

// Lines lists what the drugs are doing to the colonist, for the UI.
func (s *State) Lines() []Line {
	var out []Line
	if b := s.Band(); b != Sober {
		out = append(out, Line{LineAlcohol, b.Label(), "", min(s.Alcohol/10, 100)})
	}
	for _, h := range s.Highs {
		d, _ := DefOf(h.Drug)
		if d.Protects {
			out = append(out, Line{LineProtected, "protected by " + d.Short, d.Short, h.Severity / 10})
			continue
		}
		out = append(out, Line{LineHigh, "high on " + d.Short, d.Short, h.Severity / 10})
	}
	for _, a := range s.Addictions {
		name := habit(a.Drug)
		switch {
		case a.Withdrawal:
			out = append(out, Line{LineWithdrawal, "withdrawal from " + name, name, 100})
		case a.Seeking:
			out = append(out, Line{LineCraving, "craving " + name, name, a.Need / 10})
		default:
			out = append(out, Line{LineAddiction, "hooked on " + name, name, a.Need / 10})
		}
	}
	return out
}
