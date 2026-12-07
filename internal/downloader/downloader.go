// Package downloader 实现模型文件下载任务的管理、断点续传与进度统计。
package downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ryspecx/hfmd/internal/aria2"
	"github.com/ryspecx/hfmd/internal/logger"
	"github.com/ryspecx/hfmd/internal/meta"
	"github.com/ryspecx/hfmd/internal/urlx"
)

// Status 任务状态。
type Status string

// 任务状态枚举。
const (
	StatusPending     Status = "pending"
	StatusDownloading Status = "downloading"
	StatusPaused      Status = "paused"
	StatusCompleted   Status = "completed"
	StatusCanceled    Status = "canceled"
	StatusError       Status = "error"
)

// 内部操作类型。
const (
	actionPause  = "pause"
	actionCancel = "cancel"
)

// ErrNotFound 任务不存在。
var ErrNotFound = errors.New("任务不存在")

// Task 模型下载任务。
type Task struct {
	ID          int        `json:"id"`
	Name        string     `json:"name"`
	SourceURL   string     `json:"sourceUrl"`
	DownloadURL string     `json:"downloadUrl"`
	StoreDir    string     `json:"storeDir"`
	FilePath    string     `json:"filePath"`
	FileName    string     `json:"fileName"`
	Size        int64      `json:"size"`
	Downloaded  int64      `json:"downloaded"`
	Progress    float64    `json:"progress"`
	Speed       int64      `json:"speed"`
	Status      Status     `json:"status"`
	Error       string     `json:"error"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt"`
}

// storeFile 任务持久化结构。
type storeFile struct {
	NextID int     `json:"nextId"`
	Tasks  []*Task `json:"tasks"`
}

// Manager 管理所有下载任务。
type Manager struct {
	mu        sync.RWMutex
	tasks     map[int]*Task
	nextID    int
	actions   map[int]string
	cancels   map[int]context.CancelFunc
	gids      map[int]string
	storePath string
	log       *logger.Logger
	client    *http.Client
	aria      *aria2.Client
	wg        sync.WaitGroup
	shutdown  bool
}

// New 创建任务管理器并加载历史任务。
func New(storePath string, lg *logger.Logger) (*Manager, error) {
	m := &Manager{
		tasks:     make(map[int]*Task),
		nextID:    1,
		actions:   make(map[int]string),
		cancels:   make(map[int]context.CancelFunc),
		gids:      make(map[int]string),
		storePath: storePath,
		log:       lg,
		client:    newHTTPClient(),
	}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

// EnableAria2 检测并启用 aria2c 下载引擎，不可用时继续使用内置下载器。
func (m *Manager) EnableAria2() {
	if !aria2.Available() {
		m.log.Info("未检测到 aria2c，使用内置下载器")
		return
	}
	client, err := aria2.Start()
	if err != nil {
		m.log.Warn("aria2c 启动失败，回退内置下载器：%v", err)
		return
	}
	m.mu.Lock()
	m.aria = client
	m.mu.Unlock()
	m.log.Info("已启用 aria2c 下载引擎（RPC 端口 %d）", client.Port())
}

// Engine 返回当前使用的下载引擎名称。
func (m *Manager) Engine() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.aria != nil {
		return "aria2c"
	}
	return "native"
}

// newHTTPClient 创建下载专用的 HTTP 客户端。
func newHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   15 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          20,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
}

// load 读取磁盘上的任务记录，并把中断的下载标记为已暂停。
func (m *Manager) load() error {
	data, err := os.ReadFile(m.storePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取任务记录失败：%w", err)
	}
	var sf storeFile
	if err := json.Unmarshal(data, &sf); err != nil {
		m.log.Warn("任务记录解析失败，将忽略历史任务：%v", err)
		return nil
	}
	maxID := 0
	for _, t := range sf.Tasks {
		if t == nil {
			continue
		}
		t.Speed = 0
		if t.Status == StatusDownloading {
			t.Status = StatusPaused
		}
		if t.Progress > 0 && t.Progress < 1 && t.Status == StatusCompleted {
			t.Status = StatusPaused
		}
		m.tasks[t.ID] = t
		if t.ID > maxID {
			maxID = t.ID
		}
	}
	m.nextID = sf.NextID
	if m.nextID <= maxID {
		m.nextID = maxID + 1
	}
	return nil
}

