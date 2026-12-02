# video-tools

师说项目的附属桌面工具:把任意视频转成 **H.264 MP4(单条最正常音轨)**,并支持**检测帧**、**联网校验**与**按时间剪辑**。跨平台(Windows / macOS / Linux),基于 Go + Wails(Svelte-TS 前端)。

## 四个相互独立的功能

对磁盘上的一个真实文件:

- **转码**:任意容器/编码 → H.264 + `yuv420p` + `+faststart`,自动摆正旋转;HDR/杜比视界默认 tonemap 到 SDR;音频只保留一条"最正常"的(立体声/默认/AAC 优先),其余音轨全部丢弃(已是立体声 AAC 则直接 copy)。支持批量队列、并发、取消、进度,可**拖拽文件/文件夹**直接入队。
- **检测帧**:帧数(实际/估算) / 名义与计算帧率 / VFR 判定 / 关键帧数量、平均与最大间隔、完整关键帧时间线(可复制);秒级,不解码全片。
- **校验**:内置**规格校验**始终可用、离线可跑,口径对齐 Java 后端 `checkVideoSpec`:时长 5~60 分钟、分辨率短边 720~2160 / 长边 1280~3840(横竖屏均可)、容器总码率 ≥2000 kb/s、帧率按 `帧数÷时长` 在 23~62 FPS;有远程规则时再叠加执行。**离线只影响远程规则**,不影响转码。
- **剪辑**:按开始/结束时间重编码剪辑(沿用 H.264 / 单音轨 / HDR→SDR),**剪辑时长必须大于 5 分钟**;时间支持 `hh:mm:ss`、`mm:ss` 或秒数,输出为 `{name}_clip_{开始}_{结束}.mp4`。

四者互不依赖:只校验不转码可以,转码后再校验可以,也不影响转码链路。

## 文档

- [docs/update-manifest.md](docs/update-manifest.md):自动更新清单接口(服务端返回样例与字段约定)
- [docs/validation-rules-api.md](docs/validation-rules-api.md):校验规则接口与规则类型
- [docs/compliance.md](docs/compliance.md):合规(GPL/ffmpeg 分发、签名、数据与安全)
- [docs/development.md](docs/development.md):开发文档(架构、配置、构建、扩展、排障)

## ffmpeg 二进制来源

启动时按以下顺序解析 `ffmpeg` / `ffprobe`:

1. **环境变量**:`VIDEO_TOOLS_FFMPEG` + `VIDEO_TOOLS_FFPROBE`(完整路径),或 `VIDEO_TOOLS_FFMPEG_DIR`(所在目录);
2. **内嵌**(`embedff` 构建):解压到用户缓存目录;
3. **旁置**:程序同目录或其 `bin/` 下的 `ffmpeg(.exe)` / `ffprobe(.exe)`;
4. **常见安装目录**:macOS `/opt/homebrew/bin`、`/usr/local/bin`、`/opt/local/bin`、`/usr/bin`、`/bin`;Linux `/usr/local/bin`、`/usr/bin`、`/snap/bin`、`/bin`;
5. **PATH**:系统已安装的 ffmpeg。

> macOS 打包(GUI 进程)PATH 极简,通常找不到 `brew install ffmpeg` 装的二进制;第 4 步会自动发现 Homebrew 路径。因此 macOS 默认**不内嵌**(`EMBED_darwin_arm64=0`),直接用用户本机 ffmpeg;也可用上面的环境变量覆盖。

> HDR → SDR 的 tonemap 依赖 ffmpeg 内置 `zscale`(官方全量构建、gyan.dev `full` 构建均包含)。

## 开发与构建

