//go:build !windows && embed_ffmpeg

package main

import _ "embed"

//go:embed assets/ffmpeg.gz
var embeddedFFmpeg []byte

const ffmpegBinaryName = "ffmpeg"
