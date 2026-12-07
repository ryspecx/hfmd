package downloader

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ryspecx/hfmd/internal/logger"
)

// slowReader 限制读取速度，便于测试暂停与取消。
type slowReader struct {
	r io.ReadSeeker
}

// Read 每次读取后短暂休眠以模拟慢速网络。
func (s *slowReader) Read(p []byte) (int, error) {
	if len(p) > 8*1024 {
		p = p[:8*1024]
	}
	n, err := s.r.Read(p)
	time.Sleep(time.Millisecond)
	return n, err
}

// Seek 透传到底层读取器。
func (s *slowReader) Seek(offset int64, whence int) (int64, error) {
	return s.r.Seek(offset, whence)
}

// newTestManager 创建使用临时目录的任务管理器。
func newTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	lg, err := logger.Init(filepath.Join(dir, "test.log"))
	if err != nil {
		t.Fatalf("初始化日志失败：%v", err)
	}
	t.Cleanup(lg.Close)
	m, err := New(filepath.Join(dir, "tasks.json"), lg)
	if err != nil {
		t.Fatalf("创建任务管理器失败：%v", err)
	}
	return m, dir
}

// waitStatus 等待任务进入指定状态。
func waitStatus(t *testing.T, m *Manager, id int, status Status) Task {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if task, ok := m.Get(id); ok && task.Status == status {
			return task
		}
		time.Sleep(20 * time.Millisecond)
	}
	task, _ := m.Get(id)
	t.Fatalf("等待状态 %s 超时，当前状态 %s", status, task.Status)
	return Task{}
}

// TestDownloadPauseResume 验证下载、暂停、续传与完成的完整流程。
func TestDownloadPauseResume(t *testing.T) {
	data := make([]byte, 1<<20)
	for i := range data {
		data[i] = byte(i % 251)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "model.bin", time.Time{}, &slowReader{r: bytes.NewReader(data)})
	}))
	defer srv.Close()

	m, dir := newTestManager(t)
	path := filepath.Join(dir, "models", "model.bin")
	task, err := m.Add(Task{
		Name:        "model.bin",
		SourceURL:   srv.URL + "/model.bin",
		DownloadURL: srv.URL + "/model.bin",
		StoreDir:    filepath.Join(dir, "models"),
		FilePath:    path,
		FileName:    "model.bin",
		Size:        int64(len(data)),
	})
	if err != nil {
		t.Fatalf("创建任务失败：%v", err)
	}

	if _, err := m.Start(task.ID); err != nil {
		t.Fatalf("启动任务失败：%v", err)
	}

	// 等待下载一定进度后暂停。
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := m.Get(task.ID); ok && cur.Downloaded > 96*1024 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := m.Pause(task.ID); err != nil {
		t.Fatalf("暂停任务失败：%v", err)
	}
	paused := waitStatus(t, m, task.ID, StatusPaused)
	if paused.Downloaded <= 0 || paused.Downloaded >= int64(len(data)) {
		t.Fatalf("暂停时的进度不合理：%d", paused.Downloaded)
	}
	if _, err := os.Stat(path + ".part"); err != nil {
		t.Fatalf("暂停后临时文件应存在：%v", err)
	}

	// 续传直至完成。
	if _, err := m.Start(task.ID); err != nil {
		t.Fatalf("续传任务失败：%v", err)
	}
	done := waitStatus(t, m, task.ID, StatusCompleted)
	if done.Size != int64(len(data)) {
		t.Fatalf("任务大小错误：%d", done.Size)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取模型文件失败：%v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("续传后的文件内容不一致，长度 %d/%d", len(got), len(data))
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("完成后临时文件应被清理")
	}
}

// TestCancelRemovesPartial 验证取消任务会删除临时文件。
func TestCancelRemovesPartial(t *testing.T) {
	data := make([]byte, 2<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "model.bin", time.Time{}, &slowReader{r: bytes.NewReader(data)})
	}))
	defer srv.Close()

	m, dir := newTestManager(t)
	path := filepath.Join(dir, "cancel", "model.bin")
	task, err := m.Add(Task{
		Name:        "cancel.bin",
		SourceURL:   srv.URL + "/model.bin",
		DownloadURL: srv.URL + "/model.bin",
		StoreDir:    filepath.Join(dir, "cancel"),
		FilePath:    path,
		FileName:    "model.bin",
		Size:        int64(len(data)),
	})
	if err != nil {
		t.Fatalf("创建任务失败：%v", err)
	}
	if _, err := m.Start(task.ID); err != nil {
		t.Fatalf("启动任务失败：%v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cur, ok := m.Get(task.ID); ok && cur.Downloaded > 32*1024 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := m.Cancel(task.ID); err != nil {
		t.Fatalf("取消任务失败：%v", err)
	}
	waitStatus(t, m, task.ID, StatusCanceled)
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("取消后临时文件应被删除")
	}
}
