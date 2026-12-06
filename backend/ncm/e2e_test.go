//go:build ndtool_test

package ncm_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
	"ndtool/backend/audio"
	"ndtool/backend/config"
	files "ndtool/backend/file"
	"ndtool/backend/model"
	"ndtool/backend/ncm"
	"ndtool/backend/task"
	"ndtool/internal/testsupport"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRealAudioEndToEnd(t *testing.T) {
	base, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	tools := audio.Bundled(base)
	ctx := context.Background()
	dir := t.TempDir()
	fixture, err := testsupport.Generate(ctx, dir, tools)
	if err != nil {
		t.Fatal(err)
	}
	engine := &ncm.Engine{Tools: tools}
	for _, tc := range []struct {
		name, path     string
		cover, warning bool
	}{{"mp3_copy", fixture.MP3, false, false}, {"flac_transcode", fixture.FLAC, false, false}, {"mp3_cover", fixture.CoverMP3, true, false}, {"flac_cover", fixture.CoverFLAC, true, false}, {"missing_metadata_3x_layout", fixture.NoMetadata, false, false}, {"broken_metadata_fallback", fixture.BadMetadata, false, true}, {"broken_cover_fallback", fixture.BadCover, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			item, e := files.Inspect(tc.path, "")
			if e != nil {
				t.Fatal(e)
			}
			original, e := os.ReadFile(tc.path)
			if e != nil {
				t.Fatal(e)
			}
			before := sha256.Sum256(original)
			c := config.Defaults(t.TempDir())
			if e = files.CheckOutput(c.OutputDir); e != nil {
				t.Fatal(e)
			}
			last := 0.0
			output, warning, e := engine.Convert(ctx, item, c, files.ID(), func(stage string, p float64) {
				if p < last {
					t.Errorf("progress regressed %v => %v", last, p)
				}
				last = p
			})
			if e != nil {
				t.Fatal(e)
			}
			p, e := tools.ValidateMP3(ctx, output)
			if e != nil {
				t.Fatal(e)
			}
			if p.HasCover() != tc.cover {
				t.Fatalf("cover=%v want %v", p.HasCover(), tc.cover)
			}
			if tc.warning && warning == "" {
				t.Fatal("missing fallback warning")
			}
			if !tc.warning && warning != "" {
				t.Fatal(warning)
			}
			if tc.name != "missing_metadata_3x_layout" && tc.name != "broken_metadata_fallback" {
				if p.Format.Tags["title"] != "测试音 · 夏日" || p.Format.Tags["artist"] != "NDTOOL 测试" || p.Format.Tags["album"] != "合成音频测试集" {
					t.Fatalf("metadata not retained: %#v", p.Format.Tags)
				}
			}
			if tc.name == "mp3_copy" || tc.name == "mp3_cover" || tc.name == "missing_metadata_3x_layout" {
				if packetHash(t, tools.FFmpeg, fixture.RawMP3) != packetHash(t, tools.FFmpeg, output) {
					t.Fatal("MP3 audio packets changed")
				}
			}
			after, e := os.ReadFile(tc.path)
			if e != nil {
				t.Fatal(e)
			}
			if sha256.Sum256(after) != before {
				t.Fatal("source changed")
			}
			assertClean(t, c.OutputDir)
		})
	}
	t.Run("corrupt_and_unsupported", func(t *testing.T) {
		for _, path := range []string{fixture.Empty, fixture.Truncated, fixture.Unknown} {
			item, _ := files.Inspect(path, "")
			c := config.Defaults(t.TempDir())
			_ = files.CheckOutput(c.OutputDir)
			if out, _, e := engine.Convert(ctx, item, c, files.ID(), func(string, float64) {}); e == nil || out != "" {
				t.Fatalf("accepted %s: %v", path, e)
			}
			assertClean(t, c.OutputDir)
		}
	})
	t.Run("100_files_four_workers_collision_and_isolation", func(t *testing.T) {
		m := task.New(engine, nil, nil)
		batchDir := t.TempDir()
		items := []model.FileItem{}
		for i := 0; i < 100; i++ {
			sub := filepath.Join(batchDir, fmt.Sprint(i))
			if e := os.Mkdir(sub, 0755); e != nil {
				t.Fatal(e)
			}
			path := filepath.Join(sub, "同名.ncm")
			source := fixture.MP3
			if i%2 == 0 {
				source = fixture.FLAC
			}
			if e := files.Copy(ctx, source, path); e != nil {
				t.Fatal(e)
			}
			item, _ := files.Inspect(path, "")
			items = append(items, item)
		}
		bad, _ := files.Inspect(fixture.Empty, "")
		items = append(items, bad)
		if _, e := m.Add(items); e != nil {
			t.Fatal(e)
		}
		if count, e := m.Add(items); e != nil || count != 0 {
			t.Fatal("duplicates accepted")
		}
		c := config.Defaults(t.TempDir())
		c.WorkerCount = 4
		_ = files.CheckOutput(c.OutputDir)
		existing := filepath.Join(c.OutputDir, "同名.mp3")
		_ = os.WriteFile(existing, []byte("existing-user-file"), 0600)
		if _, e := m.Start(ctx, c); e != nil {
			t.Fatal(e)
		}
		wait, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		if e := m.Wait(wait); e != nil {
			t.Fatal(e)
		}
		s := m.Status()
		if s.Success != 100 || s.Failed != 1 || s.Total != 101 || s.Running || s.Overall != 100 {
			t.Fatalf("bad summary: %+v", s.Summary)
		}
		data, _ := os.ReadFile(existing)
		if string(data) != "existing-user-file" {
			t.Fatal("existing file overwritten")
		}
		outputs := map[string]bool{}
		for _, f := range s.Files {
			if f.Status == "success" {
				if outputs[f.OutputPath] {
					t.Fatal("collision")
				}
				outputs[f.OutputPath] = true
				if _, e := tools.ValidateMP3(ctx, f.OutputPath); e != nil {
					t.Fatal(e)
				}
			}
		}
		if _, e := os.Stat(s.LogPath); e != nil {
			t.Fatal(e)
		}
		assertClean(t, c.OutputDir)
	})
	t.Run("real_ffmpeg_cancellation", func(t *testing.T) {
		long := filepath.Join(t.TempDir(), "长音频.ncm")
		if e := ncmcrypt.WriteTestFixture(long, fixture.LongFLAC, nil, nil, false); e != nil {
			t.Fatal(e)
		}
		item, _ := files.Inspect(long, "")
		c := config.Defaults(t.TempDir())
		_ = files.CheckOutput(c.OutputDir)
		cancelCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		started := time.Now()
		seen := false
		out, _, e := engine.Convert(cancelCtx, item, c, files.ID(), func(stage string, p float64) {
			if stage == "transcoding" && p > 45 {
				seen = true
				cancel()
			}
		})
		if !seen || !errors.Is(e, context.Canceled) || out != "" {
			t.Fatalf("not cancelled from real progress: seen=%v error=%v", seen, e)
		}
		if time.Since(started) > 20*time.Second {
			t.Fatal("cancellation too slow")
		}
		assertClean(t, c.OutputDir)
	})
	t.Run("decode_cancellation", func(t *testing.T) {
		decoder, e := ncmcrypt.NewNeteaseCloudMusic(fixture.MP3)
		if e != nil {
			t.Fatal(e)
		}
		defer decoder.Close()
		cancelCtx, cancel := context.WithCancel(ctx)
		dir := t.TempDir()
		_, e = decoder.DumpWithOptions(ncmcrypt.DumpOptions{Context: cancelCtx, TargetDir: dir, Progress: func(int64, int64) { cancel() }})
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
		left, _ := os.ReadDir(dir)
		if len(left) != 0 {
			t.Fatal("partial dump leaked")
		}
	})
	t.Run("concurrent_no_replace_commit", func(t *testing.T) {
		out := t.TempDir()
		var wg sync.WaitGroup
		errs := make(chan error, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				src := filepath.Join(out, fmt.Sprintf("src-%d", i))
				if e := os.WriteFile(src, []byte(fmt.Sprint(i)), 0600); e != nil {
					errs <- e
					return
				}
				_, e := files.Commit(ctx, src, out, "", "same.ncm")
				errs <- e
			}(i)
		}
		wg.Wait()
		close(errs)
		for e := range errs {
			if e != nil {
				t.Fatal(e)
			}
		}
		names, _ := filepath.Glob(filepath.Join(out, "same*.mp3"))
		if len(names) != 20 {
			t.Fatalf("only %d committed", len(names))
		}
	})
}
func packetHash(t *testing.T, ffmpeg, path string) string {
	t.Helper()
	cmd := exec.Command(ffmpeg, "-v", "error", "-nostdin", "-i", path, "-map", "0:a:0", "-c:a", "copy", "-f", "hash", "-hash", "sha256", "-")
	var err bytes.Buffer
	cmd.Stderr = &err
	data, e := cmd.Output()
	if e != nil {
		t.Fatalf("hash failed: %v %s", e, err.String())
	}
	return strings.TrimSpace(string(data))
}
func assertClean(t *testing.T, output string) {
	t.Helper()
	entries, e := os.ReadDir(filepath.Join(output, ".ndtool-temp"))
	if e != nil && !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary files remain: %v", entries)
	}
}
