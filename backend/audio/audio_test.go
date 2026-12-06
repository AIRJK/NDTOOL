package audio

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("NDTOOL_AUDIO_TEST_HELPER"); mode != "" {
		arg := ""
		if len(os.Args) > 1 {
			arg = os.Args[1]
		}
		switch {
		case mode == "crash":
			fmt.Fprint(os.Stderr, "测试工具异常退出")
			os.Exit(23)
		case arg == "-version":
			fmt.Println("test-tool 1.0")
		case arg == "-hide_banner":
			if mode == "no-encoder" {
				fmt.Println("pcm_s16le")
			} else {
				fmt.Println("libmp3lame")
			}
		case mode == "invalid-json":
			fmt.Println("bad JSON")
		case mode == "wrong-codec":
			fmt.Println(`{"streams":[{"codec_type":"audio","codec_name":"flac"}],"format":{"format_name":"mp3","duration":"1"}}`)
		case mode == "invalid-duration":
			fmt.Println(`{"streams":[{"codec_type":"audio","codec_name":"mp3"}],"format":{"format_name":"mp3","duration":"NaN"}}`)
		default:
			fmt.Println(`{"streams":[],"format":{"format_name":"mp3","duration":"0"}}`)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestToolPreflightFailures(t *testing.T) {
	for _, mode := range []string{"no-encoder", "crash"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("NDTOOL_AUDIO_TEST_HELPER", mode)
			tools := Tools{FFmpeg: os.Args[0], FFprobe: os.Args[0]}
			if e := tools.Check(context.Background()); e == nil {
				t.Fatal("bad tool accepted")
			}
		})
	}
	if e := (Tools{FFmpeg: filepath.Join(t.TempDir(), "missing.exe")}).Check(context.Background()); e == nil {
		t.Fatal("missing FFmpeg accepted")
	}
}
func TestRejectsInvalidProbeResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.mp3")
	_ = os.WriteFile(path, []byte("data"), 0600)
	for _, mode := range []string{"invalid-json", "wrong-codec", "invalid-duration", "no-audio"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("NDTOOL_AUDIO_TEST_HELPER", mode)
			if _, err := (Tools{FFprobe: os.Args[0]}).ValidateMP3(context.Background(), path); err == nil {
				t.Fatal("invalid MP3 accepted")
			}
		})
	}
}
func TestCancelledProcess(t *testing.T) {
	t.Setenv("NDTOOL_AUDIO_TEST_HELPER", "crash")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	_, err := capture(ctx, os.Args[0], "-version")
	if err != context.Canceled || time.Since(started) > time.Second {
		t.Fatal(err)
	}
}
func TestStderrIsBounded(t *testing.T) {
	b := &cappedBuffer{limit: 20}
	_, _ = b.Write([]byte(strings.Repeat("a", 1000)))
	_, _ = b.Write([]byte("end"))
	if len(b.data) != 20 || !strings.HasSuffix(string(b.data), "end") {
		t.Fatal(string(b.data))
	}
}
