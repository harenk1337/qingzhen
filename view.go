package main

import (
	_ "embed"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:generate go run assets/generate.go
//go:generate windres -i assets/icon.rc -O coff -o icon_windows_amd64.syso

//go:embed assets/icon.png
var iconPNG []byte

//go:embed empty.svg
var emptyArt []byte

func glyph(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

var (
	art        = ui.MustParseSVG(emptyArt)
	plus       = glyph("M12 5v14M5 12h14")
	cross      = glyph("M6 6l12 12M6 18L18 6")
	folderIcon = glyph("M3 18V6q0-2 2-2h5l3 3h6q2 0 2 2v9q0 2-2 2H5q-2 0-2-2zM3 11h18")
	settings   = glyph("M4 7h4m5 0h7M4 17h8m5 0h3M8 7a2.5 2.5 0 1 1 5 0a2.5 2.5 0 1 1-5 0M12 17a2.5 2.5 0 1 1 5 0a2.5 2.5 0 1 1-5 0")
	play       = glyph("M7 4l12 8-12 8z")
	check      = glyph("M5 12l5 5L20 7")
	film       = glyph("M3 5h18v14H3zM7 5v14M17 5v14M3 10h4m10 0h4M3 14h4m10 0h4")
	lock       = glyph("M5 11h14v10H5zM8 11V7a4 4 0 1 1 8 0v4")
	logo, _    = ui.DecodeBitmap(iconPNG)
	moon       = glyph("M20 15A9 9 0 0 1 9 4a9 9 0 1 0 11 11Z")
	sun        = glyph("M7 12a5 5 0 1 0 10 0a5 5 0 1 0-10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5M17.5 17.5L19 19M5 19l1.5-1.5M17.5 6.5L19 5")
)

func text(c *ui.Context, s string, size float32, color ui.Color) ui.Element {
	return ui.Text(c, s).FontSize(size).TextColor(color).SingleLine()
}
func btn(c *ui.Context, key, label string, icon *ui.SVG, primary, disabled bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Height(36).PaddingX(13).Radius(8).Gap(6).Center().Label(label).Disabled(disabled).Cursor(ui.CursorPointer)
	bg, fg := t.Surface, t.Text
	if primary {
		bg, fg = t.Accent, t.AccentText
		if b.Hovered() {
			bg = t.AccentHover
		}
	} else {
		b.Border(1, t.Border)
		if b.Hovered() {
			bg = t.SurfaceHover
			fg = t.Accent
		}
	}
	return b.Background(bg).TextColor(fg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(17)
		}
		if label != "" {
			ui.Text(c, label).FontSize(14).Bold().SingleLine()
		}
	})
}
func mini(c *ui.Context, label string, icon *ui.SVG, disabled bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(label)).Size(30, 30).Radius(6).Center().Cursor(ui.CursorPointer).Label(label).Tooltip(label).Disabled(disabled).TextColor(t.TextMuted)
	if b.Hovered() {
		b.Background(t.SurfaceHover).TextColor(t.Accent)
	}
	return b.Children(func() { ui.Icon(c, icon).FontSize(17) })
}
func size(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	}
	if n < 1<<20 {
		return fmt.Sprintf("%.0f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}
func duration(s float64) string {
	v := int(s + .5)
	if v >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", v/3600, v/60%60, v%60)
	}
	return fmt.Sprintf("%02d:%02d", v/60, v%60)
}

func (a *app) view(c *ui.Context) {
	t := lightTheme
	if a.dark {
		t = darkTheme
	}
	c.SetTheme(t)
	busy := a.cancel != nil
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).Height(72).PaddingX(28).Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Gap(12).Children(func() {
			ui.Image(c, logo).Size(38, 38)
			text(c, "轻帧", 22, t.Text).Bold()
			ui.Box(c).Size(1, 18).Background(t.Border)
			text(c, "视频压缩", 15, t.TextMuted)
			ui.Spacer(c)
			ui.Icon(c, lock).FontSize(15).TextColor(t.TextMuted)
			text(c, "仅在本机处理", 13, t.TextMuted)
			ui.Box(c).Size(1, 18).Background(t.Border)
			label, icon := "暗色模式", moon
			if a.dark {
				label, icon = "亮色模式", sun
			}
			btn(c, "theme", "", icon, false, false).Size(36, 36).Padding(0).Label(label).Tooltip(label).OnClick(a.toggleTheme)
		})
		ui.Row(c).Grow(1).Padding(22, 26).Gap(20).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Background(t.Surface).Border(1, t.Border).Radius(16).Padding(20).Children(func() {
				ui.Row(c).Gap(10).Children(func() {
					text(c, "视频队列", 18, t.Text).Bold()
					text(c, fmt.Sprint(len(a.queue)), 13, t.Accent).Background(t.SurfaceHover).Radius(6).Padding(2, 8).Bold()
					ui.Spacer(c)
					if len(a.queue) > 0 {
						btn(c, "clear", "清空", nil, false, busy).OnClick(func() { a.queue = nil; a.notice = "" })
						btn(c, "more", "添加视频", plus, true, busy).OnClick(func() { a.choose(false) })
					}
				})
				ui.Box(c).Height(18)
				if len(a.queue) == 0 {
					a.empty(c)
				} else {
					ui.Scroll(c.Key("queue")).Grow(1).Gap(12).Children(func() {
						for _, it := range a.queue {
							a.row(c, it)
						}
					})
				}
				a.summary(c)
			})
			a.panel(c)
		})
	})
}