// save 以原子方式持久化任务记录。
func (m *Manager) save() {
	m.mu.RLock()
	ids := make([]int, 0, len(m.tasks))
	for id := range m.tasks {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	sf := storeFile{NextID: m.nextID, Tasks: make([]*Task, 0, len(ids))}
	for _, id := range ids {
		copied := *m.tasks[id]
		sf.Tasks = append(sf.Tasks, &copied)
	}
	m.mu.RUnlock()

	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		m.log.Error("序列化任务记录失败：%v", err)
		return
	}
	tmp := m.storePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		m.log.Error("写入任务记录失败：%v", err)
		return
	}
	if err := os.Rename(tmp, m.storePath); err != nil {
		m.log.Error("保存任务记录失败：%v", err)
	}
}

// List 返回按 ID 升序排列的任务快照。
func (m *Manager) List() []Task {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]int, 0, len(m.tasks))
	for id := range m.tasks {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]Task, 0, len(ids))
	for _, id := range ids {
		out = append(out, *m.tasks[id])
	}
	return out
}

// Get 返回指定任务的快照。
func (m *Manager) Get(id int) (Task, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.tasks[id]
	if !ok {
		return Task{}, false
	}
	return *t, true
}

// Add 创建一个待下载任务。
func (m *Manager) Add(t Task) (Task, error) {
	m.mu.Lock()
	if m.shutdown {
		m.mu.Unlock()
		return Task{}, errors.New("服务正在关闭，请稍后重试")
	}
	t.ID = m.nextID
	m.nextID++
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	t.Status = StatusPending
	t.Downloaded = 0
	t.Progress = 0
	t.Speed = 0
	t.Error = ""
	t.CompletedAt = nil
	m.tasks[t.ID] = &t
	m.mu.Unlock()

	m.save()
	m.log.Info("创建下载任务 #%d %s -> %s", t.ID, t.Name, t.FilePath)
	return t, nil
}

// Start 开始或继续下载任务。
func (m *Manager) Start(id int) (Task, error) {
	m.mu.Lock()
	t, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return Task{}, ErrNotFound
	}
	switch t.Status {
	case StatusDownloading:
		m.mu.Unlock()
		return Task{}, errors.New("任务正在下载中")
	case StatusCompleted:
		m.mu.Unlock()
		return Task{}, errors.New("任务已完成")
	}
	if m.shutdown {
		m.mu.Unlock()
		return Task{}, errors.New("服务正在关闭，请稍后重试")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancels[id] = cancel
	delete(m.actions, id)
	t.Status = StatusDownloading
	t.Error = ""
	t.Speed = 0
	t.CompletedAt = nil
	useAria := m.aria != nil
	snapshot := *t
	m.wg.Add(1)
	m.mu.Unlock()

	m.save()
	go m.run(ctx, id, useAria)
	return snapshot, nil
}

// Pause 暂停下载中任务。
func (m *Manager) Pause(id int) (Task, error) {
	m.mu.Lock()
	t, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return Task{}, ErrNotFound
	}
	if t.Status != StatusDownloading {
		m.mu.Unlock()
		return Task{}, errors.New("任务当前不可暂停")
	}
	m.actions[id] = actionPause
	cancel := m.cancels[id]
	snapshot := *t
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	return snapshot, nil
}

// Cancel 取消下载中任务并删除临时文件。
func (m *Manager) Cancel(id int) (Task, error) {
	m.mu.Lock()
	t, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return Task{}, ErrNotFound
	}
	if t.Status != StatusDownloading {
		m.mu.Unlock()
		return Task{}, errors.New("任务当前不可取消")
	}
	m.actions[id] = actionCancel
	cancel := m.cancels[id]
	snapshot := *t
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	return snapshot, nil
}

