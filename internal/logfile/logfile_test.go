package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatesAtTheLimitAndKeepsThree(t *testing.T) {
	p := filepath.Join(t.TempDir(), "logs", "presence.log")
	w, err := Open(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	line := strings.Repeat("x", 39) + "\n"
	for i := 0; i < 40; i++ {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"presence.log", "presence.log.1", "presence.log.2", "presence.log.3"} {
		st, err := os.Stat(filepath.Join(filepath.Dir(p), n))
		if err != nil || st.Size() > 100 {
			t.Fatalf("%s: %v %v", n, st, err)
		}
	}
	if _, err := os.Stat(p + ".4"); err == nil {
		t.Fatal("kept more than three")
	}
}