func (a *app) empty(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Background(t.Background).Border(1.5, t.Border).BorderStyle(ui.BorderDashed).Radius(12).Children(func() {
		ui.Image(c, art).Size(220, 143)
		text(c, "拖放视频到这里", 21, t.Text).Bold().Margin(16, 0, 8, 0)
		text(c, "支持 MP4、MKV、MOV、AVI 等格式", 13, t.TextMuted)
		btn(c, "add", "添加视频", plus, true, false).Width(144).Height(42).Margin(24, 0, 0, 0).OnClick(func() { a.choose(false) })
	})
}

func (a *app) row(c *ui.Context, it *item) {
	t := c.Theme()
	busy := a.cancel != nil
	ui.Column(c.Key(it)).Border(1, t.Border).Radius(12).Padding(13).Gap(10).Children(func() {
		ui.Row(c).Gap(14).Children(func() {
			if it.thumb != nil {
				ui.Image(c, it.thumb).Size(112, 63).Radius(7)
			} else {
				ui.Box(c).Size(112, 63).Radius(7).Background(t.SurfaceHover).Center().Children(func() { ui.Icon(c, film).TextColor(t.Accent).FontSize(26) })
			}
			ui.Column(c).Grow(1).Gap(5).Children(func() {
				text(c, filepath.Base(it.path), 15, t.Text).Bold().Tooltip(it.path)
				if it.reading {
					text(c, "正在读取视频…", 13, t.TextMuted)
					return
				}
				if it.src.duration > 0 {
					text(c, fmt.Sprintf("%d × %d   ·   %s   ·   %s   ·   %d 条音轨", it.src.width, it.src.height, duration(it.src.duration), size(it.src.size), it.src.audio), 12, t.TextMuted)
				}
				switch {
				case it.err != nil:
					text(c, strings.Join(strings.Fields(it.err.Error()), " "), 12, t.Danger).Tooltip(it.err.Error())
				case it.active:
					text(c, fmt.Sprintf("正在压缩   %.0f%%", it.progress*100), 13, t.Accent).Bold()
				case it.out.path != "":
					pct := 100 * (1 - float64(it.out.size)/float64(it.src.size))
					label := "减小"
					color := t.Success
					if pct < 0 {
						label = "增大"
						pct = -pct
						color = t.Warning
					}
					encoder := shortCodec(it.out.codec) + " · CPU"
					if it.out.gpu {
						encoder = shortCodec(it.out.codec) + " · NVENC"
					}
					text(c, fmt.Sprintf("已完成   %s   ·   %s %.1f%%   ·   %s", size(it.out.size), label, pct, encoder), 13, color).Bold().Tooltip(it.out.path)
				default:
					text(c, "等待压缩", 12, t.TextMuted)
				}
			})
			if it.out.path != "" {
				mini(c, "显示输出文件", folderIcon, false).OnClick(func() { mygo.Shell.ShowItemInFolder(it.out.path) })
			}
			mini(c, "移出队列", cross, busy).OnClick(func() { a.queue = slices.DeleteFunc(a.queue, func(v *item) bool { return v == it }); a.notice = "" })
		})
		if it.active {
			ui.Progress(c, it.progress).Height(5).Label("压缩进度")
		}
	})
}

