// Package config 负责应用配置的加载、校验与持久化。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ryspecx/hfmd/internal/urlx"
)

// 默认配置值。
const (
	// DefaultMirror 默认模型镜像源。
	DefaultMirror = "https://hf-mirror.com"
	// maxHistory 模型根路径历史记录上限。
	maxHistory = 10
)

// Config 应用配置。
type Config struct {
	// ModelMirrorSource 模型镜像源地址。
	ModelMirrorSource string `json:"modelMirrorSource"`
	// ModelRoot 本地模型根路径。
	ModelRoot string `json:"modelRoot"`
	// PathHistory 历史有效模型根路径。
	PathHistory []string `json:"pathHistory"`
}

// Store 提供配置的并发安全读写能力。
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// DefaultModelRoot 返回当前用户主目录下的 models 目录。
func DefaultModelRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "models"
	}
	return filepath.Join(home, "models")
}

// Load 从指定配置目录加载配置，不存在时使用默认值。
func Load(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建配置目录失败：%w", err)
	}
	s := &Store{
		path: filepath.Join(dir, "config.json"),
		cfg: Config{
			ModelMirrorSource: DefaultMirror,
			ModelRoot:         DefaultModelRoot(),
			PathHistory:       []string{},
		},
	}
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		var c Config
		if json.Unmarshal(data, &c) == nil {
			if m, err := urlx.NormalizeMirror(c.ModelMirrorSource); err == nil {
				s.cfg.ModelMirrorSource = m
			}
			if r, err := normalizeRoot(c.ModelRoot); err == nil {
				s.cfg.ModelRoot = r
			}
			s.cfg.PathHistory = normalizeHistory(c.PathHistory)
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, fmt.Errorf("读取配置文件失败：%w", err)
	}

	if root, err := normalizeRoot(s.cfg.ModelRoot); err == nil {
		s.cfg.ModelRoot = root
		s.addHistory(root)
	}
	if err := s.save(); err != nil {
		return nil, err
	}
	return s, nil
}

// Get 返回当前配置的副本。
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.cfg
	cfg.PathHistory = append([]string{}, s.cfg.PathHistory...)
	return cfg
}

// Update 校验并保存镜像源与模型根路径，返回最新配置。
func (s *Store) Update(mirror, root string) (Config, error) {
	m, err := urlx.NormalizeMirror(mirror)
	if err != nil {
		return Config{}, err
	}
	r, err := normalizeRoot(root)
	if err != nil {
		return Config{}, err
	}

	s.mu.Lock()
	s.cfg.ModelMirrorSource = m
	s.cfg.ModelRoot = r
	s.addHistory(r)
	cfg := s.cfg
	cfg.PathHistory = append([]string{}, s.cfg.PathHistory...)
	s.mu.Unlock()

	if err := s.save(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// addHistory 追加模型根路径历史记录，调用方需持有写锁。
func (s *Store) addHistory(root string) {
	history := []string{root}
	for _, p := range s.cfg.PathHistory {
		if p != root {
			history = append(history, p)
		}
	}
	if len(history) > maxHistory {
		history = history[:maxHistory]
	}
	s.cfg.PathHistory = history
}

// save 以原子方式写入配置文件。
func (s *Store) save() error {
	s.mu.RLock()
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("序列化配置失败：%w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入配置失败：%w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("保存配置失败：%w", err)
	}
	return nil
}

// normalizeRoot 校验并规范化模型根路径，必要时自动创建目录。
func normalizeRoot(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("模型根路径不能为空，请重新输入")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("无法获取用户主目录，请重新输入")
		}
		p = filepath.Join(home, strings.TrimLeft(p[1:], `/\`))
	}
	if !filepath.IsAbs(p) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New("模型根路径必须为绝对路径，请重新输入")
		}
		p = filepath.Join(home, p)
	}
	p = filepath.Clean(p)
	if info, err := os.Stat(p); err == nil && !info.IsDir() {
		return "", errors.New("模型根路径不是目录，请重新输入")
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", fmt.Errorf("模型根路径不可用：%v", err)
	}
	return p, nil
}

// normalizeHistory 去重并规范化历史路径，仅保留仍然存在的目录。
func normalizeHistory(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		v := strings.TrimSpace(p)
		if v == "" || seen[v] || !filepath.IsAbs(v) {
			continue
		}
		if info, err := os.Stat(v); err != nil || !info.IsDir() {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
