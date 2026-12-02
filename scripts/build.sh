#!/usr/bin/env bash
# build.sh — .env 驱动的跨平台构建脚本
#
# 读取项目根目录 .env(真实环境变量优先),按 BUILD_TARGETS 逐平台构建:
#   - 若配置了 FFMPEG_URL_<os>_<arch>   → 下载压缩包并内嵌;
#   - 或 FFMPEG_LOCAL_<os>_<arch>       → 用本地目录(含 ffmpeg/ffprobe)内嵌;
#   - 或目标=主机平台且系统已装 ffmpeg  → 复用系统二进制内嵌;
#   - 都不满足则跳过该平台(不构建)。
# 产物输出到 dist/,并附带 LICENSE/NOTICE 与 SHA256SUMS。
#
# 用法(Git Bash / Linux / macOS):
#   ./scripts/build.sh                # 构建 BUILD_TARGETS,缺省=windows/amd64 linux/amd64 darwin/arm64
#   DRY_RUN=1 ./scripts/build.sh      # 只打印计划,不编译
#   BUILD_TARGETS="windows/amd64 linux/amd64" ./scripts/build.sh
#
# 说明:darwin/linux 的 Wails 构建依赖各自原生工具链,通常需在对应系统或 CI 矩阵
# 上运行本脚本;在 Windows 上跨编 *nix 目标一般会失败,脚本会跳过并继续。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

log()  { printf '%s\n' "$*"; }
warn() { printf 'WARN: %s\n' "$*" >&2; }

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
    if [ -z "${!key+x}" ]; then export "$key=$val"; fi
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

TAGS="embedff"
if [ -n "${WAILS_TAGS:-}" ]; then TAGS="embedff ${WAILS_TAGS}"; fi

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
    log "  下载 ffmpeg: $url"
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
  local url_var="FFMPEG_URL_${os}_${arch}"
  local local_var="FFMPEG_LOCAL_${os}_${arch}"
  local url="${!url_var:-}"
  local localdir="${!local_var:-}"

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
  fm="$(find "$src" -type f \( -name ffmpeg -o -name ffmpeg.exe \) 2>/dev/null | head -n1)"
  fp="$(find "$src" -type f \( -name ffprobe -o -name ffprobe.exe \) 2>/dev/null | head -n1)"
  [ -n "$fm" ] && [ -n "$fp" ] || return 1
  cp "$fm" "$BIN_DIR/ffmpeg$exe"
  cp "$fp" "$BIN_DIR/ffprobe$exe"
}

# ---- 4. 逐平台构建 ----
mkdir -p "$DIST"
built=(); skipped=(); failed=()

for t in $TARGETS; do
  os="${t%%/*}"; arch="${t##*/}"
  if [ "$os" = "$arch" ] || [ -z "$os" ] || [ -z "$arch" ]; then
    warn "非法目标 '$t'(应为 os/arch)"; failed+=("$t"); continue
  fi
  log ""
  log "== 目标 $os/$arch =="

  if ! src="$(resolve_ffmpeg "$os" "$arch")"; then
    log "  跳过:未配置该平台 ffmpeg 下载地址,且无本地/系统 ffmpeg"
    skipped+=("$t"); continue
  fi
  log "  ffmpeg 来源: $src"

  if [ "$DRY_RUN" = "1" ]; then
    log "  [dry-run] wails build -clean -platform $os/$arch -tags \"$TAGS\" -ldflags \"-X main.appVersion=$APP_VERSION\" -o video-tools-$os-$arch"
    built+=("$t"); continue
  fi

  if ! stage_binaries "$os" "$src"; then
    warn "  未在来源中找到 ffmpeg/ffprobe,跳过"
    skipped+=("$t"); continue
  fi

  if wails build -clean -platform "$os/$arch" -tags "$TAGS" \
       -ldflags "-X main.appVersion=${APP_VERSION}" \
       -o "video-tools-${os}-${arch}"; then
    app="$(ls -1 build/bin/video-tools-${os}-${arch}*.app 2>/dev/null | head -n1 || true)"
    out="$(ls -1 build/bin/video-tools-${os}-${arch}* 2>/dev/null | head -n1 || true)"
    if [ -n "$app" ] && command -v zip >/dev/null 2>&1; then
      base="$(basename "$app")"
      ( cd build/bin && zip -qr "$DIST/${base}.zip" "$base" )
      log "  产出: dist/${base}.zip"
      built+=("$t")
    elif [ -n "$out" ] && [ -d "$out" ]; then
      cp -R "$out" "$DIST/"
      log "  产出: dist/$(basename "$out")(目录)"
      built+=("$t")
    elif [ -n "$out" ]; then
      cp -f "$out" "$DIST/"
      log "  产出: dist/$(basename "$out")"
      built+=("$t")
    else
      warn "  构建成功但未找到产物"; failed+=("$t")
    fi
  else
    warn "  构建失败(该平台可能需要在原生系统/CI 构建)"; failed+=("$t")
  fi
done

# ---- 5. 附带合规文件与校验和 ----
if [ -f LICENSE ]; then cp -f LICENSE "$DIST/" 2>/dev/null || true; fi
if [ -f NOTICE ];  then cp -f NOTICE  "$DIST/" 2>/dev/null || true; fi
( cd "$DIST" && (command -v sha256sum >/dev/null 2>&1 && sha256sum video-tools-* > SHA256SUMS 2>/dev/null || \
                 command -v shasum    >/dev/null 2>&1 && shasum -a 256 video-tools-* > SHA256SUMS 2>/dev/null) ) || true

log ""
log "===== 汇总 ====="
log "已构建: ${built[*]:-(无)}"
log "已跳过: ${skipped[*]:-(无)}"
log "失败  : ${failed[*]:-(无)}"
log "产物目录: dist/"

# 有失败则返回非 0(便于 CI 发现),但以上汇总已打印
[ ${#failed[@]} -eq 0 ]