需要 Go 1.25+、Node 18+、以及 [Wails CLI](https://wails.io)(`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)。

```bash
# 开发(热重载)
wails dev

# 生产构建(默认:运行时按 环境变量/旁置/常见目录/PATH 查找 ffmpeg)
wails build
# 产物:build/bin/video-tools.exe
```

前端单独构建:`cd frontend && npm install && npm run build`。

**一键多平台构建(读 `.env`)**:`scripts/build.sh` 按 `BUILD_TARGETS`(默认 **windows/amd64 · linux/amd64 · darwin/arm64**)逐平台处理——有 `FFMPEG_URL_<os>_<arch>` 就下载内嵌、有 `FFMPEG_LOCAL_<os>_<arch>` 就用本地目录、主机平台可复用系统 ffmpeg,否则跳过。`EMBED_<os>_<arch>=0` 表示该平台**不内嵌**(运行期用用户 ffmpeg,默认 darwin);显式给 URL/LOCAL 时仍内嵌。产物在 `dist/`(含 LICENSE/NOTICE/SHA256SUMS)。详见 [docs/development.md](docs/development.md)。

## 内嵌打包(可选,开箱即用)

把**当前平台**的二进制放到 `internal/ffbin/bin/` 后带标签构建:

- Windows:`ffmpeg.exe`、`ffprobe.exe`
- macOS / Linux:`ffmpeg`、`ffprobe`

```bash
wails build -tags embedff
```

多平台发布需在各自系统上、用对应二进制分别构建(建议 `GOOS`/`GOARCH` 各自打包)。

> **授权**:含 `libx264` 的 ffmpeg 属 GPL。对外分发内嵌版本需遵守 GPL(开源你的程序或提供源码)。若要闭源,可改用硬件编码器(`h264_nvenc` / `h264_qsv` / `h264_amf` / `h264_videotoolbox`,程序会自动探测)。

## 校验接口契约(师说开放接口,当前未开放)

- 请求:`GET {BASE}/open/v1/video/validation-rules?scene=classroom`
- 通过 `VIDEO_TOOLS_RULES_URL`(或程序同目录 `.env`)配置 Base,`VIDEO_TOOLS_RULES_SCENE` 改场景(默认 `classroom`);未配置时只用本地缓存规则。

返回声明式规则(客户端解释执行,未知 `type` 自动跳过,便于后端演进):

```json
{
  "version": 3,
  "publishedAt": "2026-12-02T10:00:00Z",
  "scene": "classroom",
  "rules": [
    {"id":"duration","type":"duration_range","level":"error","minSec":60,"maxSec":7200},
    {"id":"res","type":"resolution_min","level":"error","width":1280,"height":720},
    {"id":"vcodec","type":"codec_in","level":"error","stream":"video","allowed":["h264"]},
    {"id":"acount","type":"audio_track_count","level":"error","minTracks":1,"maxTracks":1},
    {"id":"achan","type":"audio_channels_max","level":"warn","max":2},
    {"id":"fps","type":"fps_range","level":"warn","min":15,"max":60},
    {"id":"vfr","type":"not_vfr","level":"warn"}
  ]
}
```

已支持规则类型:`duration_range`、`resolution_min`、`resolution_max`、`codec_in`、`audio_track_count`、`audio_channels_max`、`fps_range`、`not_vfr`。

离线策略:有网拉最新并写缓存;无网用缓存(标注来源为 cache);从未联网时可点界面「载入示例规则」用内置样例跑通校验。

## 自动更新(仅主程序)

更新**只替换主程序 exe**,不动 ffmpeg(旁置/内嵌)。检查/下载失败不影响转码,仅影响更新本身。应用方式:界面下载后可「立即重启安装」或「退出时安装」。

通过环境变量配置更新源(两者可配):

| 变量 | 说明 |
|------|------|
| `VIDEO_TOOLS_UPDATE_SOURCE` | `manifest`(默认)或 `github` |
| `VIDEO_TOOLS_UPDATE_URL` | manifest 源:清单接口地址 |
| `VIDEO_TOOLS_UPDATE_REPO` | github 源:仓库 `owner/repo` |

以上地址/源也可写入**程序同目录的 `.env`**(模板见 [`.env.example`](.env.example));真实环境变量优先,`.env` 不入库。开源使用:复制 `.env.example` 为 `.env` 后填入自己的地址即可,无需改代码。

`scripts/build.sh` 会在构建时把上述三项作为默认值注入产物(运行期仍可覆盖);macOS 产物不注入。GitHub Release 同时附带 `SHA256SUMS` 与 `SHA256SUMS.sha256`,自更新下载时自动校验。

manifest 清单格式(`assets` 以 `osp-arch` 为键,含 `url` / `sha256` / `size`):

```json
{
  "version": "1.2.0",
  "notes": "修复若干问题",
  "assets": {
    "windows-amd64": {"url": "https://.../video-tools.exe", "sha256": "…", "size": 12000000},
    "darwin-arm64":  {"url": "https://.../video-tools",     "sha256": "…", "size": 11000000},
    "linux-amd64":   {"url": "https://.../video-tools",     "sha256": "…", "size": 11000000}
  }
}
```

GitHub 源会自动匹配平台资源;若发布里带 `checksums.txt`/`*.sha256` 则校验哈希。

构建时注入版本号(供检查比较):

```bash
wails build -ldflags "-X main.appVersion=1.2.0"
```

> Windows 下替换正在运行的 exe 依赖"重命名旧文件→写入新文件",因此程序所在目录必须可写(建议装到用户目录,而非 Program Files)。无代码签名时 Windows SmartScreen / macOS Gatekeeper 可能对自更新产物告警。

## 项目结构

```
main.go                 Wails 入口
app.go                  绑定方法(环境/选文件/任务/probe/检测帧/校验)
internal/ffbin          ffmpeg 解析(embedff / sidecar / PATH)+ 解压
internal/probe          ffprobe 解析 + 选轨策略
internal/framedetect    帧数/fps/VFR/关键帧
internal/encode         参数构建(HDR/旋转/音频)+ 输出命名 + 硬件编码探测
internal/runner         批量队列/并发/取消/进度
internal/validate       校验:remote + cache + 声明式规则引擎
internal/update         自更新:版本比较 + manifest/GitHub 源 + 下载校验 + 替换
frontend                Svelte 5 + Vite 界面
docs                    接口契约 / 合规 / 开发文档
```

## 测试

```bash
go test ./...
```

包含纯逻辑单测,以及一个真实 ffmpeg 的端到端冒烟测试(生成双音轨源 → 转码 → 断言输出仅 1 条 h264+立体声;无 ffmpeg 时自动跳过)。

## 许可证

本项目以 **Apache-2.0** 授权,版权归 **师说 (edu.shishuo.tech)**。见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)。

> 说明:随包分发/内嵌的 **ffmpeg 不受本项目 Apache-2.0 覆盖**,按其自身许可证分发(启用 `libx264` 时为 GPL);详见 [docs/compliance.md](docs/compliance.md)。

## CI

[.github/workflows/build.yml](.github/workflows/build.yml) 提供三平台构建矩阵(Windows / Linux / Apple Silicon),打 `v*` 标签自动发布 Release 与 `SHA256SUMS`;内嵌 ffmpeg 通过仓库 Variables `FFMPEG_URL_*` 配置,未配置则回退运行器自带 ffmpeg。
