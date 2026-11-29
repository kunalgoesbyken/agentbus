//go:build linux

package isolation

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// A turn's build output (an ignored __pycache__/, node_modules/) is not its
// work, whichever backend holds the copy: a copy backend leaves it out of the
// changeset, so Apply writes only the source edit and never meets the
// folder's own copy of an ignored file. The overlay backend records every
// file of its upper layer, so the same turn there carries the build output
// into the changeset, and an Apply refuses on a file the person's own tools
// wrote meanwhile.
func TestIgnoredOutputIsNotTheWorkOnAnyBackend(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git on PATH")
	}
	for _, name := range []string{Copy, Overlay} {
		t.Run(name, func(t *testing.T) {
			if name == Overlay {
				overlayOK(t)
			}
			src := t.TempDir()
			commitIn(t, src, map[string]string{".gitignore": "__pycache__/\n", "app.py": "v1\n"})
			fixture(t, src, map[string]string{"__pycache__/app.pyc": "old\n", "node_modules/pkg/index.js": "old\n"})
			age(t, src)
			b, s := open(t, name, src)

			fixture(t, s.Dir, map[string]string{
				"app.py":                    "v2\n",
				"__pycache__/app.pyc":       "agent\n",
				"node_modules/pkg/index.js": "agent\n",
				"node_modules/new/x.js":     "agent\n",
			})
			if _, err := b.Checkpoint(s, "t1"); err != nil {
				t.Fatal(err)
			}
			if got := changesetNames(t, s, "t1"); !reflect.DeepEqual(got, []string{"app.py"}) {
				t.Errorf("the changeset holds %v, want [app.py]", got)
			}

			fixture(t, src, map[string]string{"__pycache__/app.pyc": "person\n"})
			if _, err := applyIn(t, s, src, Base, "t1"); err != nil {
				t.Errorf("apply: %v", err)
			}
			if got := read(t, filepath.Join(src, "app.py")); got != "v2\n" {
				t.Errorf("app.py in the folder: %q, want the turn's v2", got)
			}
			if got, _ := os.ReadFile(filepath.Join(src, "__pycache__", "app.pyc")); string(got) != "person\n" {
				t.Errorf("the folder's own pyc: %q, want it left as it was", got)
			}
		})
	}
}
