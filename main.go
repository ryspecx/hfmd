// hfmd 是一个基于 Go 的 Huggingface 模型文件下载服务。
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ryspecx/hfmd/internal/api"
	"github.com/ryspecx/hfmd/internal/config"
	"github.com/ryspecx/hfmd/internal/downloader"
	"github.com/ryspecx/hfmd/internal/logger"
	"github.com/ryspecx/hfmd/internal/meta"
)

// webFiles 内嵌构建后的前端资源（由 hfmd-web 构建输出到 internal/web）。
//
//go:embed all:internal/web
var webFiles embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "启动失败：%v\n", err)
		os.Exit(1)
	}
}

// run 初始化日志、配置、任务管理器与 HTTP 服务。
func run() error {
	// 配置文件与日志统一存放在程序文件所在目录
	appDir, err := executableDir()
	if err != nil {
		return fmt.Errorf("获取程序所在目录失败：%w", err)
	}
	lg, err := logger.Init(filepath.Join(appDir, "hfmd.log"))
	if err != nil {
		return fmt.Errorf("初始化日志失败：%w", err)
	}
	defer lg.Close()
	log.SetOutput(lg.Writer())
	log.SetFlags(0)

	cfgStore, err := config.Load(appDir)
	if err != nil {
		return fmt.Errorf("加载配置失败：%w", err)
	}
	mgr, err := downloader.New(filepath.Join(appDir, "tasks.json"), lg)
	if err != nil {
		return fmt.Errorf("加载任务记录失败：%w", err)
	}
	mgr.EnableAria2()

	dist, err := fs.Sub(webFiles, "internal/web")
	if err != nil {
		return fmt.Errorf("加载前端资源失败：%w", err)
	}
	srv := api.New(cfgStore, mgr, lg, api.NewStaticHandler(dist))

	ln, port, err := listen(8080)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	cfg := cfgStore.Get()
	lg.Info("%s %s 启动成功", meta.Name, meta.Version)
	lg.Info("服务地址：http://localhost:%d", port)
	lg.Info("作者：%s  仓库：%s", meta.Author, meta.Repo)
	lg.Info("模型镜像源：%s", cfg.ModelMirrorSource)
	lg.Info("模型根路径：%s", cfg.ModelRoot)
	lg.Info("下载引擎：%s", mgr.Engine())
	lg.Info("程序目录：%s", appDir)
	lg.Info("日志文件：%s", filepath.Join(appDir, "hfmd.log"))

	errCh := make(chan error, 1)
	go func() {
		if serveErr := httpServer.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case serveErr := <-errCh:
		return serveErr
	case <-sigCh:
		lg.Info("收到退出信号，正在关闭服务…")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		lg.Warn("关闭 HTTP 服务超时：%v", err)
	}
	mgr.Shutdown()
	lg.Info("服务已退出")
	return nil
}

// listen 从指定端口开始尝试监听，直到找到可用端口。
func listen(start int) (net.Listener, int, error) {
	var lastErr error
	for port := start; port < start+200; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, port, nil
		}
		lastErr = err
	}
	return nil, 0, fmt.Errorf("未找到可用端口（%d-%d）：%w", start, start+199, lastErr)
}

// executableDir 返回可执行文件所在目录，用于统一存放配置与日志文件。
func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}
