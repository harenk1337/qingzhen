package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type tools struct{ ffmpeg string }

func (t tools) binary() (string, error) {
	if t.ffmpeg != "" {
		return t.ffmpeg, nil
	}
	return ensureEmbeddedFFmpeg()
}

func command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

type media struct {
	width, height, audio int
	size                 int64
	duration             float64
}

const (
	codecH264 = "H.264"
	codecHEVC = "H.265 (HEVC)"
	codecAV1  = "AV1"

	crfMin = 16
	crfMax = 45
)

var (
	codecs          = []string{codecH264, codecHEVC, codecAV1}
	frameRates      = []string{"原始帧率", "最高 60 fps", "最高 30 fps", "最高 24 fps"}
	audioTrackModes = []string{"全部音轨", "仅主音轨"}
	audioBitrates   = []string{"64 kbps", "96 kbps", "128 kbps", "192 kbps", "256 kbps"}
	presetCRFs      = []int{21, 26, 31}
)

type options struct {
	codec        string
	folder       string
	crf          int
	height       int
	fps          int
	mute         bool
	primaryAudio bool
	audioBitrate int
	gpu          bool
}

var (
	durationRe   = regexp.MustCompile(`^  Duration: (\d+):(\d{2}):(\d{2}(?:\.\d+)?)`)
	streamRe     = regexp.MustCompile(`^ {2,4}Stream #0:(\d+)`)
	dimensionsRe = regexp.MustCompile(`^([1-9]\d*)x([1-9]\d*)(?:$|[\s\[(])`)
)

func (t tools) probe(ctx context.Context, path string) (media, error) {
	info, err := os.Stat(path)
	if err != nil {
		return media{}, err
	}
	if !info.Mode().IsRegular() {
		return media{}, errors.New("请选择视频文件")
	}
	ffmpeg, err := t.binary()
	if err != nil {
		return media{}, fmt.Errorf("无法准备内置 FFmpeg：%w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	raw, err := command(ctx, ffmpeg, "-hide_banner", "-nostdin", "-v", "info", "-i", path).CombinedOutput()
	if ctx.Err() != nil {
		return media{}, ctx.Err()
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return media{}, fmt.Errorf("无法启动内置 FFmpeg：%w", err)
	}
	return parseProbe(string(raw), info.Size())
}

func parseProbe(output string, fileSize int64) (media, error) {
	m := media{size: fileSize}
	seenInput := false
	seenStreams := make(map[string]bool)

	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSuffix(rawLine, "\r")
		if !seenInput {
			if strings.HasPrefix(line, "Input #0,") {
				seenInput = true
			}
			continue
		}
		if strings.HasPrefix(line, "Output #") || strings.HasPrefix(line, "At least one output file") {
			break
		}
		if m.duration == 0 {
			if match := durationRe.FindStringSubmatch(line); match != nil {
				h, _ := strconv.ParseFloat(match[1], 64)
				min, _ := strconv.ParseFloat(match[2], 64)
				sec, _ := strconv.ParseFloat(match[3], 64)
				m.duration = h*3600 + min*60 + sec
			}
		}
		if match := streamRe.FindStringSubmatch(line); match != nil {
			idx := match[1]
			if seenStreams[idx] {
				continue
			}
			seenStreams[idx] = true
			if _, rest, ok := strings.Cut(line, ": Video: "); ok {
				if strings.Contains(line, "(attached pic)") {
					continue
				}
				if m.width == 0 {
					if w, h := parseDimensions(rest); w > 0 && h > 0 {
						m.width, m.height = w, h
					}
				}
			} else if strings.Contains(line, ": Audio: ") {
				m.audio++
			}
		}
	}

	if !seenInput {
		return media{}, errors.New("无法读取视频，请检查文件")
	}
	if m.width <= 0 || m.height <= 0 || m.duration <= 0 || math.IsInf(m.duration, 0) || math.IsNaN(m.duration) {
		return media{}, errors.New("未找到有效视频或时长")
	}
	return m, nil
}

func parseDimensions(rest string) (int, int) {
	depth := 0
	start := 0
	for i := 0; i <= len(rest); i++ {
		if i < len(rest) {
			switch rest[i] {
			case '(':
				depth++
				continue
			case ')':
				if depth > 0 {
					depth--
				}
				continue
			case ',':
				if depth != 0 {
					continue
				}
			default:
				continue
			}
		}
		field := strings.TrimSpace(rest[start:i])
		if match := dimensionsRe.FindStringSubmatch(field); match != nil {
			w, errW := strconv.Atoi(match[1])
			h, errH := strconv.Atoi(match[2])
			if errW == nil && errH == nil {
				return w, h
			}
		}
		start = i + 1
	}
	return 0, 0
}

func (t tools) thumbnail(ctx context.Context, path string, m media) []byte {
	ffmpeg, err := t.binary()
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	b, _ := command(ctx, ffmpeg, "-v", "error", "-nostdin", "-ss", fmt.Sprintf("%.3f", min(3, m.duration/5)), "-i", path, "-map", "0:V:0", "-frames:v", "1", "-vf", "scale=256:144:force_original_aspect_ratio=increase,crop=256:144", "-c:v", "mjpeg", "-f", "image2pipe", "pipe:1").Output()
	return b
}

// MoveFile refuses an existing destination even if another instance just created it.
func publish(tmp, dir, source string) (string, error) {
	base := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source)) + "_compressed"
	from, err := syscall.UTF16PtrFromString(tmp)
	if err != nil {
		return "", err
	}
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name += fmt.Sprintf("_%d", i)
		}
		path := filepath.Join(dir, name+".mp4")
		to, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return "", err
		}
		err = syscall.MoveFile(from, to)
		if err == nil {
			return path, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
}

