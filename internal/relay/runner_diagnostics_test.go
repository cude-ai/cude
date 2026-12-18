package relay

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiagnosticsRunner(t *testing.T) {
	dir := directory(t)
	root := filepath.Join(dir, "executions")
	if os.Chmod(dir, 0700) != nil || os.Mkdir(root, 0700) != nil || bindRunnerOrganization(dir, "http://127.0.0.1:7341") != nil {
		t.Fatal("fixture setup")
	}
	for i := range 101 {
		id := fmt.Sprintf("%019d-0123456789abcdef01234567", i)
		r := executionRecord{ID: id, Runner: "worker", Project: "project", Started: time.Now(), Cleanup: "needs-attention"}
		if i == 100 {
			r.Outcome = "interrupted"
		}
		if writePrivate(filepath.Join(root, id+".json"), []byte(encoded(r))) != nil {
			t.Fatal("write")
		}
	}
	v := inspectRunner(dir)
	if v.Checked != 100 || !v.More || v.Unreadable != 0 || !v.Bound || v.Interrupted != 1 || v.Cleanup != 100 || v.Open != 99 {
		t.Fatal(v)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if os.Symlink(dir, link) != nil || inspectRunner(link).Private {
		t.Fatal("followed symlink")
	}
	if os.Chmod(root, 0755) != nil || inspectRunner(dir).History {
		t.Fatal("read public history")
	}
}
