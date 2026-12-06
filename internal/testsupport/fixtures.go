//go:build ndtool_test

package testsupport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
	"image"
	"image/color"
	"image/png"
	"ndtool/backend/audio"
	"os"
	"os/exec"
	"path/filepath"
)

type Fixtures struct {
	MP3         string
	FLAC        string
	CoverMP3    string
	CoverFLAC   string
	NoMetadata  string
	BadMetadata string
	BadCover    string
	Unknown     string
	Empty       string
	Truncated   string
	RawMP3      string
	RawFLAC     string
	LongFLAC    string
}

func Run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	data, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, data)
	}
	return nil
}
func Generate(ctx context.Context, base string, t audio.Tools) (Fixtures, error) {
	var f Fixtures
	if err := t.Check(ctx); err != nil {
		return f, err
	}
	for _, dir := range []string{"raw", "samples", "samples/专辑甲", "samples/专辑乙"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0755); err != nil {
			return f, err
		}
	}
	f.RawMP3 = filepath.Join(base, "raw", "tone.mp3")
	f.RawFLAC = filepath.Join(base, "raw", "tone.flac")
	f.LongFLAC = filepath.Join(base, "raw", "long.flac")
	for _, format := range []string{"mp3", "flac"} {
		args := []string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "lavfi", "-i", "sine=frequency=523.25:sample_rate=44100:duration=2", "-ac", "2"}
		if format == "mp3" {
			args = append(args, "-c:a", "libmp3lame", "-b:a", "192k", "-id3v2_version", "3")
		} else {
			args = append(args, "-c:a", "flac")
		}
		args = append(args, filepath.Join(base, "raw", "tone."+format))
		if err := Run(t.FFmpeg, args...); err != nil {
			return f, err
		}
	}
	if err := Run(t.FFmpeg, "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=180", "-ac", "2", "-c:a", "flac", f.LongFLAC); err != nil {
		return f, err
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 8), 100, uint8(y * 8), 255})
		}
	}
	var cover bytes.Buffer
	if err := png.Encode(&cover, img); err != nil {
		return f, err
	}
	meta := func(format string) []byte {
		b, _ := json.Marshal(map[string]any{"musicName": "测试音 · 夏日", "artist": [][]any{{"NDTOOL 测试", 1}}, "album": "合成音频测试集", "format": format})
		return b
	}
	f.MP3 = filepath.Join(base, "samples", "中文歌曲.ncm")
	f.FLAC = filepath.Join(base, "samples", "日本語 & 特殊 (测试).NCM")
	f.CoverMP3 = filepath.Join(base, "samples", "专辑甲", "同名.ncm")
	f.CoverFLAC = filepath.Join(base, "samples", "专辑乙", "同名.ncm")
	f.NoMetadata = filepath.Join(base, "samples", "3.x 无封面与元数据.ncm")
	f.BadMetadata = filepath.Join(base, "samples", "元数据损坏.ncm")
	f.BadCover = filepath.Join(base, "samples", "封面损坏.ncm")
	f.Unknown = filepath.Join(base, "samples", "未知音频.ncm")
	f.Empty = filepath.Join(base, "samples", "空文件.ncm")
	f.Truncated = filepath.Join(base, "samples", "截断文件.ncm")
	for _, v := range []struct {
		path, raw, format string
		cover, metadata   []byte
		bad               bool
	}{{f.MP3, f.RawMP3, "mp3", nil, meta("mp3"), false}, {f.FLAC, f.RawFLAC, "flac", nil, meta("flac"), false}, {f.CoverMP3, f.RawMP3, "mp3", cover.Bytes(), meta("mp3"), false}, {f.CoverFLAC, f.RawFLAC, "flac", cover.Bytes(), meta("flac"), false}, {f.NoMetadata, f.RawMP3, "mp3", nil, nil, false}, {f.BadMetadata, f.RawFLAC, "flac", nil, nil, true}, {f.BadCover, f.RawFLAC, "flac", []byte("bad image"), meta("flac"), false}} {
		if err := ncmcrypt.WriteTestFixture(v.path, v.raw, v.metadata, v.cover, v.bad); err != nil {
			return f, err
		}
	}
	unknown := filepath.Join(base, "raw", "unknown.bin")
	if err := os.WriteFile(unknown, []byte("RIFFnot-a-supported-audio-stream"), 0600); err != nil {
		return f, err
	}
	if err := ncmcrypt.WriteTestFixture(f.Unknown, unknown, nil, nil, false); err != nil {
		return f, err
	}
	if err := os.WriteFile(f.Empty, nil, 0600); err != nil {
		return f, err
	}
	if err := os.WriteFile(f.Truncated, []byte("CTENFDAM\x00\x00\xff\xff\xff\xff"), 0600); err != nil {
		return f, err
	}
	return f, nil
}
