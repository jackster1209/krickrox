package engine

import (
	"slices"
	"testing"
)

func fixture() (Config, Facts) {
	c := Config{Enabled: true, Generation: 3}
	for i, scope := range []Scope{{}, {Type: "phone"}, {Account: 4, Device: "same"}} {
		id := []string{"global", "phone", "device"}[i]
		c.Objects = append(c.Objects, Object{ID: id, Name: id, Enabled: true, Settings: []Value{{Key: Dimensions, Mode: []string{"1080p", "720p", "none"}[i]}}})
		c.Scopes = append(c.Scopes, Branch{Scope: scope, Links: []Link{{ID: id, Object: id, Enabled: true, Order: 1}}})
	}
	return c, Normalize(4, "same", "phone", "android", "remote")
}
func TestPrecedence(t *testing.T) {
	c, f := fixture()
	check := func(mode string) {
		t.Helper()
		d := Resolve(c, f)
		if d.Get(Dimensions).Mode != mode {
			t.Fatalf("%s: %+v", mode, d)
		}
	}
	check("none")
	c.Scopes[1].Links[0].Enforced = true
	check("720p")
	c.Scopes[0].Links[0].Enforced = true
	check("1080p")
	c.Scopes[2].Blocked = true
	check("1080p")
	c.Scopes[0].Links[0].Enforced = false
	c.Scopes[1].Links[0].Enforced = false
	c.Scopes[2].Links[0].Enabled = false
	check("")
	c.Scopes[2].Blocked = false
	check("720p")
	c.Scopes[1].Links = append(c.Scopes[1].Links, Link{ID: "extra", Order: 2, Enabled: true, Object: "global"})
	check("720p")
	slices.Reverse(c.Scopes[1].Links)
	check("720p")
	c.Scopes[1].Links[0].Enforced = true
	check("1080p")
	c.Enabled = false
	check("")
}
func TestFilters(t *testing.T) {
	c, f := fixture()
	f.Account = 9
	if Resolve(c, f).Get(Dimensions).Mode != "720p" {
		t.Fatal("cross-account exception")
	}
	f = Normalize(4, "", "", "android", "")
	if f.Type != "" {
		t.Fatal("guessed type")
	}
	c.Objects[0].Conditions = []Condition{{Field: "location", Exclude: []string{"remote"}}}
	if d := Resolve(c, f); len(d.Winners) != 0 || len(d.Reasons) == 0 {
		t.Fatal(d)
	}
	f.Location = "local"
	c.Objects[0].Conditions = append(c.Objects[0].Conditions, Condition{Field: "platform", Include: []string{"android", "roku"}, Exclude: []string{"android"}})
	if len(Resolve(c, f).Winners) != 0 {
		t.Fatal("exclusion lost")
	}
	f.Platform = "roku"
	if Resolve(c, f).Get(Dimensions).Mode != "1080p" {
		t.Fatal("OR match")
	}
}

func TestEngineValidation(t *testing.T) {
	c, _ := fixture()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []Value{{Key: Level, Mode: "override", Kbps: 80000}, {Key: Decoder, Mode: "reported", Kbps: 1000}, {Key: Decoder, Mode: "override", Kbps: 1}, {Key: "unknown", Mode: "enabled"}} {
		c.Objects[0].Settings = []Value{v}
		if c.Validate() == nil {
			t.Fatal(v)
		}
	}
	c.Objects[0].Settings = []Value{{Key: Network, Mode: "disabled"}}
	c.Objects[0].Conditions = []Condition{{Field: "location", Include: []string{"remote"}}}
	if c.Validate() == nil {
		t.Fatal("session-dependent advice")
	}
	c.Objects[0].Conditions = nil
	c.Scopes[0].Links = append(c.Scopes[0].Links, Link{ID: "other", Object: "device", Order: 1})
	if c.Validate() == nil {
		t.Fatal("duplicate position")
	}
}

func TestEngineCoverage(t *testing.T) {
	c, f := fixture()
	local := []Value{{Key: Decoder, Mode: "override", Kbps: 80000}, {Key: Network, Mode: "advisory"}}
	c.Objects[1].Settings = []Value{local[0]}
	fields := Coverage(c, f, local, true)
	if !fields[0].Same || fields[1].Winner != nil {
		t.Fatal(fields)
	}
	f.Type = ""
	if a := Coverage(c, f, local, true)[0]; !a.Conditional || a.Winner != nil {
		t.Fatal(a)
	}
	f.Type = "phone"
	c.Objects[1].Conditions = []Condition{{Field: "location", Include: []string{"local"}}}
	if a := Coverage(c, f, local, true)[0]; !a.Conditional || a.Winner != nil {
		t.Fatal(a)
	}
	c.Enabled = false
	if a := Coverage(c, f, local, true)[0]; a.Conditional || a.Winner != nil {
		t.Fatal(a)
	}
}

func TestEngineRemoteMobile(t *testing.T) {
	c, f := fixture()
	c.Objects[0].Settings = append(c.Objects[0].Settings, Value{Bitrate, "limit", 5000})
	c.Objects[0].Conditions = []Condition{{Field: "type", Include: []string{"phone", "tablet"}}, {Field: "location", Include: []string{"remote"}}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{"phone", "tablet", "tv", ""} {
		for _, loc := range []string{"local", "remote", ""} {
			got := Resolve(c, Normalize(4, "same", form, "android", loc)).Get(Bitrate)
			if (got.Kbps == 5000) != (loc == "remote" && (form == "phone" || form == "tablet")) {
				t.Fatal(form, loc, got)
			}
		}
	}
	f.Location = "remote"
	c.Objects[1].Settings = []Value{{Bitrate, "limit", 8000}}
	if Resolve(c, f).Get(Bitrate).Kbps != 8000 {
		t.Fatal("ordinary")
	}
	c.Scopes[0].Links[0].Enforced = true
	if Resolve(c, f).Get(Bitrate).Kbps != 5000 {
		t.Fatal("enforced")
	}
	c.Scopes[0].Links[0].Enforced = false
	c.Scopes[1].Blocked = true
	c.Objects[1].Settings = nil
	if Resolve(c, f).Get(Bitrate).Kbps != 0 {
		t.Fatal("blocked")
	}
	for _, v := range []Value{{Bitrate, "limit", 0}, {Bitrate, "limit", 99}, {Bitrate, "limit", 1000001}, {Bitrate, "disabled", 100}} {
		c.Objects[1].Settings = []Value{v}
		if c.Validate() == nil {
			t.Fatal(v)
		}
	}
}

func TestEngineDeleteImpact(t *testing.T) {
	c, f := fixture()
	c.Scopes[0].Links = []Link{{"three", "device", 3, false, true}, {"one", "phone", 1, false, false}, {"two", "global", 2, true, true}}
	c.Scopes[1].Links = []Link{{"disabled", "global", 1, false, false}}
	c.Scopes[2].Blocked = true
	c.Scopes[2].Links = []Link{{"last", "global", 1, false, true}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	before := Resolve(c, f)
	if err := c.Apply(Edit{Action: "unlink_delete", ID: "global"}); err != nil {
		t.Fatal(err)
	}
	if len(c.Objects) != 2 || len(c.Scopes) != 2 || !c.Scopes[1].Blocked || len(c.Scopes[1].Links) != 0 ||
		!slices.Equal(c.Scopes[0].Links, []Link{{"one", "phone", 1, false, false}, {"three", "device", 2, false, true}}) ||
		!c.Enabled || before.Get(Dimensions).Mode != "1080p" || Resolve(c, f).Get(Dimensions).Mode != "" {
		t.Fatal(c, before)
	}
}