// Delete 删除任务记录，下载中的任务会先被取消。
func (m *Manager) Delete(id int) error {
	m.mu.Lock()
	t, ok := m.tasks[id]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	useAria := m.aria != nil
	gid := m.gids[id]
	if t.Status == StatusDownloading {
		m.actions[id] = actionCancel
		if cancel := m.cancels[id]; cancel != nil {
			cancel()
		}
	}
	delete(m.tasks, id)
	delete(m.actions, id)
	delete(m.gids, id)
	snapshot := *t
	delete(m.cancels, id)
	m.mu.Unlock()

	if gid != "" && useAria {
		go m.removeAriaDownload(gid)
	}
	m.cleanupPartial(snapshot.FilePath, snapshot.Size, snapshot.Status, useAria)
	m.save()
	m.log.Info("删除下载任务 #%d", id)
	return nil
}

// Shutdown 暂停所有下载并持久化状态。
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.shutdown = true
	for id, cancel := range m.cancels {
		m.actions[id] = actionPause
		cancel()
	}
	m.mu.Unlock()

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		m.log.Warn("等待下载任务退出超时")
	}
	m.mu.RLock()
	aria := m.aria
	m.mu.RUnlock()
	if aria != nil {
		aria.Close()
	}
	m.save()
}

// run 执行一次下载并回写最终状态。
func (m *Manager) run(ctx context.Context, id int, useAria bool) {
	defer m.wg.Done()
	var err error
	if useAria {
		err = m.downloadAria2(ctx, id)
	} else {
		err = m.download(ctx, id)
	}

	m.mu.Lock()
	t := m.tasks[id]
	if t == nil {
		m.mu.Unlock()
		return
	}
	action := m.actions[id]
	delete(m.actions, id)
	delete(m.cancels, id)
	t.Speed = 0
	switch {
	case err == nil:
		if t.Size > 0 {
			t.Downloaded = t.Size
		}
		t.Progress = 1
		t.Status = StatusCompleted
		now := time.Now()
		t.CompletedAt = &now
		t.Error = ""
		delete(m.gids, id)
	case errors.Is(err, context.Canceled):
		if action == actionCancel {
			t.Status = StatusCanceled
			t.Downloaded = 0
			t.Progress = 0
			t.Error = ""
			delete(m.gids, id)
		} else {
			// 暂停保留 aria2 GID，继续下载时可直接 unpause
			t.Status = StatusPaused
		}
	default:
		t.Status = StatusError
		t.Error = err.Error()
		delete(m.gids, id)
	}
	status := t.Status
	filePath := t.FilePath
	name := t.Name
	total := t.Size
	m.mu.Unlock()

	if action == actionCancel {
		m.cleanupPartial(filePath, total, StatusCanceled, useAria)
	}
	if status == StatusCompleted {
		m.log.Info("任务 #%d %s 下载完成：%s", id, name, filePath)
	} else if status == StatusError {
		m.log.Error("任务 #%d %s 下载失败：%v", id, name, err)
	} else {
		m.log.Info("任务 #%d %s 已%s", id, name, map[Status]string{StatusPaused: "暂停", StatusCanceled: "取消"}[status])
	}
	m.save()
}

// errAria2Unavailable 表示 aria2 引擎不可用。
var errAria2Unavailable = errors.New("aria2c 不可用")

