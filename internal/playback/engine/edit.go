package engine

import (
	"slices"

	"github.com/google/uuid"
)

// Edit replaces one object or one ordered branch. A separate toggle is
// the only operation that can enable evaluation.
type Edit struct {
	Generation int64   `json:"generation"`
	Action     string  `json:"action" enum:"toggle,object,delete,unlink_delete,scope"`
	Enabled    *bool   `json:"enabled,omitempty"`
	Object     *Object `json:"object,omitempty"`
	Branch     *Branch `json:"branch,omitempty"`
	ID         string  `json:"id,omitempty"`
}

func (c *Config) Apply(e Edit) error {
	switch e.Action {
	case "toggle":
		if e.Enabled == nil || e.Branch != nil || e.Object != nil || e.ID != "" {
			return ErrInvalid
		}
		c.Enabled = *e.Enabled
	case "object":
		if e.Object == nil || e.Branch != nil || e.ID != "" || e.Enabled != nil {
			return ErrInvalid
		}
		o := *e.Object
		if o.Additional != nil {
			if len(o.Settings) != 5 || o.Additional.Key != Bitrate {
				return ErrInvalid
			}
			o.Settings = append(slices.Clone(o.Settings), *o.Additional)
			o.Additional = nil
		}
		if o.ID == "" {
			if o.Enabled {
				return ErrInvalid
			}
			o.ID = uuid.NewString()
			c.Objects = append(c.Objects, o)
		} else {
			i := slices.IndexFunc(c.Objects, func(old Object) bool { return o.ID == old.ID })
			if i < 0 {
				return ErrInvalid
			}
			c.Objects[i] = o
		}
	case "delete", "unlink_delete":
		if e.Object != nil || e.Branch != nil || e.Enabled != nil {
			return ErrInvalid
		}
		i := slices.IndexFunc(c.Objects, func(old Object) bool { return e.ID == old.ID })
		if i < 0 {
			return ErrInvalid
		}
		if e.Action == "unlink_delete" {
			for j, b := range c.Scopes {
				if !slices.ContainsFunc(b.Links, func(l Link) bool { return l.Object == e.ID }) {
					continue
				}
				links := slices.DeleteFunc(b.Links, func(l Link) bool { return l.Object == e.ID })
				slices.SortFunc(links, func(a, b Link) int { return a.Order - b.Order })
				for n := range links {
					links[n].Order = n + 1
				}
				c.Scopes[j].Links = links
			}
			c.Scopes = slices.DeleteFunc(c.Scopes, func(b Branch) bool { return !b.Blocked && len(b.Links) == 0 })
		}
		c.Objects = slices.Delete(c.Objects, i, i+1)
	case "scope":
		if e.Branch == nil || e.Object != nil || e.Enabled != nil || e.ID != "" {
			return ErrInvalid
		}
		b := *e.Branch
		if b.Scope.kind() == "" {
			return ErrInvalid
		}
		i := slices.IndexFunc(c.Scopes, func(old Branch) bool { return b.Scope == old.Scope })
		previous := map[string]string{}
		if i >= 0 {
			for _, l := range c.Scopes[i].Links {
				previous[l.Object] = l.ID
			}
			c.Scopes = slices.Delete(c.Scopes, i, i+1)
		}
		b.Links = slices.Clone(b.Links)
		for j, l := range b.Links {
			id := previous[l.Object]
			if l.ID != "" && id != l.ID {
				return ErrInvalid
			}
			if id == "" {
				id = uuid.NewString()
			}
			b.Links[j].ID = id
		}
		slices.SortFunc(b.Links, func(a, b Link) int {
			if a.Order < b.Order {
				return -1
			}
			if a.Order > b.Order {
				return 1
			}
			return 0
		})
		if b.Blocked || len(b.Links) > 0 {
			c.Scopes = append(c.Scopes, b)
		}
	default:
		return ErrInvalid
	}
	return c.Validate()
}
