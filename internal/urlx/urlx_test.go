package urlx

import "testing"

// TestResolve 覆盖模型下载地址推导的关键规则。
func TestResolve(t *testing.T) {
	cases := []struct {
		name    string
		source  string
		mirror  string
		want    string
		wantErr bool
	}{
		{
			name:   "huggingface 转 hf-mirror",
			source: "https://huggingface.co/MiniMaxAI/MiniMax-H3/blob/main/audio_vae/diffusion_pytorch_model.safetensors",
			mirror: "https://hf-mirror.com",
			want:   "https://hf-mirror.com/MiniMaxAI/MiniMax-H3/resolve/main/audio_vae/diffusion_pytorch_model.safetensors",
		},
		{
			name:   "huggingface 转自定义镜像",
			source: "https://huggingface.co/org/repo/resolve/main/model.safetensors",
			mirror: "https://mirror.example.com",
			want:   "https://mirror.example.com/org/repo/resolve/main/model.safetensors",
		},
		{
			name:   "自定义镜像不改写 blob 路径",
			source: "https://huggingface.co/org/repo/blob/main/model.safetensors",
			mirror: "https://mirror.example.com",
			want:   "https://mirror.example.com/org/repo/blob/main/model.safetensors",
		},
		{
			name:   "未配置镜像源时直连 huggingface 下载地址",
			source: "https://huggingface.co/org/repo/blob/main/model.safetensors",
			mirror: "",
			want:   "https://huggingface.co/org/repo/blob/main/model.safetensors",
		},
		{
			name:   "modelscope 保持原样",
			source: "https://www.modelscope.cn/models/MiniMax/MiniMax-H3/resolve/master/a.safetensors",
			mirror: "https://hf-mirror.com",
			want:   "https://www.modelscope.cn/models/MiniMax/MiniMax-H3/resolve/master/a.safetensors",
		},
		{
			name:    "http 协议被拒绝",
			source:  "http://huggingface.co/org/repo/resolve/main/a.bin",
			mirror:  "https://hf-mirror.com",
			wantErr: true,
		},
		{
			name:    "无效地址被拒绝",
			source:  "not-a-url",
			mirror:  "https://hf-mirror.com",
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(tc.source, tc.mirror)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("期望报错，实际得到 %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("解析失败：%v", err)
			}
			if got != tc.want {
				t.Fatalf("期望 %q，实际 %q", tc.want, got)
			}
		})
	}
}

// TestNormalizeMirror 覆盖镜像源规范化规则。
func TestNormalizeMirror(t *testing.T) {
	if got, err := NormalizeMirror("hf-mirror.com/"); err != nil || got != "https://hf-mirror.com" {
		t.Fatalf("自动补全协议失败：%q %v", got, err)
	}
	if _, err := NormalizeMirror("http://hf-mirror.com"); err == nil {
		t.Fatal("http 镜像源应被拒绝")
	}
}

// TestFileName 覆盖文件名提取。
func TestFileName(t *testing.T) {
	got := FileName("https://huggingface.co/org/repo/resolve/main/audio_vae/model.safetensors")
	if got != "model.safetensors" {
		t.Fatalf("文件名提取错误：%q", got)
	}
}
