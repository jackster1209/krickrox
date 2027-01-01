// Package engine resolves administrator-authored playback preferences.
// It never grants access or evaluates media recipes.
package engine

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

const (
	Network    = "network"
	Decoder    = "decoder"
	Level      = "level"
	Dimensions = "dimensions"
	VC1        = "vc1"
	Bitrate    = "max_playback_bitrate"
)

var ErrInvalid = errors.New("invalid playback policy object, condition or link")

// Labels and help are translated by the client using the stable setting key.
type Template struct {
	Key         string   `json:"key"`
	Category    string   `json:"category"`
	Modes       []string `json:"modes"`
	Scopes      []string `json:"scopes"`
	NumericMode string   `json:"numeric_mode"`
	Minimum     int      `json:"minimum"`
	Maximum     int      `json:"maximum"`
	MayEncode   bool     `json:"may_encode"`
}

func Templates() []Template {
	all := []string{"global", "type", "platform", "receiver"}
	return []Template{
		{Network, "network", []string{"automatic", "advisory", "disabled"}, []string{"global", "receiver"}, "", 0, 0, false},
		{Decoder, "video", []string{"reported", "override", "unlimited"}, all, "override", 100, 1000000, true},
		{Level, "video", []string{"override"}, []string{"receiver"}, "override", 100, 1000000, true},
		{Dimensions, "video", []string{"none", "720p", "1080p"}, all, "", 0, 0, true},
		{Bitrate, "video", []string{"limit"}, all, "limit", 100, 1000000, true},
		{VC1, "video", []string{"enabled", "disabled"}, all, "", 0, 0, true},
	}
}

