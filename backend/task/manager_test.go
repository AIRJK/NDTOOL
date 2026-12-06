package task

import (
	"context"
	"errors"
	"fmt"
	"ndtool/backend/config"
	"ndtool/backend/model"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type convertFunc func(context.Context, model.FileItem, config.Config, string, func(string, float64)) (string, string, error)

func (f convertFunc) Convert(ctx context.Context, i model.FileItem, c config.Config, id string, p func(string, float64)) (string, string, error) {
	return f(ctx, i, c, id, p)
}
func TestWorkerIsolationAndRerun(t *testing.T) {
	var active, maxActive atomic.Int32
	engine := convertFunc(func(ctx context.Context, i model.FileItem, c config.Config, id string, p func(string, float64)) (string, string, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			old := maxActive.Load()
			if n <= old || maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		p("decrypting", 15)
		time.Sleep(5 * time.Millisecond)
		switch i.Name {
		case "panic":
			panic("bad metadata")
		case "fail":
			return "", "", errors.New("磁盘空间不足")
		}
		return "complete.mp3", "", nil
	})
	m := New(engine, nil, nil)
	items := []model.FileItem{}
	for i := 0; i < 20; i++ {
		name := fmt.Sprint(i)
		if i == 0 {
			name = "panic"
		}
		if i == 1 {
			name = "fail"
		}
		items = append(items, model.FileItem{ID: name, Name: name, Path: filepath.Join(t.TempDir(), name)})
	}
	if n, e := m.Add(items); n != 20 || e != nil {
		t.Fatal(n, e)
	}
	c := config.Defaults(t.TempDir())
	c.WorkerCount = 4
	for run := 0; run < 2; run++ {
		if _, e := m.Start(context.Background(), c); e != nil {
			t.Fatal(e)
		}
		if e := m.Clear(); e == nil {
			t.Fatal("clear allowed during conversion")
		}
		if _, e := m.Start(context.Background(), c); e == nil {
			t.Fatal("double start allowed")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if e := m.Wait(ctx); e != nil {
			t.Fatal(e)
		}
		cancel()
		s := m.Status()
		if s.Success != 18 || s.Failed != 2 || s.Completed != 20 || s.Total != 20 || s.Running || s.Overall != 100 {
			t.Fatal(s.Summary)
		}
		if maxActive.Load() > 4 || maxActive.Load() < 2 {
			t.Fatal("invalid concurrency")
		}
		data, e := os.ReadFile(s.LogPath)
		if e != nil || !strings.Contains(string(data), "磁盘空间不足") {
			t.Fatal("missing log", e)
		}
	}
}
func TestCancellationCountsAndNoLaterStarts(t *testing.T) {
	started := make(chan struct{}, 2)
	var called atomic.Int32
	m := New(convertFunc(func(ctx context.Context, i model.FileItem, c config.Config, id string, p func(string, float64)) (string, string, error) {
		called.Add(1)
		p("transcoding", 50)
		started <- struct{}{}
		<-ctx.Done()
		return "", "", ctx.Err()
	}), nil, nil)
	items := []model.FileItem{}
	for i := 0; i < 100; i++ {
		id := fmt.Sprint(i)
		items = append(items, model.FileItem{ID: id, Path: id, Name: id})
	}
	_, _ = m.Add(items)
	c := config.Defaults(t.TempDir())
	if _, e := m.Start(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			t.Fatal("workers didn't start")
		}
	}
	m.Cancel()
	m.Cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if e := m.Wait(ctx); e != nil {
		t.Fatal(e)
	}
	s := m.Status()
	if s.Cancelled != 100 || s.Failed != 0 || s.Success != 0 || s.Completed != 100 || s.Overall >= 100 {
		t.Fatal(s.Summary)
	}
	if called.Load() != 2 {
		t.Fatalf("started %d tasks after cancel", called.Load())
	}
}
func TestConcurrentSnapshots(t *testing.T) {
	m := New(convertFunc(func(context.Context, model.FileItem, config.Config, string, func(string, float64)) (string, string, error) {
		return "done", "", nil
	}), nil, nil)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				id := fmt.Sprintf("%d-%d", i, j)
				_, _ = m.Add([]model.FileItem{{ID: id, Path: id}})
				_ = m.Status()
			}
		}(i)
	}
	wg.Wait()
	if m.Status().Total != 1600 {
		t.Fatal("lost files")
	}
}
