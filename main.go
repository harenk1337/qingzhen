package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type item struct {
	path            string
	src             media
	thumb           *ui.Bitmap
	reading, active bool
	progress        float64
	out             result
	err             error
}

type app struct {
	win                              *mygo.Window
	tools                            tools
	queue                            []*item
	quality                          int
	crf                              float64
	codec, resolution, frameRate     string
	audioTrack, audioBitrate, folder string
	audio                            bool
	dark, gpu, detecting             bool
	gpuSupport                       map[string]bool
	themeFile                        string
	cancel                           context.CancelFunc
	closing, stopping                bool
	notice                           string
	ctx                              context.Context
}

var resolutions = []string{"原始分辨率", "最高 1080p", "最高 720p", "最高 480p"}
var extensions = []string{"mp4", "mkv", "mov", "avi", "webm", "m4v", "wmv", "flv", "ts", "mts", "m2ts", "mpg", "mpeg"}

func newApp(ctx context.Context) *app {
	return &app{
		ctx:          ctx,
		quality:      1,
		crf:          float64(presetCRFs[1]),
		codec:        codecH264,
		resolution:   resolutions[0],
		frameRate:    frameRates[0],
		audioTrack:   audioTrackModes[0],
		audioBitrate: "128 kbps",
		audio:        true,
		gpuSupport:   make(map[string]bool),
	}
}

func (a *app) crfInt() int {
	return max(crfMin, min(crfMax, int(math.Round(a.crf))))
}

func (a *app) syncQuality() {
	v := a.crfInt()
	a.crf = float64(v)
	a.quality = slices.Index(presetCRFs, v)
}

func (a *app) setPreset(i int) {
	a.quality = i
	a.crf = float64(presetCRFs[i])
}

func (a *app) adjustCRF(delta int) {
	v := max(crfMin, min(crfMax, a.crfInt()+delta))
	a.crf = float64(v)
	a.syncQuality()
}

func (a *app) codecGPUAvailable() bool {
	return a.gpuSupport[a.codec]
}

func (a *app) anyGPUAvailable() bool {
	for _, ok := range a.gpuSupport {
		if ok {
			return true
		}
	}
	return false
}

func (a *app) effectiveGPU() bool {
	return a.gpu && a.codecGPUAvailable()
}

func main() {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	a := newApp(ctx)
	a.detecting = true
	if dir := portableDataDir(); dir != "" {
		a.themeFile = filepath.Join(dir, "theme")
		a.readTheme()
	} else if config, err := os.UserConfigDir(); err == nil {
		a.themeFile = filepath.Join(config, "QingZhen", "theme")
		a.readTheme()
	}
	mygo.Theme.SetSource(a.appearance())
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "轻帧 · 视频压缩", Width: 1080, Height: 728, MinWidth: 900, MinHeight: 640, Content: ui.View(a.view)})
		if err := a.win.SetIcon(iconPNG); err != nil {
			log.Print(err)
		}
		go func() {
			if _, err := a.tools.binary(); err != nil {
				a.win.Update(func() {
					a.detecting = false
					a.notice = fmt.Sprintf("内置 FFmpeg 初始化失败：%v", err)
				})
				return
			}
			support := make(map[string]bool, len(codecs))
			for _, c := range codecs {
				support[c] = a.tools.supportsNVENC(ctx, c)
			}
			a.win.Update(func() {
				a.gpuSupport = support
				a.gpu = support[a.codec]
				a.detecting = false
			})
		}()
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) { a.add(e.Paths); a.win.Invalidate() })
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.cancel != nil {
				e.PreventDefault()
				a.closing = true
				a.stop()
				return
			}
			stop()
		})
		a.add(os.Args[1:])
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) choose(folder bool) {
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: "添加视频", Multiple: true, Filters: []mygo.FileFilter{{Name: "视频文件", Extensions: extensions}}}
	if folder {
		opts = mygo.OpenDialogOptions{Parent: a.win, Title: "选择输出文件夹", DefaultPath: a.folder, Directory: true, CreateDirectories: true}
	}
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		a.win.Update(func() {
			if err != nil {
				a.notice = err.Error()
				return
			}
			if len(paths) == 0 || a.cancel != nil {
				return
			}
			if folder {
				a.folder = paths[0]
			} else {
				a.add(paths)
			}
		})
	}()
}

func (a *app) add(paths []string) {
	if a.cancel != nil || len(paths) == 0 {
		return
	}
	a.notice = ""
	var added []*item
	for _, p := range paths {
		path, err := filepath.Abs(p)
		if err != nil || !slices.Contains(extensions, strings.TrimPrefix(strings.ToLower(filepath.Ext(p)), ".")) {
			a.notice = "已跳过不支持的文件，请选择视频"
			continue
		}
		if slices.ContainsFunc(a.queue, func(it *item) bool { return strings.EqualFold(it.path, path) }) {
			a.notice = "已跳过重复的视频"
			continue
		}
		it := &item{path: path, reading: true}
		a.queue = append(a.queue, it)
		added = append(added, it)
	}
	go func() {
		for _, it := range added {
			if a.ctx.Err() != nil {
				return
			}
			src, err := a.tools.probe(a.ctx, it.path)
			var thumb *ui.Bitmap
			if err == nil {
				thumb, _ = ui.DecodeBitmap(a.tools.thumbnail(a.ctx, it.path, src))
			}
			a.win.Update(func() { it.src, it.thumb, it.err, it.reading = src, thumb, err, false })
		}
	}()
}

func (a *app) stop() { a.stopping = true; a.cancel() }

func (a *app) start() {
	if a.cancel != nil || a.detecting {
		return
	}
	var pending []*item
	for _, it := range a.queue {
		if it.reading {
			return
		}
		if it.src.duration > 0 && it.out.path == "" {
			pending = append(pending, it)
		}
	}
	if len(pending) == 0 {
		return
	}
	opt := options{
		codec:        a.codec,
		gpu:          a.effectiveGPU(),
		folder:       a.folder,
		crf:          a.crfInt(),
		height:       []int{0, 1080, 720, 480}[slices.Index(resolutions, a.resolution)],
		fps:          []int{0, 60, 30, 24}[slices.Index(frameRates, a.frameRate)],
		mute:         !a.audio,
		primaryAudio: a.audioTrack == audioTrackModes[1],
		audioBitrate: []int{64, 96, 128, 192, 256}[slices.Index(audioBitrates, a.audioBitrate)],
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.notice = ""
	go func() {
		defer cancel()
		for _, it := range pending {
			if ctx.Err() != nil {
				break
			}
			a.win.Update(func() { it.active = true; it.err = nil; it.progress = 0 })
			out, err := a.tools.compress(ctx, it.path, it.src, opt, func(p float64) { a.win.Update(func() { it.progress = p }) })
			if err != nil && ctx.Err() != nil {
				err = nil
			}
			fallback := opt.gpu && err == nil && out.path != "" && !out.gpu
			if fallback {
				opt.gpu = false
			}
			a.win.Update(func() {
				it.active = false
				it.progress = 0
				it.out = out
				it.err = err
				if fallback {
					a.gpu = false
					a.notice = "GPU 编码失败，已改用 CPU 完成压缩"
				}
			})
		}
		stopped := ctx.Err() != nil
		a.win.Update(func() {
			a.cancel = nil
			a.stopping = false
			if a.closing {
				a.win.Close()
			} else if stopped {
				a.notice = "压缩已停止，已完成的文件已保留"
			}
		})
	}()
}