type Value struct {
	Key  string `json:"key" maxLength:"32"`
	Mode string `json:"mode" maxLength:"32"`
	Kbps int    `json:"kbps,omitempty"`
}
type Condition struct {
	Field   string   `json:"field"`
	Include []string `json:"include,omitempty" maxItems:"32"`
	Exclude []string `json:"exclude,omitempty" maxItems:"32"`
}
type Object struct {
	ID          string  `json:"id,omitempty" maxLength:"64"`
	Name        string  `json:"name" maxLength:"80"`
	Description string  `json:"description,omitempty" maxLength:"512"`
	Enabled     bool    `json:"enabled"`
	Settings    []Value `json:"settings,omitempty" maxItems:"5"`
	// Only the admin wire format needs a sixth slot. Persistence and
	// evaluation always use the single, validated Settings list.
	Additional *Value      `json:"additional_setting,omitempty"`
	Conditions []Condition `json:"conditions,omitempty" maxItems:"5"`
}
type Scope struct {
	Type     string `json:"type,omitempty"`
	Platform string `json:"platform,omitempty"`
	Account  int    `json:"account,omitempty"`
	Device   string `json:"device,omitempty" maxLength:"128"`
}
type Link struct {
	ID       string `json:"id,omitempty"`
	Object   string `json:"object"`
	Order    int    `json:"order"`
	Enforced bool   `json:"enforced"`
	Enabled  bool   `json:"enabled"`
}
type Branch struct {
	Scope   Scope  `json:"scope"`
	Blocked bool   `json:"blocked"`
	Links   []Link `json:"links,omitempty" maxItems:"64"`
}
type Config struct {
	Invalid    bool     `json:"invalid,omitempty"`
	Enabled    bool     `json:"enabled"`
	Generation int64    `json:"generation"`
	Objects    []Object `json:"objects,omitempty"`
	Scopes     []Branch `json:"scopes,omitempty"`
}
type Facts struct {
	Scope
	Location string `json:"location,omitempty"`
}
type Winner struct {
	Value  Value  `json:"value"`
	Scope  Scope  `json:"scope"`
	Link   Link   `json:"link"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}
type Reason struct {
	Link string `json:"link"`
	Code string `json:"code"`
}
type Trace struct {
	Generation int64    `json:"generation"`
	Facts      Facts    `json:"facts"`
	Winners    []Winner `json:"winners,omitempty"`
	Reasons    []Reason `json:"reasons,omitempty"`
	Truncated  bool     `json:"truncated,omitempty"`
}

func (t *Trace) Get(key string) Value {
	if t != nil {
		for _, w := range t.Winners {
			if w.Value.Key == key {
				return w.Value
			}
		}
	}
	return Value{}
}
func (t *Trace) reason(l Link, code string) {
	if len(t.Reasons) >= 48 {
		t.Truncated = true
		return
	}
	t.Reasons = append(t.Reasons, Reason{l.ID, code})
}

var types = []string{"phone", "tv", "tablet", "desktop"}
var platforms = []string{"android", "ios", "tvos", "roku", "web", "windows", "macos", "linux", "firetv"}

func Normalize(account int, device, form, platform, location string) Facts {
	form = strings.ToLower(strings.TrimSpace(form))
	platform = strings.ToLower(strings.TrimSpace(platform))
	switch form {
	case "television":
		form = "tv"
	case "handset":
		form = "phone"
	}
	switch platform {
	case "androidtv", "android_tv", "android tv":
		platform = "android"
	case "ipados":
		platform = "ios"
	case "apple tv":
		platform = "tvos"
	}
	if !slices.Contains(types, form) {
		form = ""
	}
	if !slices.Contains(platforms, platform) {
		platform = ""
	}
	if account <= 0 {
		device = ""
	}
	return Facts{Scope{form, platform, account, device}, location}
}
func (s Scope) kind() string {
	switch {
	case s.Account > 0 && s.Device != "" && s.Type == "" && s.Platform == "" && len(s.Device) <= 128:
		return "receiver"
	case s.Account != 0 || s.Device != "":
		return ""
	case s.Type == "" && s.Platform == "":
		return "global"
	case !slices.Contains(types, s.Type):
		return ""
	case s.Platform == "":
		return "type"
	case slices.Contains(platforms, s.Platform):
		return "platform"
	default:
		return ""
	}
}
func (f Facts) field(k string) string {
	switch k {
	case "account":
		if f.Account > 0 {
			return strconv.Itoa(f.Account)
		}
	case "receiver":
		if f.Device != "" && f.Account > 0 {
			return strconv.Itoa(f.Account) + ":" + f.Device
		}
	case "type":
		return f.Type
	case "platform":
		return f.Platform
	case "location":
		return f.Location
	}
	return ""
}

// Choices shares the accepted vocabulary with the editor.
type Choices struct {
	Types     []string `json:"types"`
	Platforms []string `json:"platforms"`
	Locations []string `json:"locations"`
}

func FilterChoices() Choices {
	return Choices{slices.Clone(types), slices.Clone(platforms), []string{"local", "remote"}}
}

func validFilter(key, value string) bool {
	switch key {
	case "type":
		return slices.Contains(types, value)
	case "platform":
		return slices.Contains(platforms, value)
	case "location":
		return slices.Contains(FilterChoices().Locations, value)
	case "account", "receiver":
		account, device, pair := strings.Cut(value, ":")
		n, err := strconv.Atoi(account)
		return err == nil && n > 0 && strconv.Itoa(n) == account && ((key == "account" && !pair) || (key == "receiver" && pair && device != "" && len(device) <= 128))
	}
	return false
}
func (o Object) valid() bool {
	if o.Additional != nil || o.ID == "" || len(o.ID) > 64 || strings.TrimSpace(o.Name) == "" || len(o.Name) > 320 || len(o.Description) > 2048 {
		return false
	}
	seen := map[string]bool{}
	for _, v := range o.Settings {
		if seen[v.Key] {
			return false
		}
		seen[v.Key] = true
		valid := false
		for _, t := range Templates() {
			if v.Key == t.Key && slices.Contains(t.Modes, v.Mode) {
				valid = v.Mode == t.NumericMode && v.Kbps >= t.Minimum && v.Kbps <= t.Maximum || v.Mode != t.NumericMode && v.Kbps == 0
			}
		}
		if !valid {
			return false
		}
	}
	fields := map[string]bool{}
	for _, c := range o.Conditions {
		if fields[c.Field] || len(c.Include)+len(c.Exclude) == 0 || len(c.Include) > 32 || len(c.Exclude) > 32 {
			return false
		}
		fields[c.Field] = true
		if seen[Network] && c.Field != "account" && c.Field != "receiver" {
			return false
		}
		for _, v := range slices.Concat(c.Include, c.Exclude) {
			if !validFilter(c.Field, v) {
				return false
			}
		}
	}
	return true
}
func (c Config) Validate() error {
	if len(c.Objects) > 256 || len(c.Scopes) > 512 {
		return ErrInvalid
	}
	objects := map[string]Object{}
	for _, o := range c.Objects {
		if objects[o.ID].ID != "" || !o.valid() {
			return ErrInvalid
		}
		objects[o.ID] = o
	}
	seen := map[Scope]bool{}
	ids := map[string]bool{}
	for _, b := range c.Scopes {
		kind := b.Scope.kind()
		if seen[b.Scope] || kind == "" || len(b.Links) > 64 {
			return ErrInvalid
		}
		seen[b.Scope] = true
		used := map[string]bool{}
		positions := map[int]bool{}
		for _, l := range b.Links {
			o, ok := objects[l.Object]
			if !ok || l.ID == "" || ids[l.ID] || used[l.Object] || l.Order < 1 || l.Order > len(b.Links) || positions[l.Order] {
				return ErrInvalid
			}
			ids[l.ID] = true
			used[l.Object] = true
			positions[l.Order] = true
			for _, v := range o.Settings {
				for _, t := range Templates() {
					if t.Key == v.Key && !slices.Contains(t.Scopes, kind) {
						return ErrInvalid
					}
				}
			}
		}
	}
	return nil
}
func (o Object) mismatch(f Facts) string {
	for _, c := range o.Conditions {
		v := f.field(c.Field)
		switch {
		case v == "":
			return "unknown_" + c.Field
		case slices.Contains(c.Exclude, v):
			return "excluded_" + c.Field
		case len(c.Include) > 0 && !slices.Contains(c.Include, v):
			return "outside_" + c.Field
		}
	}
	return ""
}
func path(f Facts) []Scope {
	p := []Scope{{}}
	if f.Type != "" {
		p = append(p, Scope{Type: f.Type})
		if f.Platform != "" {
			p = append(p, Scope{Type: f.Type, Platform: f.Platform})
		}
	}
	if f.Device != "" {
		p = append(p, Scope{Account: f.Account, Device: f.Device})
	}
	return p
}

// Resolve traverses ordinary links from root to leaf. An enforced link
// replaces any ordinary winner and is never displaced by a descendant.
func Resolve(c Config, f Facts) *Trace {
	if !c.Enabled {
		return nil
	}
	t := &Trace{Generation: c.Generation, Facts: f}
	branches := map[Scope]Branch{}
	objects := map[string]Object{}
	for _, o := range c.Objects {
		objects[o.ID] = o
	}
	for _, b := range c.Scopes {
		branches[b.Scope] = b
	}
	p := path(f)
	boundary := 0
	for i, s := range p {
		if branches[s].Blocked {
			boundary = i
		}
	}
	winners := map[string]Winner{}
	for i, s := range p {
		for _, l := range branches[s].Links {
			o := objects[l.Object]
			switch {
			case !l.Enabled || !o.Enabled:
				t.reason(l, "disabled")
				continue
			case i < boundary && !l.Enforced:
				t.reason(l, "blocked")
				continue
			}
			if reason := o.mismatch(f); reason != "" {
				t.reason(l, reason)
				continue
			}
			for _, v := range o.Settings {
				if v.Key == Decoder && v.Mode != "reported" && f.Device == "" {
					t.reason(l, "unregistered_decoder")
					continue
				}
				w, exists := winners[v.Key]
				if exists && ((w.Link.Enforced && !l.Enforced) || (w.Link.Enforced == l.Enforced && ((s != w.Scope && w.Link.Enforced) || (s == w.Scope && l.Order > w.Link.Order)))) {
					if w.Scope == s && w.Link.Enforced == l.Enforced {
						w.Reason = "link_order"
						winners[v.Key] = w
					}
					t.reason(l, "lower_priority_"+v.Key)
					continue
				}
				why := "nearest"
				if l.Enforced {
					why = "enforced_ancestor"
				}
				if exists {
					if w.Scope == s && w.Link.Enforced == l.Enforced {
						why = "link_order"
					}
					t.reason(w.Link, "overridden_"+v.Key)
				}
				winners[v.Key] = Winner{v, s, l, o.Name, why}
			}
		}
	}
	for _, template := range Templates() {
		if w, ok := winners[template.Key]; ok {
			t.Winners = append(t.Winners, w)
		}
	}
	return t
}
