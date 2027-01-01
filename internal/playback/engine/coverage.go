package engine

import "slices"

type Field struct {
	Existing    Value   `json:"existing"`
	Winner      *Winner `json:"winner,omitempty"`
	Conditional bool    `json:"conditional"`
	Same        bool    `json:"same"`
}

// Coverage compares the same resolver across every possible missing fact.
// A session location is never assumed from the previous session.
func Coverage(c Config, f Facts, local []Value, active bool) []Field {
	fields := make([]Field, len(local))
	for i, v := range local {
		fields[i].Existing = v
	}
	if !active || !c.Enabled {
		return fields
	}
	forms, systems := []string{f.Type}, []string{f.Platform}
	if f.Type == "" {
		forms = slices.Concat(forms, types)
	}
	if f.Platform == "" {
		systems = slices.Concat(systems, platforms)
	}
	first := true
	for _, form := range forms {
		for _, platform := range systems {
			for _, location := range []string{"local", "remote"} {
				f.Type, f.Platform, f.Location = form, platform, location
				d := Resolve(c, f)
				for i, v := range local {
					var win *Winner
					for j, w := range d.Winners {
						if w.Value.Key == v.Key {
							win = &d.Winners[j]
							break
						}
					}
					field := &fields[i]
					if first {
						field.Winner = win
						field.Same = win != nil && win.Value == v
					} else if (win == nil) != (field.Winner == nil) || win != nil && field.Winner != nil && win.Link.ID != field.Winner.Link.ID {
						field.Conditional = true
						field.Winner = nil
						field.Same = false
					}
				}
				first = false
			}
		}
	}
	return fields
}
