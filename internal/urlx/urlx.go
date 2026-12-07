// Package urlx 负责模型镜像源与模型源地址的校验、规范化及下载地址推导。
package urlx

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

// 常见错误提示，保持与前端交互文案一致。
var (
	ErrMirrorScheme = errors.New("目前仅支持https协议的模型镜像源，请重新输入")
	ErrMirrorEmpty  = errors.New("模型镜像源地址不能为空，请重新输入")
	ErrMirrorFormat = errors.New("模型镜像源地址格式不正确，请重新输入")
	ErrSourceScheme = errors.New("目前仅支持https协议的模型下载，请重新输入")
	ErrSourceFormat = errors.New("请输入正确的模型下载地址")
)

// NormalizeMirror 校验并规范化模型镜像源地址。
// 未包含协议头时自动补全 https://，仅允许 https 协议，返回结果去除末尾斜杠。
func NormalizeMirror(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", ErrMirrorEmpty
	}
	if !strings.Contains(v, "://") {
		v = "https://" + v
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || strings.HasPrefix(u.Host, ":") {
		return "", ErrMirrorFormat
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", ErrMirrorScheme
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// ValidateSource 校验模型源地址，仅允许 https 且必须包含主机与路径。
func ValidateSource(raw string) (*url.URL, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return nil, ErrSourceFormat
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return nil, ErrSourceFormat
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, ErrSourceScheme
	}
	if strings.Trim(u.Path, "/") == "" {
		return nil, ErrSourceFormat
	}
	return u, nil
}

// Resolve 根据模型源地址与镜像源地址推导实际下载地址。
// 仅当源地址属于 huggingface.co 时才替换域名；
// 仅当源地址属于 huggingface.co 且镜像源为 hf-mirror.com 时才把 /blob/ 转为 /resolve/
// 其他镜像源的路径映射规则暂不支持（保持原路径不变）。
func Resolve(source, mirror string) (string, error) {
	u, err := ValidateSource(source)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	if host != "huggingface.co" {
		return u.String(), nil
	}

	download := *u
	mirrorHost := ""
	trimmed := strings.TrimSpace(mirror)
	if trimmed != "" {
		m, err := NormalizeMirror(trimmed)
		if err != nil {
			return "", err
		}
		mu, err := url.Parse(m)
		if err != nil {
			return "", ErrMirrorFormat
		}
		mirrorHost = strings.ToLower(strings.TrimPrefix(mu.Hostname(), "www."))
		download.Scheme = "https"
		download.Host = mu.Host
		if prefix := strings.TrimSuffix(mu.Path, "/"); prefix != "" {
			download.Path = prefix + download.Path
		}
	}
	if mirrorHost == "hf-mirror.com" {
		download.Path = strings.Replace(download.Path, "/blob/", "/resolve/", 1)
	}
	download.RawPath = ""
	return download.String(), nil
}

// FileName 从下载地址中提取文件名，无法提取时返回默认文件名。
func FileName(downloadURL string) string {
	u, err := url.Parse(downloadURL)
	if err != nil {
		return "model.bin"
	}
	name := path.Base(u.Path)
	if name == "" || name == "." || name == "/" || name == ".." {
		return "model.bin"
	}
	if unescaped, err := url.PathUnescape(name); err == nil && unescaped != "" {
		name = unescaped
	}
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		return "model.bin"
	}
	return name
}