func normalizeCodec(codec string) string {
	switch codec {
	case codecHEVC, codecAV1:
		return codec
	default:
		return codecH264
	}
}

func videoArgs(codec string, gpu bool, quality int) []string {
	q := strconv.Itoa(quality)
	switch normalizeCodec(codec) {
	case codecHEVC:
		if gpu {
			return []string{"-c:v", "hevc_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", q, "-b:v", "0", "-tag:v", "hvc1"}
		}
		return []string{"-c:v", "libx265", "-preset", "fast", "-crf", q, "-x265-params", "log-level=error", "-tag:v", "hvc1"}
	case codecAV1:
		if gpu {
			return []string{"-c:v", "av1_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", q, "-b:v", "0"}
		}
		return []string{"-c:v", "libsvtav1", "-preset", "6", "-crf", q}
	default:
		if gpu {
			return []string{"-c:v", "h264_nvenc", "-preset", "p3", "-rc", "vbr", "-cq", q, "-b:v", "0"}
		}
		return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", q}
	}
}

// An encoder listed by FFmpeg may lack a compatible device or driver.
func (t tools) supportsNVENC(ctx context.Context, codec string) bool {
	ffmpeg, err := t.binary()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	args := []string{"-v", "error", "-nostdin", "-f", "lavfi", "-i", "color=s=640x360", "-frames:v", "2"}
	args = append(args, videoArgs(codec, true, 26)...)
	return command(ctx, ffmpeg, append(args, "-pix_fmt", "yuv420p", "-f", "null", "-")...).Run() == nil
}

type result struct {
	codec string
	gpu   bool
	path  string
	size  int64
}

func (t tools) compress(ctx context.Context, path string, src media, opt options, progress func(float64)) (result, error) {
	opt.codec = normalizeCodec(opt.codec)
	if opt.audioBitrate <= 0 {
		opt.audioBitrate = 128
	}
	dir := opt.folder
	if dir == "" {
		dir = filepath.Dir(path)
	}
	file, err := os.CreateTemp(dir, ".mygo-*.mp4")
	if err != nil {
		return result{}, err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err = file.Close(); err != nil {
		return result{}, err
	}
	filter := "scale=trunc(iw/2)*2:trunc(ih/2)*2"
	if opt.height > 0 {
		filter = fmt.Sprintf("scale=-2:'min(trunc(ih/2)*2,%d)'", opt.height)
	}
	args := []string{"-hide_banner", "-v", "error", "-nostdin", "-y", "-progress", "pipe:1", "-nostats", "-i", path, "-map", "0:V:0", "-vf", filter, "-pix_fmt", "yuv420p"}
	if opt.fps > 0 {
		args = append(args, "-fpsmax", strconv.Itoa(opt.fps))
	}
	if !opt.mute {
		audioMap := "0:a?"
		if opt.primaryAudio {
			audioMap = "0:a:0?"
		}
		args = append(args, "-map", audioMap, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", opt.audioBitrate))
	} else {
		args = append(args, "-an")
	}
	encode := func(gpu bool) error {
		params := append(append([]string(nil), args...), videoArgs(opt.codec, gpu, opt.crf)...)
		return t.encode(ctx, append(params, "-movflags", "+faststart", tmp), src.duration, progress)
	}
	err = encode(opt.gpu)
	var exitErr *exec.ExitError
	if opt.gpu && ctx.Err() == nil && errors.As(err, &exitErr) {
		opt.gpu = false
		progress(0)
		err = encode(false)
	}
	if err != nil {
		return result{}, err
	}
	out, err := t.probe(ctx, tmp)
	if err != nil {
		return result{}, err
	}
	audio := src.audio
	if opt.mute {
		audio = 0
	} else if opt.primaryAudio && audio > 1 {
		audio = 1
	}
	if out.audio != audio || math.Abs(out.duration-src.duration) > max(1, src.duration*.01) {
		return result{}, errors.New("输出时长或音轨数异常，已取消保存")
	}
	if ctx.Err() != nil {
		return result{}, ctx.Err()
	}
	dest, err := publish(tmp, dir, path)
	return result{codec: opt.codec, path: dest, size: out.size, gpu: opt.gpu}, err
}

func (t tools) encode(ctx context.Context, args []string, seconds float64, progress func(float64)) error {
	ffmpeg, err := t.binary()
	if err != nil {
		return fmt.Errorf("无法准备内置 FFmpeg：%w", err)
	}
	cmd := command(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("无法启动 FFmpeg：%w", err)
	}
	scan := bufio.NewScanner(stdout)
	for scan.Scan() {
		if v, ok := strings.CutPrefix(scan.Text(), "out_time_us="); ok {
			if us, err := strconv.ParseFloat(v, 64); err == nil {
				progress(max(0, min(.99, us/1e6/seconds)))
			}
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("转码失败：%w %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
