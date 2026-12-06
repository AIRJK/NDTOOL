package task

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"ndtool/backend/config"
	files "ndtool/backend/file"
	"ndtool/backend/logger"
	"ndtool/backend/model"
	"runtime/debug"
	"sync"
	"time"
)

type Converter interface {
	Convert(context.Context, model.FileItem, config.Config, string, func(string, float64)) (string, string, error)
}
type Manager struct {
	mu      sync.Mutex
	state   model.TaskInfo
	keys    map[string]bool
	engine  Converter
	emit    model.Emit
	log     *slog.Logger
	cancel  context.CancelFunc
	done    chan struct{}
	started time.Time
	sum     float64
	last    map[string]time.Time
}

func New(engine Converter, emit model.Emit, log *slog.Logger) *Manager {
	if emit == nil {
		emit = func(string, any) {}
	}
	done := make(chan struct{})
	close(done)
	return &Manager{engine: engine, emit: emit, log: log, keys: map[string]bool{}, last: map[string]time.Time{}, done: done, state: model.TaskInfo{Files: []model.FileItem{}}}
}
func (m *Manager) snapshotLocked() model.TaskInfo {
	s := m.state
	s.Files = append([]model.FileItem{}, m.state.Files...)
	if s.Running {
		s.Elapsed = time.Since(m.started).Seconds()
	}
	return s
}
func (m *Manager) Status() model.TaskInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}
func (m *Manager) Running() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.state.Running }
func (m *Manager) Add(items []model.FileItem) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Running {
		return 0, fmt.Errorf("转换中不能修改文件列表")
	}
	count := 0
	for _, f := range items {
		key := files.Key(f.Path)
		if !m.keys[key] {
			m.keys[key] = true
			m.state.Files = append(m.state.Files, f)
			count++
		}
	}
	m.state.Total = len(m.state.Files)
	m.state.Revision++
	if count > 0 && m.state.TaskID != "" {
		m.resetQueueLocked()
	}
	return count, nil
}
func (m *Manager) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Running {
		return fmt.Errorf("请等待转换结束再清空列表")
	}
	rev := m.state.Revision + 1
	m.state = model.TaskInfo{Summary: model.Summary{Revision: rev}, Files: []model.FileItem{}}
	m.keys = map[string]bool{}
	return nil
}
func (m *Manager) Remove(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Running {
		return fmt.Errorf("转换中不能移除文件")
	}
	for i, f := range m.state.Files {
		if f.ID == id {
			delete(m.keys, files.Key(f.Path))
			m.state.Files = append(m.state.Files[:i], m.state.Files[i+1:]...)
			m.state.Total = len(m.state.Files)
			m.state.Revision++
			if m.state.TaskID != "" {
				m.resetQueueLocked()
			}
			return nil
		}
	}
	return fmt.Errorf("文件已不在任务列表中")
}

// Editing a finished batch creates a new pending queue. Counts from the prior
// batch must never be shown against a different number of files.
func (m *Manager) resetQueueLocked() {
	m.state.Summary = model.Summary{Revision: m.state.Revision, Total: len(m.state.Files)}
	for i := range m.state.Files {
		f := &m.state.Files[i]
		f.Status = "pending"
		f.Stage = "pending"
		f.Progress = 0
		f.Error = ""
		f.Warning = ""
		f.OutputPath = ""
		f.Revision = m.state.Revision
	}
}
func (m *Manager) Start(parent context.Context, c config.Config) (model.TaskInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Running {
		return model.TaskInfo{}, fmt.Errorf("已有转换任务正在运行")
	}
	if len(m.state.Files) == 0 {
		return model.TaskInfo{}, fmt.Errorf("请先添加 NCM 文件")
	}
	c = config.Normalise(c, "")
	if err := files.CheckOutput(c.OutputDir); err != nil {
		return model.TaskInfo{}, err
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.done = make(chan struct{})
	m.started = time.Now()
	m.sum = 0
	m.last = map[string]time.Time{}
	m.state.Summary = model.Summary{TaskID: files.ID(), Revision: m.state.Revision + 1, Total: len(m.state.Files), Running: true}
	for i := range m.state.Files {
		f := &m.state.Files[i]
		f.Status = "pending"
		f.Stage = "pending"
		f.Progress = 0
		f.Error = ""
		f.Warning = ""
		f.OutputPath = ""
		f.Revision = m.state.Revision
	}
	initial := m.snapshotLocked()
	go m.run(ctx, c, m.state.TaskID, m.done)
	return initial, nil
}
func (m *Manager) Cancel() {
	m.mu.Lock()
	if !m.state.Running || m.state.Cancelling {
		m.mu.Unlock()
		return
	}
	m.state.Cancelling = true
	m.state.Revision++
	cancel := m.cancel
	s := m.state.Summary
	m.mu.Unlock()
	cancel()
	m.emit("conversion:cancelling", s)
}
func (m *Manager) Wait(ctx context.Context) error {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (m *Manager) run(ctx context.Context, c config.Config, id string, done chan struct{}) {
	defer close(done)
	defer m.cancel()
	jobs := make(chan int)
	var workers sync.WaitGroup
	for w := 0; w < c.WorkerCount; w++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				if ctx.Err() != nil {
					return
				}
				m.execute(ctx, c, id, index)
			}
		}()
	}
	m.mu.Lock()
	total := len(m.state.Files)
	m.mu.Unlock()
