<div align="center">

<img src="assets/icon.png" width="96" height="96" alt="轻帧 QingZhen" />

# 轻帧 · QingZhen

**轻量、离线、开箱即用的跨平台原生批量视频压缩工具**

[![Platform](https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-0078D6?style=flat-square)](https://github.com/harenk1337/qingzhen/releases)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go)](https://go.dev/)
[![FFmpeg](https://img.shields.io/badge/FFmpeg-9.1_Trimmed-007808?style=flat-square&logo=ffmpeg)](https://ffmpeg.org/)
[![License: GPL-3.0](https://img.shields.io/badge/License-GPL--3.0-blue?style=flat-square)](LICENSE)
[![Build Trimmed FFmpeg & Portable](https://github.com/harenk1337/qingzhen/actions/workflows/build-ffmpeg.yml/badge.svg)](https://github.com/harenk1337/qingzhen/actions/workflows/build-ffmpeg.yml)

</div>

---

## 简介

**轻帧（QingZhen）** 是一款支持 **Windows x64 / macOS (Apple Silicon) / Linux x64** 的本地批量视频压缩桌面应用。界面基于 Go 与 [MyGo](https://github.com/egoist/mygo) 原生渲染，内置裁剪编译的静态版 **FFmpeg 9.1**——无需单独安装 FFmpeg、无需配置环境变量，不依赖任何外部运行时，解压即可离线完成视频探测与高质量转码。

## 特性亮点

- **原生界面与主题**：基于 MyGo v0.9.0 原生绘制，支持文件拖拽批量入队、亮色 / 暗色模式一键切换并记忆偏好。
- **零依赖开箱即用**：内置裁剪版静态 FFmpeg 9.1（单 EXE 约 `23.0 MiB`，绿色便携压缩包约 `16.7 MiB`），同时承担媒体探测与转码，无需额外 `ffprobe`。
- **真·绿色便携模式**：当程序同级目录存在 `data/` 文件夹时，主题配置与内置 FFmpeg 解压缓存均保存在 `data/` 内，不写入 `%APPDATA%`、`%LOCALAPPDATA%` 或注册表；删除整个文件夹即可彻底清理。
- **主流编码全支持**：支持 **H.264**、**H.265 (HEVC)**、**AV1**（CPU 端采用更快且高压缩率的 **SVT-AV1** 编码与 **dav1d** 软件解码）。
- **NVIDIA NVENC 智能加速**：启动时按编码器分别试编码检测 NVENC 支持；硬件编码失败时自动从头回退 CPU 重试，确保任务稳定完成。
- **精细参数与实时提示**：提供三档快捷预设（高清 / 均衡 / 小体积）、**CRF 16–45 微调**、分辨率上限、**帧率上限**（仅限制高帧率、不补帧）、**音轨与 AAC 码率控制**；每项设置旁均提供 `?` 悬停使用提示。
- **安全非破坏性输出**：临时文件转码完成后校验时长与音轨数，再原子重命名为 `原名_compressed.mp4`（重名自动递增 `_2`、`_3`），绝不覆盖原视频或已有输出；取消或关闭窗口自动清理未完成临时文件。

---

## 快速开始

### 1. 绿色便携版（推荐）

前往 [GitHub Releases](https://github.com/harenk1337/qingzhen/releases) 下载对应平台压缩包并解压即可使用：

- **Windows x64**（`QingZhen-*-windows-amd64.zip`）：双击运行 `QingZhen.exe`。
- **macOS (Apple Silicon)**（`QingZhen-*-macos-arm64.zip`）：打开 `QingZhen.app`（首次打开如遇“无法验证开发者”提示，在终端执行 `xattr -dr com.apple.quarantine QingZhen.app`）。
- **Linux x64**（`QingZhen-*-linux-amd64.tar.gz`）：解压后运行 `./qingzhen`（桌面环境需安装 GTK3 / WebKitGTK 系统库）。

拖入视频或点击 **添加视频** 多选，在右侧调整参数后点击 **开始压缩**；完成后点击队列行右侧的文件夹图标即可在文件管理器中定位输出。

> **便携模式说明**：便携包内已自带 `data/` 目录。首次运行会在 `data/ffmpeg-<hash>/` 下缓存内置 `ffmpeg.exe`，主题设置保存在 `data/theme`；若单独复制 `QingZhen.exe` 运行（无同级 `data/` 目录），则会使用 `%LOCALAPPDATA%\QingZhen` 与 `%APPDATA%\QingZhen`。

### 2. 命令行传参

支持通过命令行直接传入视频路径启动并自动加入队列：

```powershell
QingZhen.exe .\video1.mkv .\video2.mp4
```

---

## 参数与编码器参考

### 视频编码器对比

| 编码器 | CPU 编码器 | GPU 编码器 | 常用 CRF 参考 | 适用场景 |
| --- | --- | --- | --- | --- |
| **H.264**（默认） | `libx264` | `h264_nvenc` | `21 – 31` | 兼容性最佳，几乎所有设备、网页与播放器均可直接播放 |
| **H.265 (HEVC)** | `libx265` | `hevc_nvenc` | `24 – 33` | 同画质体积比 H.264 更小（输出带 `hvc1` 标签），适合现代设备与归档 |
| **AV1** | `libsvtav1` | `av1_nvenc` | `28 – 40` | 压缩率最高，适合极致体积控制；`av1_nvenc` 需 RTX 40 系列及以上显卡 |

### 可调参数说明

- **压缩偏好与 CRF 微调**：`高清`（21）、`均衡`（26，默认）、`小体积`（31），并支持通过滑块或 `−`/`+` 按钮在 `16–45` 之间微调。数值越小画质越高、体积越大；反之体积越小。
- **输出分辨率**：`原始分辨率`、`最高 1080p`、`最高 720p`、`最高 480p`。按比例限制最大高度，不放大低分辨率视频，奇数边长自动向下调整为偶数。
- **帧率上限**：`原始帧率`、`最高 60 fps`、`最高 30 fps`、`最高 24 fps`。通过 `-fpsmax` 仅对高帧率视频降帧，不会对低帧率视频补帧。
- **GPU 加速**：仅加速视频编码（解码、缩放与音频由 CPU 处理）。同数值下 NVENC 体积通常略大于 CPU 编码；对极小分辨率或驱动不支持的素材，程序会自动切换 CPU 重试。
- **音频设置**：支持关闭以静音，或开启后选择 **全部音轨** / **仅主音轨**，并支持设置 AAC 码率（`64` / `96` / `128` / `192` / `256 kbps`）。字幕、附件与封面流不保留。

---

## 从源码构建

### 环境要求

- Windows 10 / 11 x64
- [Go 1.27+](https://go.dev/dl/)
- （可选）若需重新生成图标资源：MinGW-w64 `windres`
- （可选）若需重新裁剪编译 FFmpeg：Git Bash 或 MSYS2 UCRT64 + MinGW-w64 (`gcc` / `cmake` / `ninja` / `nasm` / `meson` / `pkgconf`)

### 常用开发命令

在项目根目录 PowerShell 中运行：

```powershell
# 直接运行
go run .

# 运行单元测试
go test -count=1 -v ./...

# 静态检查与格式检查
go vet ./...
gofmt -l .

# 构建独立单文件可执行程序
go build -trimpath -ldflags='-H windowsgui -s -w' -o QingZhen.exe .

# 一键构建绿色便携包（输出至 dist\QingZhen-portable-windows-amd64.zip 及 .sha256）
go run assets/package_portable.go
```

如需运行完整本地样片与硬件编码测试（需在 `video-demo/` 放置 `demo1.mkv`、`demo2.mkv`）：

```powershell
$env:TEST_DEMOS = '1'
$env:TEST_NVENC = '1'   # 无 NVIDIA 显卡时可省略此行
go test -count=1 -v ./...
Remove-Item Env:TEST_DEMOS, Env:TEST_NVENC -ErrorAction SilentlyContinue
```

### 重新裁剪编译 FFmpeg

仓库已内置裁剪版 `assets/ffmpeg.exe.gz`（约 `11.6 MiB`），克隆源码后可直接 `go build` 无需自行编译 FFmpeg。如需自定义版本或组件，可通过脚本或 GitHub Actions 重新构建：

```bash
# 本地 Git Bash / MSYS2 UCRT64（支持 --proxy 指定代理）
bash scripts/build_ffmpeg.sh --proxy http://127.0.0.1:7897 --out .ffmpeg-build/out/ffmpeg.exe
```

随后将新生成的二进制压缩嵌入：

```powershell
$env:FFMPEG_PATH = '.ffmpeg-build\out\ffmpeg.exe'
go run assets/bundle_ffmpeg.go
Remove-Item Env:FFMPEG_PATH
```

也可以在 GitHub Actions 中手动触发 [build-ffmpeg.yml](.github/workflows/build-ffmpeg.yml)，在云端自动编译裁剪版 FFmpeg、运行测试并产出绿色便携包 Artifact。

如需更新应用图标，编辑 `assets/icon.svg` 后运行 `go generate .` 重新生成 `assets/icon.png` 与 `icon_windows_amd64.syso`。

---

## 项目结构

```text
qingzhen/
├── main.go                       # 原生窗口、队列调度与状态管理
├── view.go                       # MyGo 界面布局、交互控件与悬停提示
├── theme.go                      # 亮色 / 暗色主题与配置持久化
├── ffmpeg.go                     # 内置 FFmpeg 解压、缓存与便携目录探测
├── media.go                      # 媒体探测（ffmpeg -i 解析）、缩略图与转码管线
├── media_test.go / view_test.go  # 媒体解析、解压缓存、转码与 UI 单元测试
├── assets/
│   ├── ffmpeg.exe.gz             # 裁剪编译的静态版 FFmpeg 9.1（gzip 压缩）
│   ├── bundle_ffmpeg.go          # 压缩打包 FFmpeg 脚本
│   ├── package_portable.go       # 绿色便携包与 SHA-256 打包脚本
│   ├── generate.go               # 图标生成脚本
│   └── icon.*                    # 应用 SVG / PNG / ICO / RC 资源
├── scripts/
│   └── build_ffmpeg.sh           # 可复用的裁剪静态 FFmpeg 构建脚本
└── .github/workflows/
    └── build-ffmpeg.yml          # 云端自动构建 FFmpeg 与便携包工作流
```

---

## 开源许可与致谢

- 本项目基于 **[GNU General Public License v3.0](LICENSE)** 开源（因内嵌静态链接 `libx264`、`libx265` 等 GPLv3 组件的 FFmpeg 9.1）。
- 感谢以下优秀开源项目：
  - [MyGo](https://github.com/egoist/mygo) — 简洁高效的 Go 原生桌面 UI 框架
  - [FFmpeg](https://ffmpeg.org/) — 强大的音视频处理核心
  - [x264](https://www.videolan.org/developers/x264.html) · [x265](https://www.videolan.org/developers/x265.html) · [SVT-AV1](https://gitlab.com/AOMediaCodec/SVT-AV1) · [dav1d](https://code.videolan.org/videolan/dav1d)
