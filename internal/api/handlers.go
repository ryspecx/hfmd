package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ryspecx/hfmd/internal/downloader"
	"github.com/ryspecx/hfmd/internal/urlx"
)

// taskRequest 解析与创建任务的请求体。
type taskRequest struct {
	ModelSource string `json:"modelSource"`
	TargetDir   string `json:"targetDir"`
	TaskName    string `json:"taskName"`
}

// taskInfo 模型文件的基本信息。
type taskInfo struct {
	FileName    string `json:"fileName"`
	DownloadURL string `json:"downloadUrl"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
	StoreDir    string `json:"storeDir"`
	FilePath    string `json:"filePath"`
	TaskName    string `json:"taskName"`
}

// prepare 校验模型源地址、推导下载地址并探测远端文件信息。
func (s *Server) prepare(req taskRequest) (taskInfo, error) {
	cfg := s.cfg.Get()
	downloadURL, err := urlx.Resolve(req.ModelSource, cfg.ModelMirrorSource)
	if err != nil {
		return taskInfo{}, err
	}
	storeDir, err := resolveTargetDir(cfg.ModelRoot, req.TargetDir)
	if err != nil {
		return taskInfo{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	info, err := downloader.Probe(ctx, downloadURL)
	if err != nil {
		return taskInfo{}, err
	}

	fileName := info.FileName
	if fileName == "" {
		fileName = urlx.FileName(downloadURL)
	}
	return taskInfo{
		FileName:    fileName,
		DownloadURL: downloadURL,
		Size:        info.Size,
		ContentType: info.ContentType,
		StoreDir:    storeDir,
		FilePath:    filepath.Join(storeDir, fileName),
		TaskName:    fileName,
	}, nil
}

// handlePreview 返回模型文件基本信息，不创建任务。
func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求参数格式不正确")
		return
	}
	info, err := s.prepare(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// handleCreateTask 创建下载任务。
func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req taskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求参数格式不正确")
		return
	}
	info, err := s.prepare(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := strings.TrimSpace(req.TaskName)
	if name == "" {
		name = info.TaskName
	}
	task, err := s.tasks.Add(downloader.Task{
		Name:        name,
		SourceURL:   strings.TrimSpace(req.ModelSource),
		DownloadURL: info.DownloadURL,
		StoreDir:    info.StoreDir,
		FilePath:    info.FilePath,
		FileName:    info.FileName,
		Size:        info.Size,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

// dirItem 目录项。
type dirItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// handleListDir 列出指定目录下的子目录，用于前端选择模型根路径。
func (s *Server) handleListDir(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if p == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			writeError(w, http.StatusBadRequest, "无法获取用户主目录")
			return
		}
		p = home
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			writeError(w, http.StatusBadRequest, "无法获取用户主目录")
			return
		}
		p = filepath.Join(home, strings.TrimLeft(p[1:], `/\`))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		writeError(w, http.StatusBadRequest, "目录路径不正确")
		return
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		writeError(w, http.StatusBadRequest, "目录不存在或不可访问")
		return
	}

	dirs := make([]dirItem, 0, len(entries))
	for _, entry := range entries {
		full := filepath.Join(abs, entry.Name())
		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(full); err == nil {
				isDir = info.IsDir()
			}
		}
		if isDir {
			dirs = append(dirs, dirItem{Name: entry.Name(), Path: full})
		}
	}
	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})

	parent := filepath.Dir(abs)
	if parent == abs {
		parent = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":   abs,
		"parent": parent,
		"dirs":   dirs,
	})
}

// resolveTargetDir 将任务本地路径统一为绝对存储目录并确保其存在。
func resolveTargetDir(root, target string) (string, error) {
	t := strings.TrimSpace(target)
	var dir string
	switch {
	case t == "":
		dir = root
	case filepath.IsAbs(t):
		dir = t
	default:
		dir = filepath.Join(root, t)
	}
	dir = filepath.Clean(dir)
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return "", errors.New("模型本地路径已存在同名文件，请重新输入")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建模型本地目录失败：%v", err)
	}
	return dir, nil
}

// parseTaskID 从路径参数中解析任务 ID。
func parseTaskID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("任务ID不正确")
	}
	return id, nil
}
