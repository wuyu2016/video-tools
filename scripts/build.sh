#!/usr/bin/env bash
# build.sh — .env 驱动的跨平台构建脚本
#
# 读取项目根目录 .env(真实环境变量优先),按 BUILD_TARGETS 逐平台构建:
#   - 配置了 FFMPEG_URL_<os>_<arch>  → 下载压缩包并内嵌;
#   - 或 FFMPEG_LOCAL_<os>_<arch>    → 用本地目录(含 ffmpeg/ffprobe)内嵌;
#   - 或目标=主机平台且系统已装 ffmpeg → 复用系统二进制内嵌;
#   - EMBED_<os>_<arch>=0           → 不内嵌,运行期使用用户本机安装的 ffmpeg
#                                     (适合 macOS:由 ffbin 探测 brew 等目录);
#   - 其余情况跳过该平台。
# 注:显式给了 URL/LOCAL 时总是内嵌(覆盖 EMBED=0)。
# 注:VIDEO_TOOLS_UPDATE_SOURCE/URL/REPO 会以 -ldflags 注入为更新源默认值
#     (运行期环境变量优先;macOS 不注入,暂不支持自更新)。
#
# 产物输出到 dist/,并附带 LICENSE/NOTICE 与 SHA256SUMS。
#
# 用法(Git Bash / Linux / macOS):
#   bash scripts/build.sh            # 构建 BUILD_TARGETS,缺省=windows/amd64 linux/amd64 darwin/arm64
#   DRY_RUN=1 bash scripts/build.sh  # 只打印计划,不编译
#   BUILD_TARGETS="windows/amd64 linux/amd64" bash scripts/build.sh
#   FAIL_ON_SKIP=1 bash scripts/build.sh  # 有目标被跳过时以非零退出(CI 用)
#
# 说明:darwin/linux 的 Wails 构建依赖各自原生工具链,通常需在对应系统或 CI 矩阵
# 上运行本脚本;在 Windows 上跨编 *nix 目标一般会失败,脚本会记录并跳过。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

log()  { printf '%s\n' "$*"; }
warn() { printf 'WARN: %s\n' "$*" >&2; }

# 兼容 bash 3.2(macOS 自带):用 eval 做间接变量读写
get_var() { eval "printf '%s' \"\${$1:-}\""; }
is_set()  { eval "[ -n \"\${$1+x}\" ]"; }

# ---- 1. 加载 .env(不覆盖已存在变量) ----
load_env() {
  local f="$1" line key val
  [ -f "$f" ] || return 0
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in ''|'#'*) continue ;; esac
    line="${line#export }"
    key="${line%%=*}"
    val="${line#*=}"
    case "$val" in
      \"*\") val="${val#\"}"; val="${val%\"}" ;;
      \'*\') val="${val#\'}"; val="${val%\'}" ;;
    esac
    if ! is_set "$key"; then export "$key=$val"; fi
  done < "$f"
}
load_env "$ROOT/.env"

# ---- 2. 依赖检查 ----
for c in go wails; do
  command -v "$c" >/dev/null 2>&1 || { warn "缺少命令: $c(请安装并在 PATH 中)"; exit 1; }
done

HOST_OS="$(go env GOOS 2>/dev/null || echo unknown)"
HOST_ARCH="$(go env GOARCH 2>/dev/null || echo unknown)"

APP_VERSION="${APP_VERSION:-0.1.0}"
TARGETS="${BUILD_TARGETS:-windows/amd64 linux/amd64 darwin/arm64}"
TARGETS="${TARGETS//,/ }"
DRY_RUN="${DRY_RUN:-0}"
FAIL_ON_SKIP="${FAIL_ON_SKIP:-0}"

BIN_DIR="$ROOT/internal/ffbin/bin"
CACHE_DIR="$ROOT/third_party/ffmpeg"
DIST="$ROOT/dist"

