# HFMD · Huggingface Model Downloader

一个自托管的 Huggingface 模型下载器：Go 单二进制后端 + React 前端，浏览器里配置镜像源、添加下载任务、查看进度与速度。

- 作者：Robin.Young
- 仓库：<https://github.com/ryspecx/hfmd>

## 为什么用它

- **离线可用的一体化服务**：前端已内嵌进可执行文件，下载即用，无需单独部署静态站点。
- **镜像源友好**：默认使用 `hf-mirror.com`，可将 Huggingface 地址自动换算为镜像下载地址。
- **断点续传**：暂停后继续，不必从头再来。
- **可选 aria2 加速**：系统装了 `aria2c` 时自动启用多连接下载，没装也不影响使用。

## 快速开始

### 直接运行

从 [Releases](https://github.com/ryspecx/hfmd/releases) 下载对应平台的可执行文件，放到任意目录后运行：

```bash
./hfmd            # Linux / macOS
hfmd.exe          # Windows（双击或命令行运行）
```

启动后控制台会打印服务地址，例如：

```
服务地址：http://localhost:8080
```

用浏览器打开该地址即可。8080 被占用时会自动顺延到下一个可用端口，请以控制台输出为准。

### 从源码构建

需要 Go 1.27+ 与 Node.js 20+：

```bash
make build      # 构建当前平台产物到 release/<系统>-<架构>/hfmd
make run        # 构建并运行
make build-all  # 交叉编译 Linux / macOS / Windows
```

产物统一输出到 `release/`：

```
release/
├── linux-amd64/hfmd
├── linux-arm64/hfmd
├── darwin-arm64/hfmd
├── darwin-amd64/hfmd
└── windows-amd64/hfmd.exe
```

## 使用说明

顶部菜单包含三个页面：**任务列表**（默认首页）、**新建任务**、**配置**。

### 1. 配置

- **模型镜像源**：默认 `https://hf-mirror.com`。可省略协议头（自动补 `https://`）；为安全起见仅支持 `https://`。
- **本地模型根路径**：默认是用户目录下的 `models`，可手动输入或点选目录，也可从历史有效路径中快速选择。

保存后立即生效，已创建的任务保持不变。

### 2. 新建任务

- **模型源地址**：仅支持 https 的**单文件地址**，例如：

  ```
  https://huggingface.co/MiniMaxAI/MiniMax-H3/blob/main/audio_vae/diffusion_pytorch_model.safetensors
  https://hf-mirror.com/MiniMaxAI/MiniMax-H3/resolve/main/audio_vae/diffusion_pytorch_model.safetensors
  https://www.modelscope.cn/models/MiniMax/MiniMax-H3/resolve/master/audio_vae/diffusion_pytorch_model.safetensors
  ```

  粘贴 Huggingface 的浏览页地址或 ComfyUI 模板所需的模型文件地址：镜像源为 `hf-mirror.com` 时会自动进行地址转换（`/blob/` 转为 `/resolve/`）。仓库主页地址（如 `https://huggingface.co/openai-community/gpt2`）**不支持**。

- **本地路径**：相对路径（如 `loras`、`vae`等）会拼到模型根路径下；绝对路径直接使用。目录不存在会自动创建。
- 填写后会解析出文件名、大小、类型与下载地址，确认无误后点「添加任务」。未手动解析时，添加前会自动解析一次。
- 添加成功后停留在当前页，可继续添加下一个任务。

### 3. 任务列表

- 展示序号、任务名称、大小、进度、速度、状态、时间（创建/完成两行）、详情与操作。
- 支持按名称检索、按状态筛选，按名称或创建时间排序。
- 操作说明：

  | 操作 | 说明 |
  | --- | --- |
  | 下载 | 开始或继续（断点续传） |
  | 暂停 | 中断当前下载，保留已下载内容 |
  | 取消 | 停止下载并清理未完成的临时文件 |
  | 删除 | 移除任务记录；已完成文件不会被删除 |

- 「详情」可查看文件名、模型源地址、实际下载地址、保存路径等，便于区分同名任务。

## 下载引擎

启动时自动检测系统中的 `aria2c`：

- **检测到**：优先用 aria2c 下载；暂停后继续可断点续传。
- **未检测到或启动失败**：自动使用内置下载器，功能不受影响；失败原因会写入日志。

启动日志会明确提示当前引擎：

```
已启用 aria2c 下载引擎（RPC 端口 43581）
下载引擎：aria2c
```

想用 aria2 加速时，先安装它再重启本程序：

```bash
# Debian / Ubuntu
sudo apt install aria2
# macOS
brew install aria2
# Windows：从 https://aria2.github.io 下载 aria2c.exe 并加入 PATH
```

## 数据文件位置

配置、任务记录与日志都保存在**可执行文件所在目录**，便于整体备份或迁移：

| 文件 | 说明 |
| --- | --- |
| `config.json` | 镜像源、模型根路径与历史路径 |
| `tasks.json` | 下载任务记录 |
| `hfmd.log` | 运行日志（错误、警告、任务事件） |

注意：换目录运行会得到一份新的数据；把这三个文件一起复制过去即可延续原有配置与任务。

## 常见问题

**Q：只能下载单文件，能下载整个仓库吗？**
A：目前不支持仓库主页或批量下载，请填写具体文件的下载地址。

**Q：提示「目前仅支持https协议的模型下载」？**
A：源地址与镜像源都必须是 `https://`，`http://` 会被拒绝。

**Q：任务显示失败怎么办？**
A：把鼠标移到「失败」标签上可看到原因；确认地址可访问后，点「下载」即可重试（已下载部分会尽量续传）。

**Q：换端口了怎么固定？**
A：程序从 8080 开始自动寻找空闲端口，不提供固定端口参数；如需固定，请先释放 8080。

**Q：支持断点续传吗？**
A：支持。暂停或程序重启后再次点「下载」会从中断处继续。

## 开发

```bash
make deps   # 安装前后端依赖
make dev    # 后端 go run . + 前端 npm run dev（Vite 代理 /api 到 8080）
make test   # go test ./...
make check  # gofmt + vet + test
```
