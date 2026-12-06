package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRecoveryAndPortablePaths(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	base := t.TempDir()
	_ = os.WriteFile(filepath.Join(base, "config.json"), []byte("broken"), 0600)
	s, c, warnings := Load(base)
	if len(warnings) == 0 || c.WorkerCount != 2 || c.OutputDir != filepath.Join(base, "output") {
		t.Fatal(c, warnings)
	}
	c.WorkerCount = 100
	c.NetworkAccess = true
	c.OverwriteExisting = true
	c.OutputDir = "music"
	if e := s.Save(c); e != nil {
		t.Fatal(e)
	}
	_, c, _ = Load(base)
	if c.WorkerCount != 2 || c.NetworkAccess || c.OverwriteExisting || c.OutputDir != filepath.Join(base, "music") {
		t.Fatal(c)
	}
	backups, _ := filepath.Glob(filepath.Join(base, "config.json.broken-*"))
	if len(backups) != 1 {
		t.Fatal("lost corrupt config")
	}
}
func TestFallbackInUnwritableLocation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	base := t.TempDir()
	s := &Store{Base: base, Path: filepath.Join(base, "absent-parent", "config.json")}
	if e := s.Save(Defaults(base)); e != nil {
		t.Fatal(e)
	}
	if s.Path != filepath.Join(LocalDir(), "config.json") {
		t.Fatal(s.Path)
	}
}
