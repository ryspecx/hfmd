// Package aria2 通过 aria2c 的 JSON-RPC 接口实现外部下载引擎。
package aria2

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Status aria2 下载状态快照。
type Status struct {
	// GID 下载唯一标识。
	GID string `json:"gid"`
	// State 状态：active / waiting / paused / complete / error / removed。
	State string `json:"status"`
	// TotalLength 文件总大小（字节，字符串形式）。
	TotalLength string `json:"totalLength"`
	// CompletedLength 已下载字节数（字符串形式）。
	CompletedLength string `json:"completedLength"`
	// DownloadSpeed 当前下载速度（字节/秒，字符串形式）。
	DownloadSpeed string `json:"downloadSpeed"`
	// ErrorMessage 失败原因。
	ErrorMessage string `json:"errorMessage"`
}

// ErrDownloadNotFound 表示 aria2 中不存在指定下载。
var ErrDownloadNotFound = errors.New("aria2 下载不存在")

// Client 表示一个 aria2c 后台进程及其 RPC 客户端。
type Client struct {
	cmd     *exec.Cmd
	port    int
	secret  string
	baseURL string
	http    *http.Client
	exited  chan struct{}
	seq     atomic.Uint64
}

// Available 检测系统中是否可执行 aria2c。
func Available() bool {
	_, err := exec.LookPath("aria2c")
	return err == nil
}

// Start 启动 aria2c 后台进程，待 RPC 就绪后返回客户端。
func Start() (*Client, error) {
	bin, err := exec.LookPath("aria2c")
	if err != nil {
		return nil, fmt.Errorf("未找到 aria2c：%w", err)
	}
	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("分配 aria2 RPC 端口失败：%w", err)
	}
	secret, err := randomSecret()
	if err != nil {
		return nil, fmt.Errorf("生成 aria2 RPC 密钥失败：%w", err)
	}

	cmd := exec.Command(bin,
		"--no-conf=true",
		"--enable-rpc=true",
		"--rpc-listen-all=false",
		"--rpc-listen-port="+strconv.Itoa(port),
		"--rpc-secret="+secret,
		"--continue=true",
		"--auto-file-renaming=false",
		"--allow-overwrite=true",
		"--file-allocation=none",
		"--summary-interval=0",
		"--console-log-level=warn",
		"--quiet=true",
		"--disable-ipv6=true",
		"--max-concurrent-downloads=5",
		// -s 分块数
		"--split=16",
		// -x 单服务器最大连接数
		"--max-connection-per-server=16",
	)
	// 捕获输出，启动失败时用于给出原因
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 aria2c 失败：%w", err)
	}

	c := &Client{
		cmd:     cmd,
		port:    port,
		secret:  secret,
		baseURL: fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", port),
		http:    &http.Client{Timeout: 10 * time.Second},
		exited:  make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		close(c.exited)
	}()

	// 等待 RPC 就绪，最多 5 秒
	deadline := time.Now().Add(5 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := c.call(ctx, "aria2.getVersion")
		cancel()
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			c.kill()
			return nil, fmt.Errorf("aria2c RPC 未就绪：%w", err)
		}
		if c.done() {
			msg := strings.TrimSpace(output.String())
			if msg == "" {
				msg = "无输出"
			}
			return nil, fmt.Errorf("aria2c 进程已退出：%s", msg)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Port 返回 RPC 监听端口。
func (c *Client) Port() int { return c.port }

// AddURI 添加一个 HTTP 下载任务并返回其 GID。
func (c *Client) AddURI(ctx context.Context, uri, dir, out string) (string, error) {
	options := map[string]string{
		"dir":                dir,
		"out":                out,
		"continue":           "true",
		"auto-file-renaming": "false",
		"allow-overwrite":    "true",
	}
	raw, err := c.call(ctx, "aria2.addUri", []string{uri}, options)
	if err != nil {
		return "", err
	}
	var gid string
	if err := json.Unmarshal(raw, &gid); err != nil {
		return "", fmt.Errorf("解析 aria2 返回结果失败：%w", err)
	}
	return gid, nil
}

// TellStatus 查询指定下载的进度信息。
func (c *Client) TellStatus(ctx context.Context, gid string) (Status, error) {
	keys := []string{"gid", "status", "totalLength", "completedLength", "downloadSpeed", "errorMessage"}
	raw, err := c.call(ctx, "aria2.tellStatus", gid, keys)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(raw, &st); err != nil {
		return Status{}, fmt.Errorf("解析 aria2 状态失败：%w", err)
	}
	return st, nil
}

// Has 判断 aria2 是否仍持有指定下载。
func (c *Client) Has(ctx context.Context, gid string) bool {
	_, err := c.TellStatus(ctx, gid)
	return err == nil
}

// Pause 暂停下载，保留进度与控制文件以便继续。
func (c *Client) Pause(ctx context.Context, gid string) error {
	_, err := c.call(ctx, "aria2.forcePause", gid)
	return err
}

// Unpause 继续已暂停的下载。
func (c *Client) Unpause(ctx context.Context, gid string) error {
	_, err := c.call(ctx, "aria2.unpause", gid)
	return err
}

// Remove 移除下载并清理 aria2 侧的结果记录。
func (c *Client) Remove(ctx context.Context, gid string) error {
	if _, err := c.call(ctx, "aria2.forceRemove", gid); err != nil {
		return err
	}
	// 结果记录清理失败不影响下载移除
	_, _ = c.call(ctx, "aria2.removeDownloadResult", gid)
	return nil
}

// Close 关闭 aria2c 进程。
func (c *Client) Close() {
	if c == nil || c.cmd == nil || c.cmd.Process == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, _ = c.call(ctx, "aria2.shutdown")
	cancel()

	select {
	case <-c.exited:
	case <-time.After(2 * time.Second):
		c.kill()
		<-c.exited
	}
}

// kill 强制结束 aria2c 进程。
func (c *Client) kill() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
}

// done 报告 aria2c 进程是否已退出。
func (c *Client) done() bool {
	select {
	case <-c.exited:
		return true
	default:
		return false
	}
}

// rpcRequest JSON-RPC 请求体。
type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      string `json:"id"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
}

// rpcError JSON-RPC 错误信息。
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcResponse JSON-RPC 响应体。
type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// call 发送一次 RPC 请求并返回 result 原文。
func (c *Client) call(ctx context.Context, method string, params ...any) (json.RawMessage, error) {
	body := rpcRequest{
		JSONRPC: "2.0",
		ID:      strconv.FormatUint(c.seq.Add(1), 10),
		Method:  method,
		Params:  append([]any{"token:" + c.secret}, params...),
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("序列化 aria2 请求失败：%w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("创建 aria2 请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 aria2 RPC 失败：%w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	var out rpcResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("解析 aria2 响应失败：%w", err)
	}
	if out.Error != nil {
		if out.Error.Code == 1 {
			return nil, ErrDownloadNotFound
		}
		return nil, fmt.Errorf("aria2 返回错误：%s", out.Error.Message)
	}
	return out.Result, nil
}

// freePort 在本地随机选取一个可用端口。
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// randomSecret 生成随机 RPC 密钥。
func randomSecret() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
