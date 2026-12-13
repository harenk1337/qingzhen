#!/usr/bin/env bash
set -euo pipefail

UNAME_S="$(uname -s)"
case "$UNAME_S" in
  MINGW*|MSYS*|CYGWIN*)
    HOST_OS="windows"
    DEFAULT_OUT=".ffmpeg-build/out/ffmpeg.exe"
    ;;
  Linux*)
    HOST_OS="linux"
    DEFAULT_OUT=".ffmpeg-build/out/ffmpeg"
    ;;
  Darwin*)
    HOST_OS="darwin"
    DEFAULT_OUT=".ffmpeg-build/out/ffmpeg"
    ;;
  *)
    echo "Unsupported OS: $UNAME_S" >&2
    exit 1
    ;;
esac

UNAME_M="$(uname -m)"
case "$UNAME_M" in
  x86_64|amd64) FF_ARCH="x86_64" ;;
  arm64|aarch64) FF_ARCH="aarch64" ;;
  *) FF_ARCH="$UNAME_M" ;;
esac

OUT_PATH="$DEFAULT_OUT"
WORK_DIR=".ffmpeg-build"
PROXY_URL="${HTTPS_PROXY:-${HTTP_PROXY:-}}"

FFMPEG_TAG="${FFMPEG_TAG:-n9.1}"
NV_CODEC_TAG="${NV_CODEC_TAG:-n12.2.72.0}"
ZLIB_TAG="${ZLIB_TAG:-v1.3.1}"
X264_BRANCH="${X264_BRANCH:-stable}"
X265_REF="${X265_REF:-master}"
SVT_AV1_TAG="${SVT_AV1_TAG:-v4.0.1}"
DAV1D_TAG="${DAV1D_TAG:-1.5.1}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --out)
      OUT_PATH="$2"
      shift 2
      ;;
    --work)
      WORK_DIR="$2"
      shift 2
      ;;
    --proxy)
      PROXY_URL="$2"
      shift 2
      ;;
    -h|--help)
      cat <<'EOF'
Usage: build_ffmpeg.sh [--out <path>] [--work <dir>] [--proxy <url>]

Environment overrides:
  FFMPEG_TAG    (default: n9.1)
  NV_CODEC_TAG  (default: n12.2.72.0)
  ZLIB_TAG      (default: v1.3.1)
  X264_BRANCH   (default: stable)
  X265_REF      (default: master)
  SVT_AV1_TAG   (default: v4.0.1)
  DAV1D_TAG     (default: 1.5.1)
EOF
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

if [[ -n "$PROXY_URL" ]]; then
  export HTTP_PROXY="$PROXY_URL"
  export HTTPS_PROXY="$PROXY_URL"
  export http_proxy="$PROXY_URL"
  export https_proxy="$PROXY_URL"
fi

if [[ "$HOST_OS" == "windows" ]]; then
  if [[ -d "/ucrt64/bin" ]]; then
    export PATH="/ucrt64/bin:$PATH"
  elif [[ -d "/c/mingw64/bin" ]]; then
    export PATH="/c/mingw64/bin:$PATH"
  fi
fi

mkdir -p "$WORK_DIR"
WORK_DIR="$(cd "$WORK_DIR" && pwd)"
SRC_DIR="$WORK_DIR/src"
BUILD_ROOT="$WORK_DIR/build"
SHIM_DIR="$WORK_DIR/shim-bin"
mkdir -p "$SRC_DIR" "$BUILD_ROOT" "$SHIM_DIR" "$(dirname "$OUT_PATH")"

if [[ "$HOST_OS" == "windows" ]] && command -v cygpath >/dev/null 2>&1; then
  PREFIX="$(cygpath -m "$WORK_DIR/prefix")"
  OUT_ABS_DIR="$(cygpath -m "$(cd "$(dirname "$OUT_PATH")" && pwd)")"
  OUT_FILE="$OUT_ABS_DIR/$(basename "$OUT_PATH")"
else
  PREFIX="$WORK_DIR/prefix"
  OUT_FILE="$(cd "$(dirname "$OUT_PATH")" && pwd)/$(basename "$OUT_PATH")"
fi
mkdir -p "$PREFIX/lib/pkgconfig" "$PREFIX/include"