func (a *app) summary(c *ui.Context) {
	t := c.Theme()
	var total, finished, output int64
	done := 0
	for _, it := range a.queue {
		total += it.src.size
		if it.out.path != "" {
			done++
			output += it.out.size
			finished += it.src.size
		}
	}
	ui.Row(c).Height(38).Gap(8).Margin(10, 0, 0, 0).Children(func() {
		if a.notice != "" {
			text(c, a.notice, 13, t.TextMuted).Grow(1).Tooltip(a.notice)
			mini(c, "关闭提示", cross, false).OnClick(func() { a.notice = "" })
			return
		}
		if len(a.queue) == 0 {
			ui.Icon(c, film).FontSize(16).TextColor(t.TextMuted)
			text(c, "可一次添加多个视频", 13, t.TextMuted)
			return
		}
		text(c, fmt.Sprintf("共 %d 个视频   ·   %s", len(a.queue), size(total)), 13, t.TextMuted)
		ui.Spacer(c)
		if finished > output {
			text(c, "已节省 "+size(finished-output), 13, t.Success).Bold()
		}
		if done > 0 {
			text(c, fmt.Sprintf("完成 %d/%d", done, len(a.queue)), 13, t.Accent)
		}
	})
}

const (
	tipQuality    = "三档快捷预设分别对应 CRF/CQ 21、26、31。若想进一步平衡画质与体积，可用下方 CRF 微调。"
	tipCRF        = "CRF/CQ 范围 16–45：数值越小画质越高、体积越大；数值越大体积越小。参考：H.264 常用 21–31，H.265 常用 24–33，AV1 常用 28–40。"
	tipCodec      = "H.264 兼容性最佳；H.265 (HEVC) 同画质体积更小，适合现代设备；AV1 压缩率最高，但 CPU 编码较慢（RTX 40 系列及以上支持 AV1 NVENC）。"
	tipResolution = "按比例限制最大高度，不放大低分辨率视频，奇数边长自动向下调整为偶数。"
	tipFrameRate  = "仅限制高于目标值的帧率，不会对低帧率视频补帧；60fps 降至 30fps 可显著减小体积。"
	tipGPU        = "NVIDIA NVENC 硬件编码速度更快，但同数值下体积通常略大于 CPU；失败时自动回退 CPU，AV1 需 RTX 40 系列及以上。"
	tipAudio      = "可关闭以静音。多音轨录屏选“仅主音轨”可省体积；码率：人声推荐 64–96 kbps，常规视频 128 kbps，音乐 192–256 kbps。"
	tipFolder     = "默认保存在原视频旁，文件名为“原名_compressed.mp4”，遇重名自动递增编号，不覆盖原文件。"
)

func hintBadge(c *ui.Context, key, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c.Key(key)).Size(16, 16).Radius(8).Border(1, t.Border).Center().Cursor(ui.CursorPointer).Label("查看说明").Tooltip(tip).TextColor(t.TextMuted)
	if b.Hovered() {
		b.Background(t.SurfaceHover).Border(1, t.Accent).TextColor(t.Accent)
	}
	return b.Children(func() { ui.Text(c, "?").FontSize(10).Bold().SingleLine() })
}

func sectionLabel(c *ui.Context, title, key, tip string) {
	t := c.Theme()
	ui.Row(c).Gap(5).Children(func() {
		text(c, title, 13, t.Text).Bold()
		hintBadge(c, key, tip)
	})
}

func shortCodec(codec string) string {
	switch codec {
	case codecHEVC:
		return "H.265"
	case codecAV1:
		return "AV1"
	default:
		return "H.264"
	}
}

func cpuEncoderLabel(codec string) string {
	switch codec {
	case codecHEVC:
		return "CPU · x265"
	case codecAV1:
		return "CPU · SVT-AV1"
	default:
		return "CPU · x264"
	}
}

func (a *app) crfHint() string {
	switch a.quality {
	case 0:
		return "当前：高清预设（优先保留细节，适合大屏播放）"
	case 1:
		return "当前：均衡预设（兼顾画面细节与文件大小）"
	case 2:
		return "当前：小体积预设（优先减小体积，适合快速分享）"
	}
	v := a.crfInt()
	switch {
	case v <= 20:
		return "当前：自定义高画质（细节更丰富，体积偏大）"
	case v <= 27:
		return "当前：自定义均衡档（兼顾清晰度与体积）"
	default:
		return "当前：自定义高压缩（体积更小，适合传阅）"
	}
}

