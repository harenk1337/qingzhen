package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPublishCollision(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"样片_compressed.mp4", "样片_compressed_2.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	tmp := filepath.Join(dir, "tmp.mp4")
	if err := os.WriteFile(tmp, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := publish(tmp, dir, "样片.mkv")
	if err != nil || filepath.Base(got) != "样片_compressed_3.mp4" {
		t.Fatal(got, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "样片_compressed.mp4"))
	if err != nil || string(b) != "original" {
		t.Fatal("overwritten", err)
	}
}

func TestDemo(t *testing.T) { testDemo(t, false) }

func TestNVENC(t *testing.T) {
	if os.Getenv("TEST_NVENC") != "1" {
		t.Skip("set TEST_NVENC=1 to require NVIDIA hardware")
	}
	testDemo(t, true)

	ctx := context.Background()
	var tools tools
	ffmpeg, err := tools.binary()
	if err != nil {
		t.Fatal(err)
	}
	if !tools.supportsNVENC(ctx, codecHEVC) {
		t.Fatal("HEVC NVENC unavailable")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "src.mp4")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=s=320x180:d=1", "-c:v", "libx264", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	src, err := tools.probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools.compress(ctx, path, src, options{codec: codecHEVC, gpu: true, crf: 26}, func(float64) {})
	if err != nil || !out.gpu || out.codec != codecHEVC {
		t.Fatalf("HEVC NVENC compress: %+v %v", out, err)
	}
	codec, err := probeVideoEncoder(ctx, ffmpeg, out.path)
	if err != nil || !strings.Contains(codec, "hevc_nvenc") {
		t.Fatalf("expected hevc_nvenc, got %q (%v)", codec, err)
	}
}

func testDemo(t *testing.T, gpu bool) {
	if !gpu && os.Getenv("TEST_DEMOS") != "1" {
		t.Skip("set TEST_DEMOS=1 to encode both local samples")
	}
	var tools tools
	ffmpeg, err := tools.binary()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if gpu && !tools.supportsNVENC(ctx, codecH264) {
		t.Fatal("NVENC unavailable")
	}
	dir := t.TempDir()
	for _, name := range []string{"demo1.mkv", "demo2.mkv"} {
		path, _ := filepath.Abs(filepath.Join("video-demo", name))
		src, err := tools.probe(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		if len(tools.thumbnail(ctx, path, src)) == 0 {
			t.Fatal("no thumbnail")
		}
		cancelCtx, cancel := context.WithCancel(ctx)
		_, err = tools.compress(cancelCtx, path, src, options{folder: dir, crf: 26, gpu: gpu}, func(float64) { cancel() })
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel: %v", err)
		}
		if tmp, _ := filepath.Glob(filepath.Join(dir, ".mygo-*")); len(tmp) != 0 {
			t.Fatal(tmp)
		}
		var last float64
		out, err := tools.compress(ctx, path, src, options{folder: dir, crf: 26, gpu: gpu}, func(p float64) { last = p })
		if err != nil {
			t.Fatal(err)
		}
		if out.gpu != gpu || out.size >= src.size || last < .9 {
			t.Fatal(name, out, last)
		}
		dest, err := tools.probe(ctx, out.path)
		if err != nil || dest.width != src.width || dest.height != src.height {
			t.Fatal(dest, err)
		}
		codec, err := probeVideoEncoder(ctx, ffmpeg, out.path)
		if err != nil || (gpu && !strings.Contains(codec, "h264_nvenc")) {
			t.Fatalf("encoder: %s %v", codec, err)
		}
		t.Logf("%s: %s %+v -> %+v", name, codec, src, dest)
		if b, err := command(ctx, ffmpeg, "-v", "error", "-xerror", "-i", out.path, "-map", "0:v", "-map", "0:a?", "-f", "null", "-").CombinedOutput(); err != nil {
			t.Fatalf("decode: %s %v", b, err)
		}
	}
}

func TestMuteScale(t *testing.T) {
	if os.Getenv("TEST_DEMOS") != "1" {
		t.Skip("set TEST_DEMOS=1 to test the local sample")
	}
	var tools tools
	ffmpeg, err := tools.binary()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "测试 视频.mkv")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-i", "video-demo/demo1.mkv", "-t", "3", "-map", "0", "-c", "copy", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	src, err := tools.probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools.compress(ctx, path, src, options{mute: true, height: 720, crf: 31}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	dest, err := tools.probe(ctx, out.path)
	if err != nil || dest.height != 720 || dest.width != 1280 || dest.audio != 0 {
		t.Fatal(err, dest)
	}
}