if ! command -v make >/dev/null 2>&1 && command -v mingw32-make >/dev/null 2>&1; then
  cat >"$SHIM_DIR/make" <<'EOF'
#!/usr/bin/env bash
exec mingw32-make "$@"
EOF
  chmod +x "$SHIM_DIR/make"
fi

if ! command -v pkg-config >/dev/null 2>&1 && command -v pkgconf >/dev/null 2>&1; then
  cat >"$SHIM_DIR/pkg-config" <<'EOF'
#!/usr/bin/env bash
exec pkgconf "$@"
EOF
  chmod +x "$SHIM_DIR/pkg-config"
fi

export PATH="$SHIM_DIR:$PATH"

if ! command -v meson >/dev/null 2>&1; then
  VENV_DIR="$WORK_DIR/venv"
  if [[ ! -x "$VENV_DIR/Scripts/meson.exe" && ! -x "$VENV_DIR/bin/meson" ]]; then
    echo ">>> Creating temporary venv for meson..."
    if command -v python >/dev/null 2>&1; then
      python -m venv "$VENV_DIR"
    else
      python3 -m venv "$VENV_DIR"
    fi
    if [[ -x "$VENV_DIR/Scripts/python.exe" ]]; then
      "$VENV_DIR/Scripts/python.exe" -m pip install --quiet --upgrade pip meson
    else
      "$VENV_DIR/bin/python" -m pip install --quiet --upgrade pip meson
    fi
  fi
  if [[ -d "$VENV_DIR/Scripts" ]]; then
    export PATH="$VENV_DIR/Scripts:$PATH"
  elif [[ -d "$VENV_DIR/bin" ]]; then
    export PATH="$VENV_DIR/bin:$PATH"
  fi
fi

export PKG_CONFIG_PATH="$PREFIX/lib/pkgconfig:$PREFIX/lib/x86_64-linux-gnu/pkgconfig:$PREFIX/lib64/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
if [[ "$HOST_OS" == "windows" ]]; then
  export PKG_CONFIG_LIBDIR="$PREFIX/lib/pkgconfig"
fi

if command -v nproc >/dev/null 2>&1; then
  NPROC="$(nproc)"
elif [[ "$HOST_OS" == "darwin" ]]; then
  NPROC="$(sysctl -n hw.ncpu)"
else
  NPROC="${NUMBER_OF_PROCESSORS:-4}"
fi

clone_repo() {
  local url="$1"
  local ref="$2"
  local dir="$3"
  if [[ -d "$dir/.git" ]]; then
    echo ">>> Reusing existing clone: $dir"
    return
  fi
  echo ">>> Cloning $url ($ref) -> $dir"
  git clone --depth 1 --branch "$ref" "$url" "$dir"
}

echo "=== Toolchain ($HOST_OS / $FF_ARCH) ==="
echo "PREFIX=$PREFIX"
echo "NPROC=$NPROC"
cc --version | head -n 1
cmake --version | head -n 1
meson --version
if [[ "$FF_ARCH" == "x86_64" ]]; then
  nasm -v
fi

# 1. zlib (Windows/Linux build static zlib; macOS uses system libz)
if [[ "$HOST_OS" != "darwin" ]]; then
  clone_repo "https://github.com/madler/zlib.git" "$ZLIB_TAG" "$SRC_DIR/zlib"
  echo "=== Building zlib ($ZLIB_TAG) ==="
  cmake -S "$SRC_DIR/zlib" -B "$BUILD_ROOT/zlib" -G Ninja \
    -DCMAKE_POLICY_VERSION_MINIMUM=3.5 \
    -DCMAKE_INSTALL_PREFIX="$PREFIX" \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
    -DBUILD_SHARED_LIBS=OFF \
    -DZLIB_BUILD_EXAMPLES=OFF
  cmake --build "$BUILD_ROOT/zlib" -j"$NPROC"
  cmake --install "$BUILD_ROOT/zlib"
  rm -f "$PREFIX/bin/libzlib.dll" "$PREFIX/lib/libzlib.dll.a" "$PREFIX/lib/libz.so"*
  if [[ ! -f "$PREFIX/lib/libz.a" ]]; then
    for cand in "$PREFIX/lib/libzs.a" "$PREFIX/lib/libzlibstatic.a"; do
      if [[ -f "$cand" ]]; then
        cp -f "$cand" "$PREFIX/lib/libz.a"
        break
      fi
    done
  fi
  if [[ ! -f "$PREFIX/lib/pkgconfig/zlib.pc" ]]; then
    cat >"$PREFIX/lib/pkgconfig/zlib.pc" <<EOF
