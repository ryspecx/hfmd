// Package api 提供 hfmd 的 HTTP 接口与静态资源服务。
package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/ryspecx/hfmd/internal/config"
	"github.com/ryspecx/hfmd/internal/downloader"
	"github.com/ryspecx/hfmd/internal/logger"
	"github.com/ryspecx/hfmd/internal/meta"
)

// Server 聚合 HTTP 依赖。
type Server struct {
	cfg    *config.Store
	tasks  *downloader.Manager
	log    *logger.Logger
	static http.Handler
}

// New 创建 API 服务。
func New(cfg *config.Store, tasks *downloader.Manager, lg *logger.Logger, static http.Handler) *Server {
	return &Server{cfg: cfg, tasks: tasks, log: lg, static: static}
}

// Handler 返回注册好全部路由的处理器。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/info", s.handleInfo)
	mux.HandleFunc("GET /api/config", s.handleGetConfig)
	mux.HandleFunc("PUT /api/config", s.handleUpdateConfig)
	mux.HandleFunc("GET /api/fs", s.handleListDir)
	mux.HandleFunc("POST /api/tasks/preview", s.handlePreview)
	mux.HandleFunc("POST /api/tasks", s.handleCreateTask)
	mux.HandleFunc("GET /api/tasks", s.handleListTasks)
	mux.HandleFunc("POST /api/tasks/{id}/start", s.handleStartTask)
	mux.HandleFunc("POST /api/tasks/{id}/pause", s.handlePauseTask)
	mux.HandleFunc("POST /api/tasks/{id}/cancel", s.handleCancelTask)
	mux.HandleFunc("DELETE /api/tasks/{id}", s.handleDeleteTask)
	if s.static != nil {
		mux.Handle("GET /", s.static)
	} else {
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "前端资源未构建，请先执行 make web", http.StatusNotFound)
		})
	}
	return s.withMiddleware(mux)
}

// withMiddleware 添加 CORS、异常恢复与请求日志。
func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec.status != http.StatusOK && !strings.HasPrefix(r.URL.Path, "/api/tasks") {
				s.log.Warn("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
			}
			if v := recover(); v != nil {
				s.log.Error("请求 %s %s 发生异常：%v", r.Method, r.URL.Path, v)
			}
		}()
		next.ServeHTTP(rec, r)
	})
}

// statusRecorder 记录响应状态码。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader 记录状态码后写回。
func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// handleInfo 返回应用元信息。
func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":          meta.Version,
		"author":           meta.Author,
		"repo":             meta.Repo,
		"defaultModelRoot": config.DefaultModelRoot(),
		"platform":         runtime.GOOS,
	})
}

// handleGetConfig 返回当前配置。
func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	cfg := s.cfg.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"modelMirrorSource": cfg.ModelMirrorSource,
		"modelRoot":         cfg.ModelRoot,
		"defaultModelRoot":  config.DefaultModelRoot(),
		"pathHistory":       cfg.PathHistory,
	})
}

// updateConfigRequest 保存配置的请求体。
type updateConfigRequest struct {
	ModelMirrorSource string `json:"modelMirrorSource"`
	ModelRoot         string `json:"modelRoot"`
}

// handleUpdateConfig 校验并保存配置。
func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req updateConfigRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求参数格式不正确")
		return
	}
	cfg, err := s.cfg.Update(req.ModelMirrorSource, req.ModelRoot)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.log.Info("配置已更新：镜像源=%s 模型根路径=%s", cfg.ModelMirrorSource, cfg.ModelRoot)
	writeJSON(w, http.StatusOK, map[string]any{
		"modelMirrorSource": cfg.ModelMirrorSource,
		"modelRoot":         cfg.ModelRoot,
		"defaultModelRoot":  config.DefaultModelRoot(),
		"pathHistory":       cfg.PathHistory,
	})
}

// handleListTasks 返回全部任务。
func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"tasks": s.tasks.List()})
}

// handleStartTask 开始下载。
func (s *Server) handleStartTask(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, func(id int) (downloader.Task, error) { return s.tasks.Start(id) })
}

// handlePauseTask 暂停下载。
func (s *Server) handlePauseTask(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, func(id int) (downloader.Task, error) { return s.tasks.Pause(id) })
}

// handleCancelTask 取消下载。
func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	s.handleTaskAction(w, r, func(id int) (downloader.Task, error) { return s.tasks.Cancel(id) })
}

// handleTaskAction 处理任务状态变更请求。
func (s *Server) handleTaskAction(w http.ResponseWriter, r *http.Request, action func(int) (downloader.Task, error)) {
	id, err := parseTaskID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "任务ID不正确")
		return
	}
	task, err := action(id)
	if err != nil {
		if errors.Is(err, downloader.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if latest, ok := s.tasks.Get(id); ok {
		task = latest
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

// handleDeleteTask 删除任务。
func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseTaskID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "任务ID不正确")
		return
	}
	if err := s.tasks.Delete(id); err != nil {
		if errors.Is(err, downloader.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "任务已删除"})
}

// decodeJSON 解码请求体，限制请求大小。
func decodeJSON(r *http.Request, v any) error {
	defer func() { _ = r.Body.Close() }()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("输出响应失败：%v", err)
	}
}

// writeError 输出错误响应。
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