func (a *app) codecHint() string {
	switch a.codec {
	case codecHEVC:
		return "H.265：同画质体积更小，现代设备通用"
	case codecAV1:
		if !a.detecting && a.anyGPUAvailable() && !a.codecGPUAvailable() {
			return "AV1：体积最小；当前显卡不支持 AV1 NVENC，将用 CPU 编码"
		}
		return "AV1：体积最小，CPU 编码耗时较长"
	default:
		return "H.264：兼容性最好，几乎所有播放器均可播放"
	}
}

func (a *app) panel(c *ui.Context) {
	t := c.Theme()
	busy := a.cancel != nil
	ui.Column(c).Width(356).Background(t.Surface).Radius(16).Border(1, t.Border).Padding(14).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Icon(c, settings).FontSize(18).TextColor(t.Accent)
			text(c, "压缩设置", 17, t.Text).Bold()
		})
		ui.Box(c).Height(1).Background(t.Border).Margin(7, 0, 6, 0)
		ui.Scroll(c.Key("settings")).Grow(1).Gap(4).Children(func() {
			sectionLabel(c, "压缩偏好", "tip-quality", tipQuality)
			ui.Row(c).Gap(6).Children(func() {
				for i, name := range []string{"高清", "均衡", "小体积"} {
					b := ui.ButtonBase(c.Key(i)).Grow(1).Height(28).Radius(7).Center().Label(name).Tooltip(tipQuality).Cursor(ui.CursorPointer).Disabled(busy)
					if a.quality == i {
						b.Border(1, t.Accent).Background(t.SurfaceHover).TextColor(t.Accent)
					} else {
						b.Border(1, t.Border).TextColor(t.TextMuted)
						if b.Hovered() {
							b.Background(t.SurfaceHover)
						}
					}
					b.Children(func() { ui.Text(c, name).FontSize(13).Bold() }).OnClick(func() { a.setPreset(i) })
				}
			})

			ui.Row(c).Gap(5).Children(func() {
				sectionLabel(c, "CRF 微调", "tip-crf", tipCRF)
				ui.Spacer(c)
				stepBtn := func(key, label, sym string, disabled bool, fn func()) {
					b := ui.ButtonBase(c.Key(key)).Size(22, 22).Radius(6).Border(1, t.Border).Center().Label(label).Tooltip(tipCRF).Cursor(ui.CursorPointer).Disabled(disabled).TextColor(t.Text)
					if b.Hovered() {
						b.Background(t.SurfaceHover).Border(1, t.Accent).TextColor(t.Accent)
					}
					b.Children(func() { ui.Text(c, sym).FontSize(13).Bold().SingleLine() }).OnClick(fn)
				}
				stepBtn("crf-dec", "降低 CRF", "−", busy || a.crfInt() <= crfMin, func() { a.adjustCRF(-1) })
				modeTag := "CRF"
				if a.effectiveGPU() {
					modeTag = "CQ"
				}
				text(c, fmt.Sprintf("%s %d", modeTag, a.crfInt()), 12, t.Accent).Background(t.SurfaceHover).Radius(6).Padding(2, 7).Bold().Tooltip(tipCRF)
				stepBtn("crf-inc", "提高 CRF", "+", busy || a.crfInt() >= crfMax, func() { a.adjustCRF(1) })
			})
			ui.StepSlider(c.Key("crf"), &a.crf, crfMin, crfMax, 1).Label("CRF 微调滑块").Tooltip(tipCRF).Disabled(busy)
			a.syncQuality()
			text(c, a.crfHint(), 11, t.TextMuted)

			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					sectionLabel(c, "视频编码", "tip-codec", tipCodec)
					ui.Select(c.Key("codec"), &a.codec, codecs).Label("选择视频编码").Tooltip(tipCodec).Height(29).Radius(7).Disabled(busy)
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					sectionLabel(c, "输出分辨率", "tip-res", tipResolution)
					ui.Select(c.Key("res"), &a.resolution, resolutions).Label("选择分辨率").Tooltip(tipResolution).Height(29).Radius(7).Disabled(busy)
				})
			})
			text(c, a.codecHint(), 11, t.TextMuted)

			ui.Row(c).Gap(8).Children(func() {
				sectionLabel(c, "帧率上限", "tip-fps", tipFrameRate)
				ui.Spacer(c)
				ui.Select(c.Key("fps"), &a.frameRate, frameRates).Label("选择帧率上限").Tooltip(tipFrameRate).Width(148).Height(29).Radius(7).Disabled(busy)
			})

			ui.Row(c).Gap(6).Children(func() {
				sectionLabel(c, "GPU 加速", "tip-gpu", tipGPU)
				status := cpuEncoderLabel(a.codec)
				if a.detecting {
					status = "检测中…"
				} else if a.effectiveGPU() {
					status = "NVIDIA NVENC"
				} else if !a.codecGPUAvailable() {
					if a.anyGPUAvailable() {
						status = "当前编码不支持 NVENC"
					} else {
						status = "NVENC 不可用"
					}
				}
				text(c, status, 11, t.TextMuted)
				ui.Spacer(c)
				gpuOn := a.effectiveGPU()
				ui.Switch(c.Key("gpu"), &gpuOn).Disabled(busy || !a.codecGPUAvailable()).Label("GPU 加速开关").Tooltip(tipGPU)
				if a.codecGPUAvailable() {
					a.gpu = gpuOn
				}
			})

			ui.Row(c).Gap(5).Children(func() {
				ui.ButtonBase(c.Key("audio-title")).Disabled(busy).Cursor(ui.CursorPointer).Children(func() { text(c, "保留音频", 13, t.Text).Bold() }).OnClick(func() { a.audio = !a.audio })
				hintBadge(c, "tip-audio", tipAudio)
				ui.Spacer(c)
				ui.Switch(c.Key("audio"), &a.audio).Disabled(busy).Label("保留音频开关").Tooltip(tipAudio)
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Select(c.Key("audio-track"), &a.audioTrack, audioTrackModes).Label("选择音轨").Tooltip(tipAudio).Grow(1).Height(29).Radius(7).Disabled(busy || !a.audio)
				ui.Select(c.Key("audio-bitrate"), &a.audioBitrate, audioBitrates).Label("选择音频码率").Tooltip(tipAudio).Grow(1).Height(29).Radius(7).Disabled(busy || !a.audio)
			})

			ui.Row(c).Children(func() {
				sectionLabel(c, "保存位置", "tip-folder", tipFolder)
				ui.Spacer(c)
				if a.folder != "" {
					ui.ButtonBase(c.Key("reset")).Disabled(busy).Cursor(ui.CursorPointer).Children(func() { text(c, "恢复默认", 11, t.Accent) }).OnClick(func() { a.folder = "" })
				}
			})
			dir := a.folder
			dirTip := tipFolder
			if dir == "" {
				dir = "与原视频相同"
			} else {
				dirTip = dir
			}
			ui.ButtonBase(c.Key("dir")).Gap(8).Height(32).PaddingX(10).Border(1, t.Border).Radius(7).Cursor(ui.CursorPointer).Disabled(busy).Label("选择输出文件夹").Tooltip(dirTip).Children(func() {
				ui.Icon(c, folderIcon).FontSize(16).TextColor(t.TextMuted)
				text(c, dir, 12, t.Text).Grow(1)
				text(c, "更改", 12, t.Accent)
			}).OnClick(func() { a.choose(true) })
		})

		ui.Box(c).Height(1).Background(t.Border).Margin(6, 0, 6, 0)
		ui.Row(c).Margin(0, 0, 6, 0).Children(func() {
			text(c, "输出格式", 12, t.TextMuted)
			ui.Spacer(c)
			text(c, fmt.Sprintf("MP4  ·  %s", a.codec), 12, t.Text).Bold()
		})
		if busy {
			label := "停止压缩"
			if a.stopping {
				label = "正在停止…"
			}
			btn(c, "stop", label, cross, false, a.stopping).Height(38).TextColor(t.Danger).OnClick(a.stop)
		} else {
			pending, ready, failed := 0, true, false
			for _, it := range a.queue {
				if it.reading {
					ready = false
				}
				if it.src.duration > 0 && it.out.path == "" {
					pending++
					failed = failed || it.err != nil
				}
			}
			label := "开始压缩"
			icon := play
			if !ready {
				label = "正在读取…"
			} else if failed {
				label = "重试压缩"
			} else if pending > 1 {
				label = fmt.Sprintf("开始压缩 (%d)", pending)
			} else if pending == 0 && len(a.queue) > 0 && !slices.ContainsFunc(a.queue, func(it *item) bool { return it.out.path == "" }) {
				label = "压缩完成"
				icon = check
			}
			btn(c, "start", label, icon, true, a.detecting || !ready || pending == 0).Height(38).OnClick(a.start)
		}
	})
}