prefix=$PREFIX
exec_prefix=\${prefix}
libdir=\${prefix}/lib
includedir=\${prefix}/include

Name: zlib
Description: zlib compression library
Version: 1.3.1
Libs: -L\${libdir} -lz
Cflags: -I\${includedir}
EOF
  else
    sed -i 's/-lzlibstatic/-lz/g; s/-lzs/-lz/g' "$PREFIX/lib/pkgconfig/zlib.pc"
  fi
fi

# 2. nv-codec-headers (Windows and Linux only)
if [[ "$HOST_OS" != "darwin" ]]; then
  clone_repo "https://github.com/FFmpeg/nv-codec-headers.git" "$NV_CODEC_TAG" "$SRC_DIR/nv-codec-headers"
  echo "=== Installing nv-codec-headers ($NV_CODEC_TAG) ==="
  make -C "$SRC_DIR/nv-codec-headers" PREFIX="$PREFIX" install
fi

# 3. x264
clone_repo "https://github.com/mirror/x264.git" "$X264_BRANCH" "$SRC_DIR/x264"
echo "=== Building x264 ($X264_BRANCH) ==="
if [[ ! -f "$PREFIX/lib/libx264.a" ]]; then
  mkdir -p "$BUILD_ROOT/x264"
  X264_EXTRA=()
  if [[ "$HOST_OS" != "windows" ]]; then
    X264_EXTRA+=(--enable-pic)
  fi
  (
    cd "$BUILD_ROOT/x264"
    "$SRC_DIR/x264/configure" \
      --prefix="$PREFIX" \
      --enable-static \
      --disable-shared \
      --disable-cli \
      --disable-opencl \
      --disable-lavf \
      --disable-ffms \
      --disable-gpac \
      --disable-lsmash \
      --enable-strip \
      "${X264_EXTRA[@]}"
    touch .depend
    make -j"$NPROC"
    make install
  )
fi

# 4. x265
clone_repo "https://github.com/videolan/x265.git" "$X265_REF" "$SRC_DIR/x265"
echo "=== Building x265 ($X265_REF) ==="
if [[ "$HOST_OS" == "darwin" ]]; then
  sed -i '' 's/CMP0025 OLD/CMP0025 NEW/g; s/CMP0054 OLD/CMP0054 NEW/g; s/if(CMAKE_RC_COMPILER)/if(FALSE)/' "$SRC_DIR/x265/source/CMakeLists.txt"
else
  sed -i 's/CMP0025 OLD/CMP0025 NEW/g; s/CMP0054 OLD/CMP0054 NEW/g; s/if(CMAKE_RC_COMPILER)/if(FALSE)/' "$SRC_DIR/x265/source/CMakeLists.txt"
fi
if [[ ! -f "$BUILD_ROOT/x265/build.ninja" ]]; then
  rm -rf "$BUILD_ROOT/x265"
fi
cmake -S "$SRC_DIR/x265/source" -B "$BUILD_ROOT/x265" -G Ninja \
  -DCMAKE_POLICY_VERSION_MINIMUM=3.5 \
  -DCMAKE_INSTALL_PREFIX="$PREFIX" \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
  -DENABLE_SHARED=OFF \
  -DENABLE_CLI=OFF \
  -DENABLE_TESTS=OFF \
  -DSTATIC_LINK_CRT=OFF
cmake --build "$BUILD_ROOT/x265" -j"$NPROC"
cmake --install "$BUILD_ROOT/x265"

CXX_STDLIB="-lstdc++"
if [[ "$HOST_OS" == "darwin" ]]; then
  CXX_STDLIB="-lc++"
fi
if [[ ! -f "$PREFIX/lib/pkgconfig/x265.pc" ]]; then
  cat >"$PREFIX/lib/pkgconfig/x265.pc" <<EOF
prefix=$PREFIX
exec_prefix=\${prefix}
libdir=\${prefix}/lib
includedir=\${prefix}/include

