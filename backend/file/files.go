package file

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"ndtool/backend/model"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func ID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func Key(path string) string { return strings.ToLower(filepath.Clean(path)) }
func Inspect(path, root string) (model.FileItem, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return model.FileItem{}, err
	}
	if !strings.EqualFold(filepath.Ext(abs), ".ncm") {
		return model.FileItem{}, fmt.Errorf("只支持添加 .ncm 文件")
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return model.FileItem{}, fmt.Errorf("无法访问文件 %s：%w", filepath.Base(abs), err)
	}
	if !info.Mode().IsRegular() {
		return model.FileItem{}, fmt.Errorf("不是普通文件：%s", filepath.Base(abs))
	}
	relative := ""
	if root != "" {
		relative, err = filepath.Rel(root, filepath.Dir(abs))
		if err != nil || !filepath.IsLocal(relative) {
			return model.FileItem{}, fmt.Errorf("文件不在扫描目录中")
		}
		if relative == "." {
			relative = ""
		}
	}
	return model.FileItem{ID: ID(), Path: abs, Name: info.Name(), Size: info.Size(), RelativeDir: relative, Status: "pending", Stage: "pending"}, nil
}

// WalkDir never follows symlinks; unreadable directories are skipped, not fatal.
func Scan(ctx context.Context, root string, recursive bool, visit func(model.FileItem), skipped func()) error {
	info, err := os.Lstat(root)
	if err != nil {
		return fmt.Errorf("无法打开扫描目录：%w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("请选择普通文件夹，不能扫描目录链接")
	}
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			skipped()
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			skipped()
			return nil
		}
		if entry.IsDir() {
			if path != root && (!recursive || entry.Name() == ".ndtool-temp") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".ncm") {
			return nil
		}
		item, err := Inspect(path, root)
		if err != nil {
			skipped()
			return nil
		}
		visit(item)
		return nil
	})
}

func CheckOutput(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("无法创建导出目录，请选择其他目录：%w", err)
	}
	f, err := os.CreateTemp(dir, ".ndtool-write-test-")
	if err != nil {
		return fmt.Errorf("导出目录不可写，请选择其他目录：%w", err)
	}
	name := f.Name()
	closeErr := f.Close()
	removeErr := os.Remove(name)
	if closeErr != nil {
		return closeErr
	}
	return removeErr
}

func Copy(ctx context.Context, source, target string) (err error) {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() {
		if e := in.Close(); err == nil {
			err = e
		}
	}()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			_ = os.Remove(target)
		}
	}()
	buf := make([]byte, 64<<10)
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, e := in.Read(buf)
		if n > 0 {
			written, we := out.Write(buf[:n])
			if we != nil {
				return we
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	return out.Sync()
}

// Commit relies on an OS atomic, no-replace operation, including between processes.
func Commit(ctx context.Context, source, outputDir, relative, name string) (string, error) {
	if relative != "" && !filepath.IsLocal(relative) {
		return "", fmt.Errorf("导出子目录无效")
	}
	dir := filepath.Join(outputDir, relative)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	// Reject preexisting junctions/symlinks inside the managed output tree.
	for path := dir; Key(path) != Key(outputDir); path = filepath.Dir(path) {
		st, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("导出子目录包含链接，已停止写入")
		}
		if filepath.Dir(path) == path {
			return "", fmt.Errorf("导出目录越界")
		}
	}
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	for i := 0; i < 100000; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		candidate := base + ".mp3"
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d).mp3", base, i)
		}
		target := filepath.Join(dir, candidate)
		if err := moveNoReplace(source, target); err == nil {
			return target, nil
		} else if os.IsExist(err) {
			continue
		} else {
			return "", fmt.Errorf("提交输出文件失败：%w", err)
		}
	}
	return "", fmt.Errorf("同名文件过多，无法生成输出名称")
}

const tempMarker = "NDTOOL_TEMP_V1\n"

func TempRoot(output string) (string, error) {
	root := filepath.Join(output, ".ndtool-temp")
	if info, err := os.Lstat(root); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return "", fmt.Errorf("临时目录被其他文件或链接占用")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	return root, nil
}
func NewTemp(output, taskID, fileID string) (string, error) {
	root, err := TempRoot(output)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(root, "task-"+taskID+"-file-"+fileID+"-")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, ".owner"), []byte(tempMarker), 0600); err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	return dir, nil
}
func CleanupTemp(output, dir string) error {
	root := filepath.Join(output, ".ndtool-temp")
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) || rel == "." || filepath.Dir(rel) != "." || !strings.HasPrefix(rel, "task-") {
		return fmt.Errorf("拒绝清理非本程序临时目录")
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("临时目录不能是链接")
	}
	marker := filepath.Join(dir, ".owner")
	markerInfo, err := os.Lstat(marker)
	if err != nil || !markerInfo.Mode().IsRegular() || markerInfo.Size() != int64(len(tempMarker)) {
		return fmt.Errorf("临时目录所有权标记无效")
	}
	data, err := os.ReadFile(marker)
	if err != nil || string(data) != tempMarker {
		return fmt.Errorf("临时目录所有权标记无效")
	}
	return os.RemoveAll(dir)
}
func CleanupStale(output string) error {
	root, err := TempRoot(output)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "task-") {
			info, err := e.Info()
			if err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
				if err = CleanupTemp(output, filepath.Join(root, e.Name())); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
