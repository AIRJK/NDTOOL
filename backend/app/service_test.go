package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanAppendAndCancellation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	s := New(t.TempDir())
	defer s.ServiceShutdown()
	root := t.TempDir()
	_ = os.Mkdir(filepath.Join(root, "album"), 0755)
	_ = os.WriteFile(filepath.Join(root, "album", "一.NCM"), []byte("x"), 0600)
	_ = os.WriteFile(filepath.Join(root, "二.ncm"), []byte("y"), 0600)
	if _, err := s.ScanFolder(root); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	done := s.scanDone
	s.mu.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("scan timeout")
	}
	if s.GetTaskStatus().Total != 2 {
		t.Fatal(s.GetTaskStatus())
	}
	if _, err := s.ScanFolder(root); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	done = s.scanDone
	s.mu.Unlock()
	<-done
	if s.GetTaskStatus().Total != 2 || s.GetScanStatus().Added != 0 {
		t.Fatal("scan duplicate")
	}
	s.CancelScan()
	_ = s.manager.Wait(context.Background())
}
func TestMissingToolsPreventStart(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	s := New(t.TempDir())
	defer s.ServiceShutdown()
	info := s.RetryTools()
	if info.Ready || info.Error == "" {
		t.Fatal(info)
	}
	if _, err := s.StartConversion(); err == nil {
		t.Fatal("missing tools accepted")
	}
}
