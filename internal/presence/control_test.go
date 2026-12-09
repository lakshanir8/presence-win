package presence

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePauseFile(t *testing.T, path, until string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"until":"`+until+`"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestControlReadOwnFileOnly(t *testing.T) {
	dir := t.TempDir()
	ctl := NewControl(filepath.Join(dir, "jobs"))
	writePauseFile(t, ctl.Path, "2026-12-10T10:00:00Z")
	if got := ctl.Read(); got.Format(time.RFC3339) != "2026-12-10T10:00:00Z" {
		t.Fatalf("got %v", got)
	}
}

func TestControlReadCadenceFileOnly(t *testing.T) {
	dir := t.TempDir()
	ctl := NewControl(filepath.Join(dir, "jobs"))
	writePauseFile(t, ctl.CadencePath, "2026-12-10T11:00:00Z")
	if got := ctl.Read(); got.Format(time.RFC3339) != "2026-12-10T11:00:00Z" {
		t.Fatalf("got %v", got)
	}
}

func TestControlReadTakesTheLater(t *testing.T) {
	dir := t.TempDir()
	ctl := NewControl(filepath.Join(dir, "jobs"))
	writePauseFile(t, ctl.Path, "2026-12-10T10:00:00Z")
	writePauseFile(t, ctl.CadencePath, "2026-12-10T12:00:00Z")
	if got := ctl.Read(); got.Format(time.RFC3339) != "2026-12-10T12:00:00Z" {
		t.Fatalf("app-side pause should win, got %v", got)
	}
	writePauseFile(t, ctl.Path, "2026-12-10T13:00:00Z")
	if got := ctl.Read(); got.Format(time.RFC3339) != "2026-12-10T13:00:00Z" {
		t.Fatalf("later own pause should win, got %v", got)
	}
}

func TestControlReadNeitherFile(t *testing.T) {
	dir := t.TempDir()
	ctl := NewControl(filepath.Join(dir, "jobs"))
	if got := ctl.Read(); !got.IsZero() {
		t.Fatalf("want zero, got %v", got)
	}
}

func TestControlReadMalformedCadenceFile(t *testing.T) {
	dir := t.TempDir()
	ctl := NewControl(filepath.Join(dir, "jobs"))
	if err := os.MkdirAll(filepath.Dir(ctl.CadencePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ctl.CadencePath, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	writePauseFile(t, ctl.Path, "2026-12-10T10:00:00Z")
	if got := ctl.Read(); got.Format(time.RFC3339) != "2026-12-10T10:00:00Z" {
		t.Fatalf("malformed app file must be ignored, got %v", got)
	}
}