dispatch:
	for i := 0; i < total; i++ {
		if ctx.Err() != nil {
			break
		}
		select {
		case jobs <- i:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	workers.Wait()
	m.mu.Lock()
	for i := range m.state.Files {
		f := &m.state.Files[i]
		if f.Status == "pending" {
			f.Status = "cancelled"
			f.Stage = "cancelled"
			m.state.Cancelled++
			m.state.Completed++
			m.state.Revision++
			f.Revision = m.state.Revision
		}
	}
	m.state.Elapsed = time.Since(m.started).Seconds()
	report := m.snapshotLocked()
	m.mu.Unlock()
	logPath, logErr := logger.Report(c.OutputDir, report, m.started)
	m.mu.Lock()
	m.state.Running = false
	m.state.Cancelling = false
	m.state.LogPath = logPath
	m.state.Revision++
	if logErr != nil {
		m.state.LogError = "无法写入任务日志：" + logErr.Error()
		if m.log != nil {
			m.log.Error("任务日志写入失败", "error", logErr)
		}
	}
	if m.state.Cancelled == 0 {
		m.state.Overall = 100
	}
	result := m.snapshotLocked()
	m.mu.Unlock()
	name := "conversion:completed"
	if ctx.Err() != nil {
		name = "conversion:cancelled"
	}
	m.emit(name, result)
}
func (m *Manager) execute(ctx context.Context, c config.Config, id string, index int) {
	m.mu.Lock()
	item := m.state.Files[index]
	m.mu.Unlock()
	m.update(index, "checking", 0, "running", "", "", "")
	output, warning, err := m.safeConvert(ctx, item, c, id, func(stage string, progress float64) { m.update(index, stage, progress, "running", "", "", "") })
	status := "success"
	stage := "completed"
	message := ""
	progress := 100.0
	if err != nil {
		m.mu.Lock()
		stage = m.state.Files[index].Stage
		progress = m.state.Files[index].Progress
		m.mu.Unlock()
		message = err.Error()
		status = "failed"
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			status = "cancelled"
			message = "用户已取消转换"
		} else if m.log != nil {
			m.log.Error("文件转换失败", "source", item.Path, "stage", stage, "error", err)
		}
	}
	m.update(index, stage, progress, status, output, message, warning)
}
func (m *Manager) safeConvert(ctx context.Context, item model.FileItem, c config.Config, id string, p func(string, float64)) (output, warning string, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("处理文件时发生异常，已隔离该文件：%v", v)
			if m.log != nil {
				m.log.Error("单文件异常", "source", item.Path, "stack", string(debug.Stack()))
			}
		}
	}()
	return m.engine.Convert(ctx, item, c, id, p)
}
func (m *Manager) update(index int, stage string, progress float64, status, output, message, warning string) {
	m.mu.Lock()
	f := &m.state.Files[index]
	old := f.Status
	changed := f.Stage != stage || old != status
	if !changed && time.Since(m.last[f.ID]) < 100*time.Millisecond {
		m.mu.Unlock()
		return
	}
	m.last[f.ID] = time.Now()
	contribution := func(s string, p float64) float64 {
		if s == "success" || s == "failed" {
			return 100
		}
		return p
	}
	m.sum -= contribution(f.Status, f.Progress)
	f.Progress = max(f.Progress, min(100, progress))
	f.Status = status
	f.Stage = stage
	f.OutputPath = output
	f.Error = message
	f.Warning = warning
	m.sum += contribution(f.Status, f.Progress)
	if status != "running" && status != old {
		m.state.Completed++
		switch status {
		case "success":
			m.state.Success++
		case "failed":
			m.state.Failed++
		case "cancelled":
			m.state.Cancelled++
		}
	}
	m.state.Overall = m.sum / float64(m.state.Total)
	m.state.Elapsed = time.Since(m.started).Seconds()
	m.state.Revision++
	f.Revision = m.state.Revision
	event := model.ProgressEvent{Summary: m.state.Summary, File: *f}
	m.mu.Unlock()
	name := "conversion:progress"
	if old == "pending" {
		name = "conversion:file-started"
	} else if status != "running" {
		name = "conversion:file-completed"
	}
	m.emit(name, event)
}
