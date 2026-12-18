package branding

import (
	"strings"
	"testing"
)

func newSnapshot(name string) Snapshot {
	return Snapshot{ServerName: name, assets: map[AssetKind]string{}}
}

func TestRenderIndexHTMLEscapesTitle(t *testing.T) {
	in := []byte(`<title>Silo</title></head>`)
	out := string(RenderIndexHTML(in, newSnapshot(`A&B<script>`)))
	if strings.Contains(out, "<script>") {
		t.Fatalf("title not escaped: %q", out)
	}
	if !strings.Contains(out, "A&amp;B&lt;script&gt;") {
		t.Fatalf("expected escaped title, got: %q", out)
	}
}

// KrickRox branding regression coverage (2026-12-18).
func TestKrickRoxWebPresentationKeepsManifestIdentity(t *testing.T) {
	for _, shell := range []string{"<title>KrickRox</title>", "<title>Silo</title>"} {
		for _, tt := range []struct{ configured, want string }{
			{DefaultServerName, "KrickRox"},
			{"", "KrickRox"},
			{"Living Room", "Living Room"},
		} {
			snap := newSnapshot(tt.configured)
			index := string(RenderIndexHTML([]byte(shell), snap))
			if !strings.Contains(index, "<title>"+tt.want+"</title>") {
				t.Fatalf("unexpected title in %q", index)
			}
			manifest := string(RenderManifest(snap))
			for _, want := range []string{
				`"name":"` + tt.want + `"`, `"short_name":"` + tt.want + `"`,
				`"id":"/"`, `"start_url":"/"`, `"scope":"/"`,
			} {
				if !strings.Contains(manifest, want) {
					t.Fatalf("missing %q in %s", want, manifest)
				}
			}
		}
	}
}