func TestNVENCFallback(t *testing.T) {
	if os.Getenv("TEST_NVENC") != "1" {
		t.Skip("set TEST_NVENC=1 to test hardware fallback")
	}
	ctx := context.Background()
	var tools tools
	ffmpeg, err := tools.binary()
	if err != nil {
		t.Fatal(err)
	}
	// Tiny frames are below the minimum dimensions supported by NVENC on RTX 2070.
	path := filepath.Join(t.TempDir(), "tiny.mp4")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=s=16x16:d=1", "-c:v", "libx264", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	src, err := tools.probe(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tools.compress(ctx, path, src, options{gpu: true, crf: 26}, func(float64) {})
	if err != nil || out.gpu || out.path == "" {
		t.Fatalf("CPU fallback: %+v %v", out, err)
	}
}

func probeVideoEncoder(ctx context.Context, ffmpeg, path string) (string, error) {
	raw, err := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "info", "-i", path).CombinedOutput()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return "", err
	}
	inVideo := false
	for _, rawLine := range strings.Split(string(raw), "\n") {
		line := strings.TrimSuffix(rawLine, "\r")
		if strings.HasPrefix(line, "  Stream #0:0") && strings.Contains(line, ": Video: ") {
			inVideo = true
			continue
		}
		if inVideo {
			if strings.HasPrefix(line, "  Stream #") || strings.HasPrefix(line, "At least one output file") {
				break
			}
			if _, val, ok := strings.Cut(strings.TrimSpace(line), "encoder"); ok {
				if _, enc, ok := strings.Cut(val, ":"); ok {
					return strings.TrimSpace(enc), nil
				}
			}
		}
	}
	return "", errors.New("video encoder metadata not found")
}

