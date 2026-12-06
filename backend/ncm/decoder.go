package ncm

import (
	"context"
	"fmt"
	"git.taurusxin.com/taurusxin/ncmdump-go/ncmcrypt"
	"log/slog"
	"ndtool/backend/audio"
	"ndtool/backend/config"
	files "ndtool/backend/file"
	"ndtool/backend/model"
	"path/filepath"
	"strings"
)

type Engine struct {
	Tools audio.Tools
	Log   *slog.Logger
}

func (e *Engine) Convert(ctx context.Context, item model.FileItem, c config.Config, taskID string, progress func(string, float64)) (output, warning string, err error) {
	progress("checking", 0)
	if _, err = files.Inspect(item.Path, ""); err != nil {
		return
	}
	work, err := files.NewTemp(c.OutputDir, taskID, item.ID)
	if err != nil {
		return "", "", fmt.Errorf("无法创建临时工作目录：%w", err)
	}
	defer func() {
		if cleanupErr := files.CleanupTemp(c.OutputDir, work); cleanupErr != nil {
			warning = strings.TrimSpace(warning + " 临时文件清理失败：" + cleanupErr.Error())
			if e.Log != nil {
				e.Log.Warn("临时文件清理失败", "path", work, "error", cleanupErr)
			}
		}
	}()
	decoder, err := ncmcrypt.NewNeteaseCloudMusic(item.Path)
	if err != nil {
		return "", "", err
	}
	defer func() {
		if closeErr := decoder.Close(); closeErr != nil {
			warning = strings.TrimSpace(warning + " 关闭源文件失败：" + closeErr.Error())
		}
	}()
	progress("decrypting", 1)
	dump, err := decoder.DumpWithOptions(ncmcrypt.DumpOptions{Context: ctx, TargetDir: work, Progress: func(done, total int64) { progress("decrypting", 1+39*float64(done)/float64(total)) }})
	if err != nil {
		return "", "", err
	}
	warning = strings.Join(decoder.Warnings(), "；")
	progress("identifying", 41)
	originalProbe, err := e.Tools.Probe(ctx, dump.OutputPath)
	if err != nil {
		return "", warning, fmt.Errorf("解密音频识别失败：%w", err)
	}
	stream, ok := originalProbe.Audio()
	if !ok || (stream.CodecName != "mp3" && stream.CodecName != "flac") || stream.CodecName != dump.Format || originalProbe.Duration() <= 0 {
		return "", warning, fmt.Errorf("解密结果缺少有效的 MP3 / FLAC 音频流")
	}
	progress("metadata", 43)
	metadataCopy := filepath.Join(work, "metadata."+dump.Format)
	source := dump.OutputPath
	if copyErr := files.Copy(ctx, source, metadataCopy); copyErr != nil {
		if ctx.Err() != nil {
			return "", warning, ctx.Err()
		}
		warning += "；元数据工作副本创建失败，使用原始音频：" + copyErr.Error()
	} else {
		if _, metaErr := decoder.FixMetadataToContext(ctx, metadataCopy, false); metaErr != nil {
			if ctx.Err() != nil {
				return "", warning, ctx.Err()
			}
			warning += "；元数据修复失败，使用原始音频：" + metaErr.Error()
		} else {
			if p, probeErr := e.Tools.Probe(ctx, metadataCopy); probeErr == nil {
				if s, valid := p.Audio(); valid && s.CodecName == stream.CodecName && p.Duration() > 0 {
					source = metadataCopy
					originalProbe = p
				} else {
					warning += "；元数据副本校验失败，使用原始音频"
				}
			} else {
				if ctx.Err() != nil {
					return "", warning, ctx.Err()
				}
				warning += "；元数据副本无法读取，使用原始音频"
			}
		}
	}
	result := source
	if dump.Format == ncmcrypt.Flac {
		progress("transcoding", 45)
		result = filepath.Join(work, "output.part.mp3")
		if err = e.Tools.Transcode(ctx, source, result, originalProbe, func(value float64) { progress("transcoding", 45+47*value) }); err != nil {
			return "", warning, err
		}
	}
	progress("validating", 94)
	validated, err := e.Tools.ValidateMP3(ctx, result)
	if err != nil {
		return "", warning, err
	}
	if originalProbe.HasCover() && !validated.HasCover() {
		warning += "；音频已转换，但封面未能保留"
	}
	if err = ctx.Err(); err != nil {
		return "", warning, err
	}
	progress("finalizing", 98)
	relative := ""
	if c.PreserveDirectoryStructure {
		relative = item.RelativeDir
	}
	output, err = files.Commit(ctx, result, c.OutputDir, relative, item.Name)
	if err != nil {
		return "", warning, err
	}
	// Once atomically committed the file remains successful, even if cancellation races.
	if e.Log != nil {
		e.Log.Info("转换成功", "source", item.Path, "output", output)
	}
	return output, strings.Trim(warning, "； "), nil
}