Name: x265
Description: H.265/HEVC video encoder
Version: 4.1
Libs: -L\${libdir} -lx265
Libs.private: $CXX_STDLIB -lm -lpthread
Cflags: -I\${includedir}
EOF
else
  if [[ "$HOST_OS" == "darwin" ]]; then
    sed -i '' 's/-lgcc_s//g' "$PREFIX/lib/pkgconfig/x265.pc"
    if ! grep -q -- "$CXX_STDLIB" "$PREFIX/lib/pkgconfig/x265.pc"; then
      sed -i '' "s/^Libs.private:/Libs.private: $CXX_STDLIB/" "$PREFIX/lib/pkgconfig/x265.pc"
    fi
  else
    sed -i 's/-lgcc_s//g' "$PREFIX/lib/pkgconfig/x265.pc"
    if ! grep -q -- "$CXX_STDLIB" "$PREFIX/lib/pkgconfig/x265.pc"; then
      sed -i "s/^Libs.private:/Libs.private: $CXX_STDLIB/" "$PREFIX/lib/pkgconfig/x265.pc"
    fi
  fi
fi

# 5. SVT-AV1
clone_repo "https://gitlab.com/AOMediaCodec/SVT-AV1.git" "$SVT_AV1_TAG" "$SRC_DIR/svt-av1"
echo "=== Building SVT-AV1 ($SVT_AV1_TAG) ==="
cmake -S "$SRC_DIR/svt-av1" -B "$BUILD_ROOT/svt-av1" -G Ninja \
  -DCMAKE_POLICY_VERSION_MINIMUM=3.5 \
  -DCMAKE_INSTALL_PREFIX="$PREFIX" \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_POSITION_INDEPENDENT_CODE=ON \
  -DBUILD_SHARED_LIBS=OFF \
  -DBUILD_APPS=OFF \
  -DBUILD_DEC=OFF \
  -DBUILD_TESTING=OFF \
  -DSVT_AV1_LTO=OFF
cmake --build "$BUILD_ROOT/svt-av1" -j"$NPROC"
cmake --install "$BUILD_ROOT/svt-av1"

# 6. dav1d
clone_repo "https://github.com/videolan/dav1d.git" "$DAV1D_TAG" "$SRC_DIR/dav1d"
echo "=== Building dav1d ($DAV1D_TAG) ==="
if [[ ! -f "$BUILD_ROOT/dav1d/build.ninja" ]]; then
  meson setup "$BUILD_ROOT/dav1d" "$SRC_DIR/dav1d" \
    --prefix="$PREFIX" \
    --libdir=lib \
    --default-library=static \
    --buildtype=release \
    -Denable_tools=false \
    -Denable_tests=false \
    -Denable_examples=false \
    -Denable_docs=false
fi
ninja -C "$BUILD_ROOT/dav1d" -j"$NPROC"
ninja -C "$BUILD_ROOT/dav1d" install

# 7. FFmpeg
clone_repo "https://github.com/FFmpeg/FFmpeg.git" "$FFMPEG_TAG" "$SRC_DIR/ffmpeg"
echo "=== Building FFmpeg ($FFMPEG_TAG) ==="

FF_OS_FLAGS=()
FF_NVENC_FLAGS=()
FF_LDFLAGS="-L$PREFIX/lib"
FF_LIBS="$CXX_STDLIB -lpthread -lm"
FF_BIN="ffmpeg"
STRIP_FLAGS="-s"

case "$HOST_OS" in
  windows)
    FF_OS_FLAGS+=(--target-os=mingw32 --disable-w32threads)
    FF_NVENC_FLAGS+=(--enable-ffnvcodec --enable-nvenc --enable-encoder=h264_nvenc,hevc_nvenc,av1_nvenc)
    FF_LDFLAGS="$FF_LDFLAGS -static -static-libgcc -static-libstdc++"
    FF_BIN="ffmpeg.exe"
    ;;
  linux)
    FF_OS_FLAGS+=(--target-os=linux)
    FF_NVENC_FLAGS+=(--enable-ffnvcodec --enable-nvenc --enable-encoder=h264_nvenc,hevc_nvenc,av1_nvenc)
    FF_LDFLAGS="$FF_LDFLAGS -static-libgcc -static-libstdc++"
    ;;
  darwin)
    FF_OS_FLAGS+=(--target-os=darwin)
    FF_NVENC_FLAGS+=(--disable-nvenc)
    STRIP_FLAGS="-x"
    ;;
