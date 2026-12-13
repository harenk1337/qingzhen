//go:build windows

package main

import _ "embed"

//go:embed assets/ffmpeg.exe.gz
var embeddedFFmpeg []byte

const ffmpegBinaryName = "ffmpeg.exe"