log "版本: $APP_VERSION"
log "主机: $HOST_OS/$HOST_ARCH"
log "目标: $TARGETS"
log "模式: $([ "$DRY_RUN" = 1 ] && echo dry-run || echo build)"

# 备份/恢复 bin/(避免破坏用户自放二进制,也避免污染仓库)
BACKUP_DIR="$(mktemp -d)"
mkdir -p "$BIN_DIR"
cp -a "$BIN_DIR/." "$BACKUP_DIR/" 2>/dev/null || true
restore_bin() {
  rm -rf "${BIN_DIR:?}"/* 2>/dev/null || true
  cp -a "$BACKUP_DIR/." "$BIN_DIR/" 2>/dev/null || true
  rm -rf "$BACKUP_DIR"
}
trap restore_bin EXIT

# ---- 3. ffmpeg 获取 ----
fetch_archive() {
  local os="$1" arch="$2" url="$3"
  local dir="$CACHE_DIR/${os}-${arch}"
  local base archive extract
  base="$(basename "${url%%[?#]*}")"
  archive="$dir/$base"
  extract="$dir/extracted"
  mkdir -p "$dir"

  if [ ! -f "$archive" ]; then
    command -v curl >/dev/null 2>&1 || { warn "缺少 curl 无法下载 $url"; return 1; }
    # 必须写 stderr:stdout 被 resolve_ffmpeg 的调用方捕获为路径
    printf '  下载 ffmpeg: %s\n' "$url" >&2
    curl -fL --retry 3 -o "$archive" "$url" || return 1
  fi

  if [ -f "$extract/.ok" ]; then echo "$extract"; return 0; fi
  rm -rf "$extract"; mkdir -p "$extract"
  case "$base" in
    *.zip)            unzip -q -o "$archive" -d "$extract" ;;
    *.tar.gz|*.tgz)   tar -xzf "$archive" -C "$extract" ;;
    *.tar.xz|*.txz)   tar -xJf "$archive" -C "$extract" ;;
    *.tar.bz2|*.tbz2) tar -xjf "$archive" -C "$extract" ;;
    *.7z)             command -v 7z >/dev/null 2>&1 && 7z x -y -o"$extract" "$archive" >/dev/null || { warn "缺少 7z 无法解压 $base"; return 1; } ;;
    *)                warn "未知压缩格式: $base"; return 1 ;;
  esac
  touch "$extract/.ok"
  echo "$extract"
}

# 解析某目标可用的 ffmpeg 来源:成功时 stdout 打印来源(目录或 __system__)
resolve_ffmpeg() {
  local os="$1" arch="$2"
  local url localdir
  url="$(get_var "FFMPEG_URL_${os}_${arch}")"
  localdir="$(get_var "FFMPEG_LOCAL_${os}_${arch}")"

  if [ -n "$url" ]; then
    if [ "$DRY_RUN" = "1" ]; then echo "url:$url"; return 0; fi
    fetch_archive "$os" "$arch" "$url"
    return $?
  fi
  if [ -n "$localdir" ] && [ -d "$localdir" ]; then
    echo "$localdir"; return 0
  fi
  if [ "$os" = "$HOST_OS" ] && [ "$arch" = "$HOST_ARCH" ] \
     && command -v ffmpeg >/dev/null 2>&1 && command -v ffprobe >/dev/null 2>&1; then
    echo "__system__"; return 0
  fi
  return 1
}

stage_binaries() {
  local os="$1" src="$2" exe="" fm fp
  [ "$os" = "windows" ] && exe=".exe"
  rm -rf "${BIN_DIR:?}"/* 2>/dev/null || true
  mkdir -p "$BIN_DIR"

  if [ "$src" = "__system__" ]; then
    cp "$(command -v ffmpeg)"  "$BIN_DIR/ffmpeg$exe"
    cp "$(command -v ffprobe)" "$BIN_DIR/ffprobe$exe"
    return 0
  fi
  # 用子 shell + || true 屏蔽 find 的 SIGPIPE,避免 pipefail 让赋值失败
  fm="$( (find "$src" -type f \( -name ffmpeg -o -name ffmpeg.exe \) 2>/dev/null || true) | head -n1 )"
  fp="$( (find "$src" -type f \( -name ffprobe -o -name ffprobe.exe \) 2>/dev/null || true) | head -n1 )"
  if [ -z "$fm" ] || [ -z "$fp" ]; then
    warn "  来源目录中缺少 ffmpeg/ffprobe: $src"
    return 1
  fi
  cp "$fm" "$BIN_DIR/ffmpeg$exe"
  cp "$fp" "$BIN_DIR/ffprobe$exe"
}

run_wails() {
  local os="$1" arch="$2" tags="$3" out="$4" ldflags="$5"
  if [ -n "$tags" ]; then
    wails build -clean -platform "$os/$arch" -tags "$tags" -ldflags "$ldflags" -o "$out"
  else
    wails build -clean -platform "$os/$arch" -ldflags "$ldflags" -o "$out"
  fi
}

add_built()   { BUILT_LIST="${BUILT_LIST:+$BUILT_LIST }$1";   BUILT_COUNT=$((BUILT_COUNT + 1)); }
add_skipped() { SKIP_LIST="${SKIP_LIST:+$SKIP_LIST }$1";     SKIP_COUNT=$((SKIP_COUNT + 1)); }
add_failed()  { FAIL_LIST="${FAIL_LIST:+$FAIL_LIST }$1";     FAIL_COUNT=$((FAIL_COUNT + 1)); }

# ---- 4. 逐平台构建 ----
mkdir -p "$DIST"
BUILT_LIST=""; SKIP_LIST=""; FAIL_LIST=""
BUILT_COUNT=0; SKIP_COUNT=0; FAIL_COUNT=0

for t in $TARGETS; do
  os="${t%%/*}"; arch="${t##*/}"
  if [ "$os" = "$arch" ] || [ -z "$os" ] || [ -z "$arch" ]; then
    warn "非法目标 '$t'(应为 os/arch)"; add_failed "$t"; continue
  fi
  log ""
  log "== 目标 $os/$arch =="

  url="$(get_var "FFMPEG_URL_${os}_${arch}")"
  localdir="$(get_var "FFMPEG_LOCAL_${os}_${arch}")"

  # 是否内嵌:显式给了 URL/LOCAL 就内嵌;否则看 EMBED_<os>_<arch>(默认 1)
  embed=1
  if [ -z "$url" ] && [ -z "$localdir" ]; then
    embed="$(get_var "EMBED_${os}_${arch}")"
    [ -n "$embed" ] || embed=1
  fi

  target_tags=""
  if [ "$embed" != "0" ]; then target_tags="embedff"; fi
  if [ -n "${WAILS_TAGS:-}" ]; then target_tags="${target_tags:+$target_tags }${WAILS_TAGS}"; fi

  src=""
  if [ "$embed" != "0" ]; then
    if ! src="$(resolve_ffmpeg "$os" "$arch")"; then
      log "  跳过:未配置该平台 ffmpeg 下载地址,且无本地/系统 ffmpeg"
      add_skipped "$t"; continue
    fi
    log "  ffmpeg 来源: $src"
  else
    log "  不内嵌 ffmpeg(运行期使用用户本机安装的 ffmpeg)"
  fi

  # 更新源默认值:环境变量/.env 在构建时注入产物(运行期环境变量仍优先)。
  # macOS 产物为 .app.zip,自更新替换主程序不适用,故不注入。
  ldflags="-X main.appVersion=${APP_VERSION}"
  upd_src="$(get_var VIDEO_TOOLS_UPDATE_SOURCE)"
  upd_url="$(get_var VIDEO_TOOLS_UPDATE_URL)"
  upd_repo="$(get_var VIDEO_TOOLS_UPDATE_REPO)"
  if [ -n "$upd_src$upd_url$upd_repo" ]; then
    if [ "$os" = "darwin" ]; then
      log "  macOS 暂不支持自更新,不注入更新源默认值"
    else
      [ -n "$upd_src" ]  && ldflags="$ldflags -X main.defaultUpdateSource=$upd_src"
      [ -n "$upd_url" ]  && ldflags="$ldflags -X main.defaultUpdateURL=$upd_url"
      [ -n "$upd_repo" ] && ldflags="$ldflags -X main.defaultUpdateRepo=$upd_repo"
      log "  注入更新源默认值(source=${upd_src:--} repo=${upd_repo:--} url=${upd_url:--})"
    fi
  fi

  out_name="video-tools-${os}-${arch}"
  if [ "$os" = "windows" ]; then out_name="${out_name}.exe"; fi

  if [ "$DRY_RUN" = "1" ]; then
    tag_disp=""
    [ -n "$target_tags" ] && tag_disp="-tags \"$target_tags\" "
    log "  [dry-run] wails build -clean -platform $os/$arch ${tag_disp}-ldflags \"$ldflags\" -o $out_name"
    add_built "$t"; continue
  fi

  if [ "$embed" != "0" ]; then
    if ! stage_binaries "$os" "$src"; then
      warn "  未在来源中找到 ffmpeg/ffprobe,跳过"
      add_skipped "$t"; continue
    fi
  fi

  if run_wails "$os" "$arch" "$target_tags" "$out_name" "$ldflags"; then
    produced=0
    if [ "$os" = "darwin" ]; then
      # Wails 的 .app 名取自项目名,不以 -o 为准
      app="$(ls -1d build/bin/*.app 2>/dev/null | head -n1 || true)"
      if [ -n "$app" ] && command -v zip >/dev/null 2>&1; then
        zipname="video-tools-${os}-${arch}.app.zip"
        ( cd build/bin && zip -qr "$DIST/$zipname" "$(basename "$app")" )
        log "  产出: dist/$zipname"
        add_built "$t"; produced=1
      fi
    else
      out="$(ls -1 "build/bin/$out_name" 2>/dev/null | head -n1 || true)"
      if [ -n "$out" ]; then
        cp -f "$out" "$DIST/"
        log "  产出: dist/$(basename "$out")"
        add_built "$t"; produced=1
      fi
    fi
    if [ "$produced" = 0 ]; then
      warn "  构建成功但未找到产物"
      add_failed "$t"
    fi
  else
    warn "  构建失败(该平台可能需要在原生系统/CI 构建)"; add_failed "$t"
  fi
