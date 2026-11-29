package isolation

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckpointCostProbe(t *testing.T) {
	src := t.TempDir()
	for i := 0; i < 50000; i++ {
		d := filepath.Join(src, fmt.Sprintf("d%04d", i/10))
		if i%10 == 0 {
			os.MkdirAll(d, 0o755)
		}
		os.WriteFile(filepath.Join(d, fmt.Sprintf("f%d.go", i%10)), []byte("x\n"), 0o644)
	}
	commitIn(t, src, map[string]string{"app.py": "v1\n"})
	age(t, src)
	for _, name := range fast(t) {
		t0 := time.Now()
		b, s := open(t, name, src)
		t.Logf("%s open: %v", name, time.Since(t0))
		fixture(t, s.Dir, map[string]string{"app.py": "v2\n"})
		t1 := time.Now()
		if _, err := b.Checkpoint(s, "t1"); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s checkpoint after one edit: %v", name, time.Since(t1))
		fixture(t, s.Dir, map[string]string{"node_modules/new.js": "n\n"})
		t2 := time.Now()
		if _, err := b.Checkpoint(s, "t2"); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s checkpoint after a new ignored file: %v", name, time.Since(t2))
		t3 := time.Now()
		b.Checkpoint(s, "t3")
		t.Logf("%s checkpoint with no change: %v", name, time.Since(t3))
	}
}
