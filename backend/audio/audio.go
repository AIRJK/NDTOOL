package audio

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Tools struct {
	FFmpeg  string
	FFprobe string
}

func Bundled(base string) Tools {
	return Tools{filepath.Join(base, "tools", "ffmpeg.exe"), filepath.Join(base, "tools", "ffprobe.exe")}
}

type cappedBuffer struct {
	data  []byte
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) >= b.limit {
		b.data = append(b.data[:0], p[n-b.limit:]...)
	} else {
		if len(b.data)+n > b.limit {
			b.data = b.data[len(b.data)+n-b.limit:]
		}
		b.data = append(b.data, p...)
	}
	return n, nil
}
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)
	cmd.WaitDelay = 3 * time.Second
	return cmd
}
func capture(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := command(ctx, name, args...)
	out := &cappedBuffer{limit: 2 << 20}
	stderr := &cappedBuffer{limit: 64 << 10}
	cmd.Stdout = out
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s 执行失败：%w；%s", filepath.Base(name), err, strings.TrimSpace(string(stderr.data)))
	}
	return out.data, nil
}
func (t Tools) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, p := range []string{t.FFmpeg, t.FFprobe} {
		if s, e := os.Stat(p); e != nil || !s.Mode().IsRegular() {
			return fmt.Errorf("缺少音频工具 %s，请保持 tools 文件夹与程序放在一起", filepath.Base(p))
		}
		if _, err := capture(ctx, p, "-version"); err != nil {
			return err
		}
	}
	enc, err := capture(ctx, t.FFmpeg, "-hide_banner", "-encoders")
	if err != nil {
		return err
	}
	if !strings.Contains(string(enc), "libmp3lame") {
		return fmt.Errorf("随附 FFmpeg 缺少 libmp3lame 编码器，无法转换 MP3")
	}
	return nil
}

type Stream struct {
	Index       int    `json:"index"`
	CodecName   string `json:"codec_name"`
	CodecType   string `json:"codec_type"`
	Duration    string `json:"duration"`
	SampleRate  string `json:"sample_rate"`
	Channels    int    `json:"channels"`
	Disposition struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}
type Probe struct {
	Streams []Stream `json:"streams"`
	Format  struct {
		Name     string            `json:"format_name"`
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
}

func (p Probe) Duration() float64 {
	d, _ := strconv.ParseFloat(p.Format.Duration, 64)
	if d > 0 && !math.IsNaN(d) && !math.IsInf(d, 0) {
		return d
	}
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			d, _ = strconv.ParseFloat(s.Duration, 64)
			if d > 0 && !math.IsNaN(d) && !math.IsInf(d, 0) {
				return d
			}
		}
	}
	return 0
}
func (p Probe) Audio() (Stream, bool) {
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			return s, true
		}
	}
	return Stream{}, false
}
func (p Probe) HasCover() bool {
	for _, s := range p.Streams {
		if s.CodecType == "video" && s.Disposition.AttachedPic == 1 {
			return true
		}
	}
	return false
}
func (t Tools) Probe(ctx context.Context, path string) (Probe, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var p Probe
	data, err := capture(ctx, t.FFprobe, "-v", "error", "-show_entries", "stream=index,codec_name,codec_type,duration,sample_rate,channels:stream_disposition=attached_pic:format=format_name,duration:format_tags", "-of", "json", path)
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return p, fmt.Errorf("无法解析音频信息：%w", err)
	}
	return p, nil
}
func (t Tools) ValidateMP3(ctx context.Context, path string) (Probe, error) {
	var p Probe
	st, err := os.Stat(path)
	if err != nil {
		return p, err
	}
	if st.Size() == 0 {
		return p, fmt.Errorf("输出 MP3 为空")
	}
	p, err = t.Probe(ctx, path)
	if err != nil {
		return p, err
	}
	s, ok := p.Audio()
	if !ok || s.CodecName != "mp3" || p.Format.Name != "mp3" || p.Duration() <= 0 {
		return p, fmt.Errorf("输出未通过 MP3 编码与有效时长校验")
	}
	return p, nil
}

func (t Tools) Transcode(ctx context.Context, source, target string, p Probe, progress func(float64)) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	args := []string{"-hide_banner", "-nostdin", "-y", "-i", source, "-map", "0:a:0"}
	for _, s := range p.Streams {
		if s.CodecType == "video" && s.Disposition.AttachedPic == 1 && (s.CodecName == "png" || s.CodecName == "mjpeg") {
			args = append(args, "-map", fmt.Sprintf("0:%d", s.Index), "-c:v", "copy", "-disposition:v:0", "attached_pic")
			break
		}
	}
	args = append(args, "-map_metadata", "0", "-c:a", "libmp3lame", "-b:a", "320k", "-id3v2_version", "3")
	if s, ok := p.Audio(); ok {
		rate, _ := strconv.Atoi(s.SampleRate)
		if rate != 32000 && rate != 44100 && rate != 48000 {
			args = append(args, "-ar", "44100")
		}
		if s.Channels > 2 {
			args = append(args, "-ac", "2")
		}
	}
	args = append(args, "-progress", "pipe:1", "-nostats", "-f", "mp3", target)
	cmd := command(ctx, t.FFmpeg, args...)
	stderr := &cappedBuffer{limit: 64 << 10}
	cmd.Stderr = stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		_ = pipe.Close()
		return fmt.Errorf("无法启动 FFmpeg：%w", err)
	}
	// os/exec copies Stderr concurrently while this goroutine consumes progress.
	scan := bufio.NewScanner(pipe)
	scan.Buffer(make([]byte, 4096), 64<<10)
	for scan.Scan() {
		key, value, ok := strings.Cut(scan.Text(), "=")
		if !ok {
			continue
		}
		if key == "out_time_us" && p.Duration() > 0 {
			us, e := strconv.ParseFloat(value, 64)
			if e == nil && progress != nil {
				progress(math.Max(0, math.Min(1, us/1e6/p.Duration())))
			}
		}
	}
	readErr := scan.Err()
	if readErr != nil {
		cancel()
		_, _ = io.Copy(io.Discard, pipe)
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if readErr != nil {
		return readErr
	}
	if waitErr != nil {
		return fmt.Errorf("FFmpeg 转码失败：%w；%s", waitErr, strings.TrimSpace(string(stderr.data)))
	}
	return nil
}
