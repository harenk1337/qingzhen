package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNativeView(t *testing.T) {
	a := newApp(context.Background())
	v := ui.NewTester(a.view, 884, 600)
	for _, s := range []string{"添加视频", "开始压缩", "输出格式", "保存位置"} {
		r, ok := v.Find(s)
		if !ok || r.H < 10 || r.Y+r.H > 600 {
			t.Fatalf("%s clipped: %+v", s, r)
		}
	}
	for _, s := range []string{"小体积", "选择分辨率", "最高 720p", "保留音频"} {
		if err := v.Click(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if a.quality != 2 || a.crfInt() != 31 || a.resolution != "最高 720p" || a.audio {
		t.Fatalf("settings: %d %d %s %t", a.quality, a.crfInt(), a.resolution, a.audio)
	}
}

func TestQueue(t *testing.T) {
	a := newApp(context.Background())
	a.queue = []*item{{path: "a.mkv", src: media{duration: 120}}, {path: "b.mp4", src: media{duration: 60}}}
	v := ui.NewTester(a.view, 1040, 688)
	if !v.HasText("开始压缩 (2)") {
		t.Fatal(v.Texts())
	}
	if err := v.Click("移出队列"); err != nil || len(a.queue) != 1 {
		t.Fatal(err, len(a.queue))
	}
	if err := v.Click("清空"); err != nil || !v.HasText("拖放视频到这里") {
		t.Fatal(err, v.Texts())
	}
}

func TestThemeAndGPU(t *testing.T) {
	a := newApp(context.Background())
	a.themeFile = filepath.Join(t.TempDir(), "prefs", "theme")
	a.gpuSupport[codecH264] = true
	a.queue = []*item{{path: "video.mkv", src: media{duration: 5}}}
	v := ui.NewTester(a.view, 884, 600)
	for _, s := range []string{"GPU 加速开关", "暗色模式"} {
		if err := v.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	if !a.dark || !a.gpu || !v.HasText("NVIDIA NVENC") || !v.HasText("video.mkv") {
		t.Fatal(v.Texts())
	}
	restored := newApp(context.Background())
	restored.themeFile = a.themeFile
	restored.readTheme()
	if !restored.dark {
		t.Fatal("dark theme was not saved")
	}
	for _, s := range []string{"亮色模式", "GPU 加速开关"} {
		if err := v.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	restored.readTheme()
	if restored.dark || a.dark || a.gpu || !v.HasText("CPU · x264") {
		t.Fatal(v.Texts())
	}
}

func TestAdvancedControls(t *testing.T) {
	a := newApp(context.Background())
	a.gpuSupport = map[string]bool{
		codecH264: true,
		codecHEVC: true,
		codecAV1:  false,
	}
	a.gpu = true
	v := ui.NewTester(a.view, 1080, 728)

	if err := v.Click("提高 CRF"); err != nil {
		t.Fatal(err)
	}
	if a.crfInt() != 27 || a.quality != -1 {
		t.Fatalf("expected CRF 27 custom, got %d %d", a.crfInt(), a.quality)
	}
	if err := v.Click("降低 CRF"); err != nil {
		t.Fatal(err)
	}
	if a.crfInt() != 26 || a.quality != 1 {
		t.Fatalf("expected CRF 26 preset 1, got %d %d", a.crfInt(), a.quality)
	}
	if err := v.Click("高清"); err != nil {
		t.Fatal(err)
	}
	if a.crfInt() != 21 || a.quality != 0 {
		t.Fatalf("expected CRF 21 preset 0, got %d %d", a.crfInt(), a.quality)
	}

	for _, click := range []string{"选择视频编码", codecHEVC} {
		if err := v.Click(click); err != nil {
			t.Fatalf("%s: %v", click, err)
		}
	}
	if a.codec != codecHEVC || !a.effectiveGPU() || !v.HasText("MP4  ·  H.265 (HEVC)") {
		t.Fatalf("HEVC state: %s %t %v", a.codec, a.effectiveGPU(), v.Texts())
	}

	for _, click := range []string{"选择视频编码", codecAV1} {
		if err := v.Click(click); err != nil {
			t.Fatalf("%s: %v", click, err)
		}
	}
	if a.codec != codecAV1 || a.effectiveGPU() || !v.HasText("当前编码不支持 NVENC") || !v.HasText("MP4  ·  AV1") {
		t.Fatalf("AV1 state: %s %t %v", a.codec, a.effectiveGPU(), v.Texts())
	}

	for _, click := range []string{"选择视频编码", codecH264} {
		if err := v.Click(click); err != nil {
			t.Fatalf("%s: %v", click, err)
		}
	}
	if a.codec != codecH264 || !a.effectiveGPU() {
		t.Fatalf("H.264 restore GPU pref: %s %t", a.codec, a.effectiveGPU())
	}

	for _, click := range []string{"选择帧率上限", "最高 30 fps", "选择音轨", "仅主音轨", "选择音频码率", "96 kbps"} {
		if err := v.Click(click); err != nil {
			t.Fatalf("%s: %v", click, err)
		}
	}
	if a.frameRate != "最高 30 fps" || a.audioTrack != "仅主音轨" || a.audioBitrate != "96 kbps" {
		t.Fatalf("advanced selections: %s %s %s", a.frameRate, a.audioTrack, a.audioBitrate)
	}
}