esac

(
  cd "$SRC_DIR/ffmpeg"
  ./configure \
    --prefix="$PREFIX" \
    --arch="$FF_ARCH" \
    "${FF_OS_FLAGS[@]}" \
    --enable-gpl \
    --enable-version3 \
    --enable-static \
    --disable-shared \
    --enable-small \
    --disable-autodetect \
    --disable-debug \
    --disable-doc \
    --disable-ffplay \
    --disable-ffprobe \
    --disable-network \
    --disable-everything \
    --enable-decoders \
    --enable-demuxers \
    --enable-parsers \
    --enable-bsfs \
    --enable-zlib \
    --enable-libdav1d \
    --enable-decoder=libdav1d \
    --enable-libx264 \
    --enable-encoder=libx264 \
    --enable-libx265 \
    --enable-encoder=libx265 \
    --enable-libsvtav1 \
    --enable-encoder=libsvtav1 \
    "${FF_NVENC_FLAGS[@]}" \
    --enable-encoder=aac,mjpeg,wrapped_avframe,pcm_s16le \
    --enable-muxer=mp4,matroska,image2pipe,null \
    --enable-protocol=file,pipe \
    --enable-indev=lavfi \
    --enable-filter=scale,crop,pad,format,aformat,aresample,null,anull,fps,setpts,asetpts,transpose,hflip,vflip,color,sine,anullsrc \
    --pkg-config-flags="--static" \
    --extra-cflags="-I$PREFIX/include" \
    --extra-ldflags="$FF_LDFLAGS" \
    --extra-libs="$FF_LIBS"
  make -j"$NPROC"
  strip "$STRIP_FLAGS" "$FF_BIN"
  cp -f "$FF_BIN" "$OUT_FILE"
)

echo "=== Verifying $OUT_FILE ==="
"$OUT_FILE" -version | head -n 3
ENCODERS="$("$OUT_FILE" -hide_banner -encoders)"
REQ_ENCODERS=(libx264 libx265 libsvtav1 aac mjpeg)
if [[ "$HOST_OS" != "darwin" ]]; then
  REQ_ENCODERS+=(h264_nvenc hevc_nvenc av1_nvenc)
fi
for enc in "${REQ_ENCODERS[@]}"; do
  if ! grep -qw "$enc" <<<"$ENCODERS"; then
    echo "ERROR: missing encoder $enc" >&2
    exit 1
  fi
done
DECODERS="$("$OUT_FILE" -hide_banner -decoders)"
if ! grep -qw "libdav1d" <<<"$DECODERS"; then
  echo "ERROR: missing decoder libdav1d" >&2
  exit 1
fi

if [[ "$HOST_OS" == "windows" ]] && command -v objdump >/dev/null 2>&1; then
  DLLS="$(objdump -p "$OUT_FILE" | grep 'DLL Name:' || true)"
  echo "$DLLS"
  if grep -iE 'libstdc\+\+|libgcc|libwinpthread|libx264|libx265|svtav1|dav1d|zlib' <<<"$DLLS"; then
    echo "ERROR: non-system DLL dependency detected!" >&2
    exit 1
  fi
elif [[ "$HOST_OS" == "linux" ]] && command -v ldd >/dev/null 2>&1; then
  LIBS="$(ldd "$OUT_FILE" || true)"
  echo "$LIBS"
  if grep -iE 'libx264|libx265|svtav1|dav1d|libstdc\+\+' <<<"$LIBS"; then
    echo "ERROR: non-system shared library dependency detected!" >&2
    exit 1
  fi
elif [[ "$HOST_OS" == "darwin" ]] && command -v otool >/dev/null 2>&1; then
  DYLIBS="$(otool -L "$OUT_FILE" | tail -n +2)"
  echo "$DYLIBS"
  if grep -vE '^\s*(/usr/lib/|/System/Library/)' <<<"$DYLIBS"; then
    echo "ERROR: non-system dylib dependency detected!" >&2
    exit 1
  fi
fi

ls -lh "$OUT_FILE"