func TestParseProbe(t *testing.T) {
	t.Run("MP4HexFourccAndCodedSize", func(t *testing.T) {
		out := strings.Join([]string{
			"Input #0, mov,mp4,m4a,3gp,3g2,mj2, from 'clip.mp4':",
			"  Duration: 00:02:20.07, start: 0.000000, bitrate: 490 kb/s",
			"  Stream #0:0[0x1](und): Video: h264 (High) (avc1 / 0x31637661), yuv420p(tv, bt709, progressive), 1920x1080 (1920x1088) [SAR 1:1 DAR 16:9], 459 kb/s, 60 fps",
			"  Stream #0:1[0x2](und): Audio: aac (LC) (mp4a / 0x6134706D), 48000 Hz, stereo, fltp, 128 kb/s",
			"  Stream #0:2[0x3](und): Audio: aac (LC) (mp4a / 0x6134706D), 48000 Hz, stereo, fltp, 128 kb/s",
			"At least one output file must be specified",
		}, "\r\n")
		m, err := parseProbe(out, 12345)
		if err != nil {
			t.Fatal(err)
		}
		if m.width != 1920 || m.height != 1080 || m.audio != 2 || m.size != 12345 || m.duration < 140.06 || m.duration > 140.08 {
			t.Fatalf("unexpected media: %+v", m)
		}
	})

	t.Run("AttachedPicSkippedAndLongDuration", func(t *testing.T) {
		out := strings.Join([]string{
			"Input #0, matroska,webm, from 'movie.mkv':",
			"  Duration: 102:03:04.56, start: 0.000000, bitrate: 5000 kb/s",
			"  Stream #0:0: Video: mjpeg (Baseline), yuvj444p(pc, bt470bg/unknown/unknown), 600x900, 90k tbr (attached pic)",
			"  Stream #0:1: Video: hevc (Main), yuv420p(tv, bt709), 3840x2160 [SAR 1:1 DAR 16:9], 24 fps",
			"  Stream #0:2: Audio: opus, 48000 Hz, stereo, fltp",
		}, "\n")
		m, err := parseProbe(out, 999)
		if err != nil {
			t.Fatal(err)
		}
		wantDur := 102*3600 + 3*60 + 4.56
		if m.width != 3840 || m.height != 2160 || m.audio != 1 || m.duration < wantDur-0.01 || m.duration > wantDur+0.01 {
			t.Fatalf("unexpected media: %+v", m)
		}
	})

	t.Run("MPEGTSDeduplicatesStreams", func(t *testing.T) {
		out := strings.Join([]string{
			"Input #0, mpegts, from 'ts.ts':",
			"  Duration: 00:00:10.50, start: 1.400000, bitrate: 1000 kb/s",
			"  Program 1",
			"    Stream #0:0[0x100]: Video: h264 (High), yuv420p(progressive), 1280x720, 30 fps",
			"    Stream #0:1[0x101]: Audio: aac (LC), 48000 Hz, stereo, fltp",
			"  Program 2",
			"    Stream #0:0[0x100]: Video: h264 (High), yuv420p(progressive), 1280x720, 30 fps",
			"    Stream #0:1[0x101]: Audio: aac (LC), 48000 Hz, stereo, fltp",
		}, "\n")
		m, err := parseProbe(out, 500)
		if err != nil {
			t.Fatal(err)
		}
		if m.width != 1280 || m.height != 720 || m.audio != 1 {
			t.Fatalf("unexpected media: %+v", m)
		}
	})

	t.Run("InvalidInputs", func(t *testing.T) {
		cases := []struct {
			name string
			out  string
		}{
			{"NonMedia", "Error opening input file bad.txt.\nInvalid data found when processing input\n"},
			{"AudioOnly", "Input #0, mp3, from 'a.mp3':\n  Duration: 00:03:00.00\n  Stream #0:0: Audio: mp3, 44100 Hz, stereo\n"},
			{"DurationNA", "Input #0, mpegts, from 'live.ts':\n  Duration: N/A\n  Stream #0:0: Video: h264, yuv420p, 1280x720\n"},
		}
		for _, tc := range cases {
			if _, err := parseProbe(tc.out, 100); err == nil {
				t.Fatalf("%s: expected error", tc.name)
			}
		}
	})
}

