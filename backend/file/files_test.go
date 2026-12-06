package file

import (
	"context"
	"ndtool/backend/model"
	"os"
	"path/filepath"
	"testing"
)

func TestScanRecursionDedupBoundary(t *testing.T) {
	root := t.TempDir()
	_ = os.Mkdir(filepath.Join(root, "sub"), 0755)
	_ = os.WriteFile(filepath.Join(root, "one.NCM"), []byte("a"), 0600)
	_ = os.WriteFile(filepath.Join(root, "sub", "two.ncm"), []byte("b"), 0600)
	_ = os.WriteFile(filepath.Join(root, "ignore.mp3"), nil, 0600)
	for _, recursive := range []bool{false, true} {
		items := []string{}
		if e := Scan(context.Background(), root, recursive, func(i model.FileItem) { items = append(items, i.RelativeDir) }, func() {}); e != nil {
			t.Fatal(e)
		}
		expected := 1
		if recursive {
			expected = 2
		}
		if len(items) != expected {
			t.Fatal(items)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := Scan(ctx, root, true, func(model.FileItem) {}, func() {}); e != context.Canceled {
		t.Fatal(e)
	}
}
func TestTempCleanupConfinement(t *testing.T) {
	output := t.TempDir()
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "precious.ncm"), []byte("original"), 0600)
	if e := CleanupTemp(output, outside); e == nil {
		t.Fatal("allowed outside cleanup")
	}
	if e := CleanupTemp(output, output); e == nil {
		t.Fatal("allowed root cleanup")
	}
	dir, e := NewTemp(output, "batch", "file")
	if e != nil {
		t.Fatal(e)
	}
	if e = CleanupTemp(output, dir); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(outside, "precious.ncm")); e != nil {
		t.Fatal("source deleted")
	}
}
