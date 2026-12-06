package logger

import (
	"fmt"
	"io"
	"log/slog"
	"ndtool/backend/config"
	"ndtool/backend/model"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func Runtime() (*slog.Logger, io.Closer, error) {
	dir := filepath.Join(config.LocalDir(), "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return slog.Default(), nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, time.Now().Format("2006-01-02")+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return slog.Default(), nil, err
	}
	return slog.New(slog.NewTextHandler(f, nil)), f, nil
}
func Report(output string, task model.TaskInfo, started time.Time) (path string, err error) {
	needed := task.Failed > 0
	for _, f := range task.Files {
		if f.Warning != "" {
			needed = true
			break
		}
	}
	if !needed {
		return "", nil
	}
	path = filepath.Join(output, "NDTOOL_失败日志_"+started.Format("20060102_150405")+"_"+task.TaskID[:8]+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer func() {
		if e := f.Close(); err == nil {
			err = e
		}
	}()
	var b strings.Builder
	fmt.Fprintf(&b, "NDTOOL 转换任务日志\r\n==============================\r\n任务开始时间：%s\r\n任务结束时间：%s\r\n总文件数：%d\r\n成功数量：%d\r\n失败数量：%d\r\n取消数量：%d\r\n\r\n", started.Format("2006-01-02 15:04:05"), time.Now().Format("2006-01-02 15:04:05"), task.Total, task.Success, task.Failed, task.Cancelled)
	if _, err = io.WriteString(f, b.String()); err != nil {
		return path, err
	}
	for _, item := range task.Files {
		if item.Status != "failed" && item.Warning == "" {
			continue
		}
		status := "失败"
		if item.Status != "failed" {
			status = "成功，存在元数据或清理提示"
		}
		if _, err = fmt.Fprintf(f, "------------------------------\r\n原始文件：%s\r\n转换结果：%s\r\n失败阶段：%s\r\n失败原因：%s\r\n其他提示：%s\r\n\r\n", item.Path, status, model.StageName(item.Stage), item.Error, item.Warning); err != nil {
			return path, err
		}
	}
	err = f.Sync()
	return path, err
}