// downloadAria2 使用 aria2c 下载文件，并通过 RPC 同步进度与速度。
func (m *Manager) downloadAria2(ctx context.Context, id int) error {
	m.mu.RLock()
	t, ok := m.tasks[id]
	aria := m.aria
	gid := m.gids[id]
	var snapshot Task
	if ok {
		snapshot = *t
	}
	m.mu.RUnlock()
	if !ok {
		return ErrNotFound
	}
	if aria == nil {
		return errAria2Unavailable
	}

	if err := os.MkdirAll(snapshot.StoreDir, 0o755); err != nil {
		return fmt.Errorf("创建模型目录失败：%w", err)
	}
	// 目标文件已完整存在时直接视为完成
	if info, err := os.Stat(snapshot.FilePath); err == nil && snapshot.Size > 0 && info.Size() == snapshot.Size {
		m.updateAriaProgress(id, info.Size(), snapshot.Size, 0)
		return nil
	}

	// 暂停后继续下载时优先复用 GID，否则新建下载
	reused := false
	if gid != "" {
		ctxUnpause, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := aria.Unpause(ctxUnpause, gid); err == nil {
			reused = true
		}
		cancel()
	}
	if !reused {
		newGID, err := aria.AddURI(ctx, snapshot.DownloadURL, snapshot.StoreDir, snapshot.FileName)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("aria2 添加下载失败：%w", err)
		}
		gid = newGID
		m.setGID(id, gid)
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	lastSave := time.Now()
	for {
		select {
		case <-ctx.Done():
			m.stopAriaDownload(id, gid)
			return ctx.Err()
		case <-ticker.C:
			reqCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			st, err := aria.TellStatus(reqCtx, gid)
			cancel()
			if err != nil {
				if ctx.Err() != nil {
					m.stopAriaDownload(id, gid)
					return ctx.Err()
				}
				return fmt.Errorf("获取 aria2 下载状态失败：%w", err)
			}
			total := parseAriaInt(st.TotalLength)
			m.updateAriaProgress(id, parseAriaInt(st.CompletedLength), total, parseAriaInt(st.DownloadSpeed))
			if time.Since(lastSave) >= time.Second {
				m.save()
				lastSave = time.Now()
			}
			switch st.State {
			case "complete":
				if total > 0 {
					m.updateAriaProgress(id, total, total, 0)
				}
				return nil
			case "error":
				msg := st.ErrorMessage
				if msg == "" {
					msg = "aria2 下载失败"
				}
				return errors.New(msg)
			case "removed":
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return errors.New("aria2 下载已被移除")
			}
		}
	}
}

// stopAriaDownload 按用户操作暂停或取消 aria2 中的下载。
func (m *Manager) stopAriaDownload(id int, gid string) {
	m.mu.RLock()
	aria := m.aria
	action := m.actions[id]
	m.mu.RUnlock()
	if aria == nil || gid == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if action == actionCancel {
		if err := aria.Remove(ctx, gid); err != nil && !errors.Is(err, aria2.ErrDownloadNotFound) {
			m.log.Warn("取消 aria2 下载失败：%v", err)
		}
		m.clearGID(id)
		return
	}
	if err := aria.Pause(ctx, gid); err != nil && !errors.Is(err, aria2.ErrDownloadNotFound) {
		m.log.Warn("暂停 aria2 下载失败：%v", err)
	}
}

// removeAriaDownload 移除 aria2 中的下载及结果记录。
func (m *Manager) removeAriaDownload(gid string) {
	m.mu.RLock()
	aria := m.aria
	m.mu.RUnlock()
	if aria == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := aria.Remove(ctx, gid); err != nil && !errors.Is(err, aria2.ErrDownloadNotFound) {
		m.log.Warn("移除 aria2 下载失败：%v", err)
	}
}

// setGID 记录任务对应的 aria2 GID。
func (m *Manager) setGID(id int, gid string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gids == nil {
		m.gids = make(map[int]string)
	}
	m.gids[id] = gid
}

// clearGID 清除任务对应的 aria2 GID。
func (m *Manager) clearGID(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.gids, id)
}

// updateAriaProgress 写入来自 aria2 的进度与速度。
func (m *Manager) updateAriaProgress(id int, done, total, speed int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.tasks[id]
	if t == nil {
		return
	}
	if total > 0 {
		t.Size = total
	}
	t.Downloaded = done
	t.Speed = speed
	if t.Size > 0 {
		t.Progress = math.Min(1, float64(done)/float64(t.Size))
	}
}

// cleanupPartial 删除未完成的临时文件（含 aria2 控制文件）。
func (m *Manager) cleanupPartial(filePath string, size int64, status Status, useAria bool) {
	targets := []string{filePath + ".part"}
	if useAria {
		targets = append(targets, filePath+".aria2")
		if status != StatusCompleted {
			if info, err := os.Stat(filePath); err == nil && (size <= 0 || info.Size() < size) {
				targets = append(targets, filePath)
			}
		}
	}
	for _, p := range targets {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			m.log.Warn("删除临时文件失败 %s：%v", p, err)
		}
	}
}

