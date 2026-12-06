package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
	"io"
	"log/slog"
	"ndtool/backend/audio"
	"ndtool/backend/config"
	files "ndtool/backend/file"
	"ndtool/backend/logger"
	"ndtool/backend/model"
	"ndtool/backend/ncm"
	"ndtool/backend/platform"
	"ndtool/backend/task"
	"path/filepath"
	"sync"
	"time"
)

type AppInfo struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Ready    bool     `json:"ready"`
	Checking bool     `json:"checking"`
	Error    string   `json:"error"`
	Warnings []string `json:"warnings"`
}
type AppService struct {
	mu         sync.Mutex
	app        *application.App
	window     *application.WebviewWindow
	ctx        context.Context
	cancel     context.CancelFunc
	store      *config.Store
	config     config.Config
	manager    *task.Manager
	tools      audio.Tools
	info       AppInfo
	scan       model.ScanInfo
	scanCancel context.CancelFunc
	scanDone   chan struct{}
	log        *slog.Logger
	logCloser  io.Closer
}

func New(base string) *AppService {
	store, c, warnings := config.Load(base)
	log, closer, logErr := logger.Runtime()
	if logErr != nil {
		warnings = append(warnings, "运行日志不可用："+logErr.Error())
	}
	if err := files.CheckOutput(c.OutputDir); err != nil {
		warnings = append(warnings, err.Error())
	} else if err := files.CleanupStale(c.OutputDir); err != nil {
		warnings = append(warnings, "过期临时文件清理提示："+err.Error())
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	close(done)
	s := &AppService{store: store, config: c, tools: audio.Bundled(base), info: AppInfo{Name: "NDTOOL", Version: "1.0.0", Checking: true, Warnings: warnings}, ctx: ctx, cancel: cancel, scanDone: done, log: log, logCloser: closer}
	s.manager = task.New(&ncm.Engine{Tools: s.tools, Log: log}, s.emit, log)
	return s
}

//wails:ignore
func (s *AppService) Attach(a *application.App, w *application.WebviewWindow) {
	s.app = a
	s.window = w
}
func (s *AppService) emit(name string, data any) {
	if s.app != nil {
		s.app.Event.Emit(name, data)
	}
}
func (s *AppService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	go s.RetryTools()
	return nil
}
func (s *AppService) ServiceShutdown() error {
	s.cancel()
	s.CancelScan()
	s.manager.Cancel()
	_ = s.manager.Wait(context.Background())
	s.mu.Lock()
	done := s.scanDone
	s.mu.Unlock()
	<-done
	if s.logCloser != nil {
		return s.logCloser.Close()
	}
	return nil
}
func (s *AppService) GetAppInfo() AppInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.info
	r.Warnings = append([]string{}, r.Warnings...)
	return r
}
func (s *AppService) RetryTools() AppInfo {
	err := s.tools.Check(s.ctx)
	s.mu.Lock()
	s.info.Checking = false
	s.info.Ready = err == nil
	s.info.Error = ""
	if err != nil {
		s.info.Error = err.Error()
	}
	result := s.info
	s.mu.Unlock()
	s.emit("app:ready", result)
	return result
}
func (s *AppService) GetConfig() config.Config { s.mu.Lock(); defer s.mu.Unlock(); return s.config }
func (s *AppService) SaveConfig(c config.Config) (config.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manager.Running() || s.scan.Running {
		return s.config, fmt.Errorf("任务运行期间不能修改设置")
	}
	c = config.Normalise(c, s.store.Base)
	if err := files.CheckOutput(c.OutputDir); err != nil {
		return s.config, err
	}
	if err := s.store.Save(c); err != nil {
		return s.config, err
	}
	s.config = c
	return c, nil
}
func (s *AppService) SelectFiles() (model.TaskInfo, error) {
	paths, err := s.app.Dialog.OpenFile().SetTitle("选择 NCM 文件").SetButtonText("添加文件").AddFilter("网易云音乐文件 (*.ncm)", "*.ncm;*.NCM").AttachToWindow(s.window).PromptForMultipleSelection()
	if err != nil {
		return model.TaskInfo{}, fmt.Errorf("文件选择失败：%w", err)
	}
	return s.AddFiles(paths)
}
func (s *AppService) AddFiles(paths []string) (model.TaskInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running || s.manager.Running() {
		return model.TaskInfo{}, fmt.Errorf("请等待当前任务结束")
	}
	items := []model.FileItem{}
	for _, path := range paths {
		item, err := files.Inspect(path, "")
		if err != nil {
			return model.TaskInfo{}, err
		}
		items = append(items, item)
	}
	if _, err := s.manager.Add(items); err != nil {
		return model.TaskInfo{}, err
	}
	return s.manager.Status(), nil
}
func (s *AppService) SelectFolder() (model.ScanInfo, error) {
	path, err := s.app.Dialog.OpenFile().SetTitle("选择包含 NCM 文件的文件夹").SetButtonText("选择文件夹").CanChooseFiles(false).CanChooseDirectories(true).AttachToWindow(s.window).PromptForSingleSelection()
	if err != nil {
		return model.ScanInfo{}, fmt.Errorf("文件夹选择失败：%w", err)
	}
	if path == "" {
		return s.GetScanStatus(), nil
	}
	return s.ScanFolder(path)
}
func (s *AppService) SelectOutputDir() (config.Config, error) {
	c := s.GetConfig()
	path, err := s.app.Dialog.OpenFile().SetTitle("选择 MP3 导出目录").SetButtonText("设为导出目录").CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).SetDirectory(c.OutputDir).AttachToWindow(s.window).PromptForSingleSelection()
	if err != nil {
		return c, fmt.Errorf("导出目录选择失败：%w", err)
	}
	if path == "" {
		return c, nil
	}
	c.OutputDir = path
	return s.SaveConfig(c)
}
func (s *AppService) ScanFolder(root string) (model.ScanInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running || s.manager.Running() {
		return s.scan, fmt.Errorf("请等待当前任务结束")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return s.scan, err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.scanCancel = cancel
	s.scanDone = make(chan struct{})
	s.scan = model.ScanInfo{ID: files.ID(), Running: true}
	initial := s.scan
	go func() { defer cancel(); s.runScan(ctx, root, s.config.ScanSubdirectories, s.scanDone) }()
	return initial, nil
}
func (s *AppService) runScan(ctx context.Context, root string, recursive bool, done chan struct{}) {
	defer close(done)
	last := time.Time{}
	batch := make([]model.FileItem, 0, 128)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		n, err := s.manager.Add(batch)
		s.mu.Lock()
		s.scan.Added += n
		if err != nil {
			s.scan.Error = err.Error()
		}
		s.mu.Unlock()
		batch = batch[:0]
	}
	err := files.Scan(ctx, root, recursive, func(item model.FileItem) {
		batch = append(batch, item)
		s.mu.Lock()
		s.scan.Found++
		s.mu.Unlock()
		if len(batch) >= 128 {
			flush()
		}
		if time.Since(last) >= 100*time.Millisecond {
			flush()
			s.emit("scan:progress", s.GetScanStatus())
			last = time.Now()
		}
	}, func() { s.mu.Lock(); s.scan.Skipped++; s.mu.Unlock() })
	flush()
	s.mu.Lock()
	s.scan.Running = false
	s.scan.Cancelled = errors.Is(err, context.Canceled)
	if err != nil && !s.scan.Cancelled {
		s.scan.Error = err.Error()
	}
	result := s.scan
	s.mu.Unlock()
	name := "scan:completed"
	if result.Cancelled {
		name = "scan:cancelled"
	}
	s.emit(name, result)
}
func (s *AppService) GetScanStatus() model.ScanInfo { s.mu.Lock(); defer s.mu.Unlock(); return s.scan }
func (s *AppService) CancelScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running && s.scanCancel != nil {
		s.scanCancel()
	}
}
func (s *AppService) StartConversion() (model.TaskInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running {
		return model.TaskInfo{}, fmt.Errorf("请等待扫描完成")
	}
	if !s.info.Ready {
		if s.info.Error != "" {
			return model.TaskInfo{}, fmt.Errorf("%s", s.info.Error)
		}
		return model.TaskInfo{}, fmt.Errorf("正在检查音频工具，请稍候")
	}
	return s.manager.Start(s.ctx, s.config)
}
func (s *AppService) CancelConversion() { s.manager.Cancel() }
func (s *AppService) ClearTask() (model.TaskInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running {
		return model.TaskInfo{}, fmt.Errorf("请先取消扫描")
	}
	err := s.manager.Clear()
	return s.manager.Status(), err
}
func (s *AppService) RemoveFile(id string) (model.TaskInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.scan.Running {
		return model.TaskInfo{}, fmt.Errorf("扫描中不能移除文件")
	}
	err := s.manager.Remove(id)
	return s.manager.Status(), err
}
func (s *AppService) GetTaskStatus() model.TaskInfo { return s.manager.Status() }
func (s *AppService) OpenOutputDir() error {
	c := s.GetConfig()
	if err := files.CheckOutput(c.OutputDir); err != nil {
		return err
	}
	return platform.Open(c.OutputDir)
}
func (s *AppService) OpenFailureLog() error {
	path := s.manager.Status().LogPath
	if path == "" {
		return fmt.Errorf("本次任务没有需要查看的日志")
	}
	return platform.Open(path)
}
