package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	OutputDir                  string `json:"outputDir"`
	WorkerCount                int    `json:"workerCount"`
	MP3Bitrate                 string `json:"mp3Bitrate"`
	ScanSubdirectories         bool   `json:"scanSubdirectories"`
	PreserveDirectoryStructure bool   `json:"preserveDirectoryStructure"`
	NetworkAccess              bool   `json:"networkAccess"`
	OverwriteExisting          bool   `json:"overwriteExisting"`
}
type Store struct {
	Base string
	Path string
}

func Defaults(base string) Config {
	return Config{OutputDir: filepath.Join(base, "output"), WorkerCount: 2, MP3Bitrate: "320k", ScanSubdirectories: true, PreserveDirectoryStructure: true}
}
func LocalDir() string {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return filepath.Join(dir, "NDTOOL")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "NDTOOL")
}
func Normalise(c Config, base string) Config {
	if c.WorkerCount < 1 || c.WorkerCount > 4 {
		c.WorkerCount = 2
	}
	c.MP3Bitrate = "320k"
	c.NetworkAccess = false
	c.OverwriteExisting = false
	if strings.TrimSpace(c.OutputDir) == "" {
		c.OutputDir = filepath.Join(base, "output")
	}
	if !filepath.IsAbs(c.OutputDir) {
		c.OutputDir = filepath.Join(base, c.OutputDir)
	}
	c.OutputDir = filepath.Clean(c.OutputDir)
	return c
}
func Load(base string) (*Store, Config, []string) {
	s := &Store{Base: base, Path: filepath.Join(base, "config.json")}
	c := Defaults(base)
	var warnings []string
	fallback := filepath.Join(LocalDir(), "config.json")
	if f, e := os.Stat(fallback); e == nil {
		if primary, e := os.Stat(s.Path); os.IsNotExist(e) || (e == nil && f.ModTime().After(primary.ModTime())) {
			s.Path = fallback
		}
	}
	var data []byte
	input, err := os.Open(s.Path)
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(input, (1<<20)+1))
		if closeErr := input.Close(); err == nil {
			err = closeErr
		}
	}
	if err == nil {
		if len(data) > 1<<20 || json.Unmarshal(data, &c) != nil {
			warnings = append(warnings, "配置文件损坏，已恢复默认设置")
			c = Defaults(base)
			backup := s.Path + ".broken-" + time.Now().Format("20060102-150405")
			if e := os.Rename(s.Path, backup); e != nil {
				warnings = append(warnings, "无法备份损坏配置："+e.Error())
			}
		}
	} else if !os.IsNotExist(err) {
		warnings = append(warnings, "无法读取配置，已使用默认设置："+err.Error())
	}
	c = Normalise(c, base)
	if err = s.Save(c); err != nil {
		warnings = append(warnings, err.Error())
	}
	return s, c, warnings
}
func (s *Store) Save(c Config) error {
	c = Normalise(c, s.Base)
	if c.OutputDir == filepath.Join(s.Base, "output") {
		c.OutputDir = "./output"
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err = atomicWrite(s.Path, data); err == nil {
		return nil
	}
	fallback := filepath.Join(LocalDir(), "config.json")
	if e := os.MkdirAll(filepath.Dir(fallback), 0700); e != nil {
		return fmt.Errorf("无法保存配置：%w", e)
	}
	if e := atomicWrite(fallback, data); e != nil {
		return fmt.Errorf("无法保存配置：%w", e)
	}
	s.Path = fallback
	return nil
}
func atomicWrite(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".ndtool-config-")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer func() { _ = f.Close(); _ = os.Remove(temp) }()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(temp, path)
}