// parseAriaInt 解析 aria2 返回的字符串数值。
func parseAriaInt(v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// download 执行实际的文件下载，支持 Range 断点续传。
func (m *Manager) download(ctx context.Context, id int) error {
	m.mu.RLock()
	t, ok := m.tasks[id]
	var snapshot Task
	if ok {
		snapshot = *t
	}
	m.mu.RUnlock()
	if !ok {
		return ErrNotFound
	}

	if err := os.MkdirAll(snapshot.StoreDir, 0o755); err != nil {
		return fmt.Errorf("创建模型目录失败：%w", err)
	}
	part := snapshot.FilePath + ".part"

	offset := int64(0)
	if info, err := os.Stat(part); err == nil {
		offset = info.Size()
	}
	if snapshot.Size > 0 && offset > snapshot.Size {
		offset = 0
	}
	if snapshot.Size > 0 && offset == snapshot.Size {
		if err := os.Rename(part, snapshot.FilePath); err == nil {
			return nil
		}
		offset = 0
	}

	flags := os.O_CREATE | os.O_WRONLY
	if offset == 0 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(part, flags, 0o644)
	if err != nil {
		return fmt.Errorf("创建模型文件失败：%w", err)
	}
	defer func() { _ = f.Close() }()
	if offset > 0 {
		if _, err := f.Seek(offset, 0); err != nil {
			return fmt.Errorf("定位模型文件失败：%w", err)
		}
	}
	m.setDownloaded(id, offset)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, snapshot.DownloadURL, nil)
	if err != nil {
		return fmt.Errorf("模型下载地址无效：%w", err)
	}
	req.Header.Set("User-Agent", meta.UserAgent)
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	resp, err := m.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("请求模型下载地址失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		if offset > 0 {
			m.log.Warn("任务 #%d 服务端不支持断点续传，将重新下载", id)
			offset = 0
			if err := f.Truncate(0); err != nil {
				return fmt.Errorf("重置模型文件失败：%w", err)
			}
			if _, err := f.Seek(0, 0); err != nil {
				return fmt.Errorf("重置模型文件失败：%w", err)
			}
			m.setDownloaded(id, 0)
		}
		if resp.ContentLength > 0 {
			m.setSize(id, resp.ContentLength)
		}
	case http.StatusPartialContent:
		total := parseContentRangeTotal(resp.Header.Get("Content-Range"))
		if total > 0 {
			m.setSize(id, total)
		} else if resp.ContentLength > 0 {
			m.setSize(id, offset+resp.ContentLength)
		}
	case http.StatusRequestedRangeNotSatisfiable:
		_ = f.Truncate(0)
		return errors.New("本地临时文件与远端文件不一致，已重置，请重新下载")
	default:
		return fmt.Errorf("模型下载失败，服务返回状态码 %d", resp.StatusCode)
	}

	buf := make([]byte, 256*1024)
	lastSample := time.Now()
	lastBytes := offset
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("写入模型文件失败：%w", err)
			}
			m.addDownloaded(id, int64(n))
		}
		now := time.Now()
		if now.Sub(lastSample) >= 500*time.Millisecond {
			m.mu.Lock()
			if cur := m.tasks[id]; cur != nil {
				delta := cur.Downloaded - lastBytes
				if elapsed := now.Sub(lastSample).Seconds(); elapsed > 0 {
					cur.Speed = int64(float64(delta) / elapsed)
				}
				if cur.Size > 0 {
					cur.Progress = math.Min(1, float64(cur.Downloaded)/float64(cur.Size))
				}
				lastBytes = cur.Downloaded
			}
			m.mu.Unlock()
			lastSample = now
			m.save()
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("下载中断：%w", readErr)
		}
	}

	m.mu.RLock()
	downloaded := int64(0)
	total := int64(0)
	if cur := m.tasks[id]; cur != nil {
		downloaded = cur.Downloaded
		total = cur.Size
	}
	m.mu.RUnlock()

	if total > 0 && downloaded < total {
		return fmt.Errorf("下载不完整（%d/%d 字节），请重新下载", downloaded, total)
	}
	if total > 0 && downloaded > total {
		if err := f.Truncate(total); err != nil {
			return fmt.Errorf("修正模型文件大小失败：%w", err)
		}
		m.setDownloaded(id, total)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("刷新模型文件失败：%w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("关闭模型文件失败：%w", err)
	}

	m.mu.RLock()
	_, alive := m.tasks[id]
	m.mu.RUnlock()
	if !alive {
		_ = os.Remove(part)
		return ErrNotFound
	}

	if err := os.Rename(part, snapshot.FilePath); err != nil {
		return fmt.Errorf("保存模型文件失败：%w", err)
	}
	return nil
}