func makeFakeGzip(t *testing.T, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractFFmpeg(t *testing.T) {
	payloadContent := []byte("fake-ffmpeg-binary-payload-for-tests")
	payload := makeFakeGzip(t, payloadContent)
	sum := sha256.Sum256(payload)
	tag := "ffmpeg-" + hex.EncodeToString(sum[:8])

	cacheRoot := t.TempDir()
	staleDir := filepath.Join(cacheRoot, "QingZhen", "ffmpeg-deadbeefdeadbeef")
	if err := os.MkdirAll(staleDir, 0700); err != nil {
		t.Fatal(err)
	}

	target, err := extractFFmpeg(cacheRoot, payload)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(filepath.Dir(target)) != tag {
		t.Fatalf("unexpected tag dir: %s", target)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, payloadContent) {
		t.Fatalf("extracted content mismatch: %v", err)
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("stale dir not cleaned up: %v", err)
	}

	// Cache hit preserves mtime.
	fixedTime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(target, fixedTime, fixedTime); err != nil {
		t.Fatal(err)
	}
	target2, err := extractFFmpeg(cacheRoot, payload)
	if err != nil || target2 != target {
		t.Fatalf("cache hit failed: %s %v", target2, err)
	}
	info, err := os.Stat(target)
	if err != nil || !info.ModTime().Equal(fixedTime) {
		t.Fatalf("cache hit rewrote file: %v", info.ModTime())
	}

	// Corrupted/truncated file is re-extracted.
	if err := os.WriteFile(target, []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := extractFFmpeg(cacheRoot, payload); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(target)
	if err != nil || !bytes.Equal(got, payloadContent) {
		t.Fatalf("corrupted file not recovered: %v", err)
	}

	// Concurrent extraction into a fresh root succeeds cleanly.
	concurrentRoot := t.TempDir()
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := extractFFmpeg(concurrentRoot, payload)
			if err != nil {
				errs <- err
				return
			}
			b, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(b, payloadContent) {
				errs <- errors.New("concurrent content mismatch")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestEmbeddedFFmpegRuns(t *testing.T) {
	path, err := ensureEmbeddedFFmpeg()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "-version")
	cmd.Env = []string{"PATH="}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("embedded ffmpeg -version failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "ffmpeg version") {
		t.Fatalf("unexpected -version output: %s", out)
	}
}

func TestVideoArgs(t *testing.T) {
	cases := []struct {
		name  string
		codec string
		gpu   bool
		crf   int
		want  []string
	}{
		{"H264_CPU", codecH264, false, 26, []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "26"}},
		{"H264_GPU", codecH264, true, 26, []string{"-c:v", "h264_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", "26", "-b:v", "0"}},
		{"HEVC_CPU", codecHEVC, false, 28, []string{"-c:v", "libx265", "-preset", "fast", "-crf", "28", "-x265-params", "log-level=error", "-tag:v", "hvc1"}},
		{"HEVC_GPU", codecHEVC, true, 28, []string{"-c:v", "hevc_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", "28", "-b:v", "0", "-tag:v", "hvc1"}},
		{"AV1_CPU", codecAV1, false, 34, []string{"-c:v", "libsvtav1", "-preset", "6", "-crf", "34"}},
		{"AV1_GPU", codecAV1, true, 34, []string{"-c:v", "av1_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", "34", "-b:v", "0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := videoArgs(tc.codec, tc.gpu, tc.crf)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCodecFPSAndAudioOptions(t *testing.T) {
	var tools tools
	ffmpeg, err := tools.binary()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := t.TempDir()

	// 1. 60fps + 2 audio tracks -> H.265, fpsmax 30, primaryAudio=true, 96k
	src60 := filepath.Join(dir, "src60.mkv")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=s=320x180:r=60:d=1",
		"-f", "lavfi", "-i", "sine=f=440:d=1",
		"-f", "lavfi", "-i", "sine=f=880:d=1",
		"-map", "0:v", "-map", "1:a", "-map", "2:a",
		"-c:v", "libx264", "-c:a", "aac", src60).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	m60, err := tools.probe(ctx, src60)
	if err != nil {
		t.Fatal(err)
	}
	if m60.audio != 2 {
		t.Fatalf("expected 2 audio tracks, got %d", m60.audio)
	}

	outHEVC, err := tools.compress(ctx, src60, m60, options{
		codec:        codecHEVC,
		folder:       dir,
		crf:          28,
		fps:          30,
		primaryAudio: true,
		audioBitrate: 96,
	}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	destHEVC, err := tools.probe(ctx, outHEVC.path)
	if err != nil || destHEVC.audio != 1 {
		t.Fatalf("expected 1 audio track, got %+v %v", destHEVC, err)
	}
	infoHEVC, _ := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "info", "-i", outHEVC.path).CombinedOutput()
	if !strings.Contains(string(infoHEVC), "hevc") || !strings.Contains(string(infoHEVC), "30 fps") {
		t.Fatalf("expected hevc and 30 fps in %s", infoHEVC)
	}
	if b, err := command(ctx, ffmpeg, "-v", "error", "-xerror", "-i", outHEVC.path, "-map", "0:v", "-map", "0:a?", "-f", "null", "-").CombinedOutput(); err != nil {
		t.Fatalf("decode hevc: %s %v", b, err)
	}

	// 2. 24fps + fpsmax 30 -> stays 24fps (no upsampling)
	src24 := filepath.Join(dir, "src24.mp4")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=s=320x180:r=24:d=1",
		"-c:v", "libx264", src24).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	m24, err := tools.probe(ctx, src24)
	if err != nil {
		t.Fatal(err)
	}
	out24, err := tools.compress(ctx, src24, m24, options{
		codec:  codecH264,
		folder: dir,
		crf:    26,
		fps:    30,
		mute:   true,
	}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	info24, _ := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "info", "-i", out24.path).CombinedOutput()
	if !strings.Contains(string(info24), "24 fps") {
		t.Fatalf("expected 24 fps preserved, got %s", info24)
	}

	// 3. AV1 CPU encode (tiny 160x120 0.5s clip)
	srcAV1 := filepath.Join(dir, "src_av1.mp4")
	if b, err := command(ctx, ffmpeg, "-v", "error", "-y",
		"-f", "lavfi", "-i", "color=s=160x120:r=24:d=0.5",
		"-c:v", "libx264", srcAV1).CombinedOutput(); err != nil {
		t.Fatal(err, string(b))
	}
	mAV1, err := tools.probe(ctx, srcAV1)
	if err != nil {
		t.Fatal(err)
	}
	outAV1, err := tools.compress(ctx, srcAV1, mAV1, options{
		codec:  codecAV1,
		folder: dir,
		crf:    36,
		mute:   true,
	}, func(float64) {})
	if err != nil {
		t.Fatal(err)
	}
	infoAV1, _ := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "info", "-i", outAV1.path).CombinedOutput()
	if !strings.Contains(string(infoAV1), "av1") {
		t.Fatalf("expected av1 in %s", infoAV1)
	}
	if b, err := command(ctx, ffmpeg, "-v", "error", "-xerror", "-i", outAV1.path, "-map", "0:v", "-f", "null", "-").CombinedOutput(); err != nil {
		t.Fatalf("decode av1: %s %v", b, err)
	}
}

func TestPortableDataDir(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "QingZhen.exe")

	if got := portableDataDirFor(exe); got != "" {
		t.Fatalf("without data dir: got %q, want empty", got)
	}

	dataPath := filepath.Join(root, "data")
	if err := os.WriteFile(dataPath, []byte("not a dir"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := portableDataDirFor(exe); got != "" {
		t.Fatalf("file named data: got %q, want empty", got)
	}
	if err := os.Remove(dataPath); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(dataPath, 0700); err != nil {
		t.Fatal(err)
	}
	if got := portableDataDirFor(exe); got != dataPath {
		t.Fatalf("with data dir: got %q, want %q", got, dataPath)
	}

	macExe := filepath.Join(root, "QingZhen.app", "Contents", "MacOS", "QingZhen")
	if err := os.MkdirAll(filepath.Dir(macExe), 0700); err != nil {
		t.Fatal(err)
	}
	if got := portableDataDirFor(macExe); got != dataPath {
		t.Fatalf("macOS bundle sibling data dir: got %q, want %q", got, dataPath)
	}
}

func TestExtractFFmpegInDir(t *testing.T) {
	payloadContent := []byte("portable-ffmpeg-payload")
	payload := makeFakeGzip(t, payloadContent)
	sum := sha256.Sum256(payload)
	tag := "ffmpeg-" + hex.EncodeToString(sum[:8])

	dataDir := filepath.Join(t.TempDir(), "data")
	staleDir := filepath.Join(dataDir, "ffmpeg-0123456789abcdef")
	if err := os.MkdirAll(staleDir, 0700); err != nil {
		t.Fatal(err)
	}

	target, err := extractFFmpegInDir(dataDir, payload)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dataDir, tag, ffmpegBinaryName)
	if target != want {
		t.Fatalf("target path mismatch: got %q, want %q", target, want)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, payloadContent) {
		t.Fatalf("content mismatch: %v", err)
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("stale dir not cleaned up: %v", err)
	}
}