done

# ---- 5. 附带合规文件与校验和 ----
if [ -f LICENSE ]; then cp -f LICENSE "$DIST/" 2>/dev/null || true; fi
if [ -f NOTICE ];  then cp -f NOTICE  "$DIST/" 2>/dev/null || true; fi
( cd "$DIST" && (command -v sha256sum >/dev/null 2>&1 && sha256sum video-tools-* > SHA256SUMS 2>/dev/null || \
                 command -v shasum    >/dev/null 2>&1 && shasum -a 256 video-tools-* > SHA256SUMS 2>/dev/null) ) || true
# 自更新识别 *.sha256 校验文件,额外复制一份
( cd "$DIST" && [ -f SHA256SUMS ] && cp -f SHA256SUMS SHA256SUMS.sha256 ) || true

log ""
log "===== 汇总 ====="
log "已构建: ${BUILT_LIST:-(无)}"
log "已跳过: ${SKIP_LIST:-(无)}"
log "失败  : ${FAIL_LIST:-(无)}"
log "产物目录: dist/"

if [ "$FAIL_COUNT" -ne 0 ]; then
  exit 1
fi
if [ "$FAIL_ON_SKIP" = "1" ] && [ "$SKIP_COUNT" -ne 0 ]; then
  warn "FAIL_ON_SKIP=1 且存在被跳过的目标,视为失败(检查 ffmpeg 来源配置)"
  exit 1
fi
exit 0