// setDownloaded 更新已下载字节数。
func (m *Manager) setDownloaded(id int, v int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := m.tasks[id]; t != nil {
		t.Downloaded = v
		if t.Size > 0 {
			t.Progress = math.Min(1, float64(v)/float64(t.Size))
		}
	}
}

// addDownloaded 累加已下载字节数。
func (m *Manager) addDownloaded(id int, delta int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := m.tasks[id]; t != nil {
		t.Downloaded += delta
		if t.Size > 0 {
			t.Progress = math.Min(1, float64(t.Downloaded)/float64(t.Size))
		}
	}
}

// setSize 更新任务总大小。
func (m *Manager) setSize(id int, size int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := m.tasks[id]; t != nil && size > 0 {
		t.Size = size
		t.Progress = math.Min(1, float64(t.Downloaded)/float64(size))
	}
}

// contentRangeRe 匹配 Content-Range 响应头。
var contentRangeRe = regexp.MustCompile(`(?i)bytes\s+\d+-\d+/(\d+|\*)`)

// parseContentRangeTotal 从 Content-Range 中解析文件总大小。
func parseContentRangeTotal(v string) int64 {
	matches := contentRangeRe.FindStringSubmatch(strings.TrimSpace(v))
	if len(matches) != 2 || matches[1] == "*" {
		return 0
	}
	total, err := strconv.ParseInt(matches[1], 10, 64)
	if err != nil {
		return 0
	}
	return total
}

// FileInfo 远端模型文件的基本信息。
type FileInfo struct {
	// FileName 文件名。
	FileName string
	// Size 文件大小，未知时为 0。
	Size int64
	// ContentType 文件类型。
	ContentType string
}

// Probe 预先获取模型文件的基本信息。
func Probe(ctx context.Context, rawURL string) (FileInfo, error) {
	info := FileInfo{FileName: urlx.FileName(rawURL)}
	client := newHTTPClient()
	client.Timeout = 20 * time.Second

	head, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err == nil {
		head.Header.Set("User-Agent", meta.UserAgent)
		head.Header.Set("Accept-Encoding", "identity")
		if resp, err := client.Do(head); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if resp.ContentLength > 0 {
					info.Size = resp.ContentLength
				}
				if ct := resp.Header.Get("Content-Type"); ct != "" {
					info.ContentType = ct
				}
			}
		}
	}

	if info.Size <= 0 {
		get, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return info, errors.New("请输入正确的模型下载地址")
		}
		get.Header.Set("User-Agent", meta.UserAgent)
		get.Header.Set("Accept-Encoding", "identity")
		get.Header.Set("Range", "bytes=0-0")
		resp, err := client.Do(get)
		if err != nil {
			if ctx.Err() != nil {
				return info, errors.New("获取模型信息超时，请稍后重试")
			}
			return info, fmt.Errorf("无法访问模型下载地址：%v", err)
		}
		defer func() { _ = resp.Body.Close() }()

		switch {
		case resp.StatusCode == http.StatusPartialContent:
			if total := parseContentRangeTotal(resp.Header.Get("Content-Range")); total > 0 {
				info.Size = total
			}
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if resp.ContentLength > 0 {
				info.Size = resp.ContentLength
			}
		case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable:
			if total := parseContentRangeTotal(resp.Header.Get("Content-Range")); total > 0 {
				info.Size = total
			}
		case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden:
			return info, errors.New("模型下载地址不可用，请检查地址是否正确")
		default:
			return info, fmt.Errorf("模型下载地址不可用，服务返回状态码 %d", resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "" && info.ContentType == "" {
			info.ContentType = ct
		}
	}

	if info.ContentType == "" {
		info.ContentType = mime.TypeByExtension(filepath.Ext(info.FileName))
	}
	if info.ContentType == "" {
		info.ContentType = "application/octet-stream"
	}
	return info, nil
}
