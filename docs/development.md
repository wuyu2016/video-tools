# 开发文档

面向维护者:讲清架构、包职责、配置、构建、测试与常见扩展点。

## 1. 技术栈

- 后端:Go 1.25+(实际用 1.26 验证),`CGO_ENABLED=0`,通过 `os/exec` 调用 ffmpeg/ffprobe。
- 桌面框架:[Wails v2](https://wails.io)(WebView2 / WKWebView / WebKitGTK)。
- 前端:Svelte 5(runes)+ Vite 7 + TypeScript。

## 2. 目录与包职责

```
main.go                 Wails 入口(窗口参数、绑定 App)
app.go                  绑定层:环境、选文件、任务、probe、检测帧、校验、更新、配置持久化
internal/ffbin          解析 ffmpeg/ffprobe(env → embedff → 旁置 → 常见目录 → PATH),内嵌解压
internal/probe          ffprobe JSON 解析;选轨策略 SelectBestAudio;类型 MediaInfo/VideoStream/AudioStream
internal/framedetect    帧数/计算帧率/VFR/关键帧时间线与间隔
internal/encode         ffmpeg 参数构建、HDR tonemap、输出命名、硬件编码探测;Settings
internal/clip           剪辑时间解析(hh:mm:ss/mm:ss/秒)与窗口校验(必须 > 5 分钟)
internal/runner         批量队列、并发、取消、进度解析;Job
internal/validate       校验:remote(拉取/缓存)+ engine(声明式规则)+ spec(内置规格,对齐 Java checkVideoSpec)+ rules(类型/示例)
internal/update         自更新:版本比较、manifest/GitHub 源、下载+sha256、替换 exe
frontend/               Svelte 界面(src/App.svelte 为主)
docs/                   文档(本目录)
```

**依赖方向(重要约束)**

```
app ──▶ runner / probe / framedetect / encode / validate / update / ffbin
runner ──▶ probe / encode / ffbin            (不依赖 validate / update)
validate ──▶ probe / framedetect             (不依赖 runner)
update ──▶ (标准库)
```

`runner` **不得** import `validate`/`update`——保证"校验/更新整体不可用也不影响转码"。新增依赖前先核对该约束。

## 3. 三大功能数据流

**转码**
```
选择文件 → runner.Add(排队) → Start:
  probe(MediaInfo) → encode.BuildArgs → exec ffmpeg(-progress pipe:1)
  → 解析进度 job:update → 完成/失败
```
- 音频:只 `-map` 一条最正常音轨,其余丢弃;HDR 默认 tonemap;旋转交给 ffmpeg 自动处理。

**检测帧**
```
probe(MediaInfo) → framedetect.Detect(ffprobe -skip_frame nokey) → FrameReport
```
秒级,不解码全片;报告包含实际/估算帧数、名义/平均/计算帧率、VFR、关键帧数量与平均/最大间隔、完整关键帧时间点。

**校验**(独立)
```
spec.CheckSpec(内置:时长/分辨率/码率/帧率, 对齐 Java checkVideoSpec)
  + remote.Fetch(远端→失败回退缓存) → engine.Evaluate(逐条远程规则)
  → 合并 Report(离线时仅内置规格)
```
对目标文件 probe(+framedetect);内置规格校验始终执行,远程规则可用与否只影响叠加部分。

**自更新**(独立)
```
CheckUpdate(manifest|github) → 比较版本 → Download(流式+sha256)
  → Apply(改名旧 exe→写新 exe→重启/退出生效)
```

## 4. 配置(.env / 环境变量)

配置来源:**真实环境变量 > 程序同目录或运行目录(cwd)下的 `.env`**。`.env` 由 [`internal/config`](../internal/config/dotenv.go) 在 `main` 启动时加载,且**不覆盖已存在的变量**。开源仓库提供 [`.env.example`](../.env.example),复制为 `.env` 即可;`.env` 已被 `.gitignore` 忽略。

| 变量 | 用途 | 缺省 |
|------|------|------|
| `VIDEO_TOOLS_APP_TITLE` | 窗口/界面标题 | `师说转码校验工具` |
| `VIDEO_TOOLS_RULES_URL` | 校验规则 Base(不含路径) | 空 → 仅用本地缓存 |
| `VIDEO_TOOLS_RULES_SCENE` | 校验场景 | `classroom` |
| `VIDEO_TOOLS_UPDATE_SOURCE` | `manifest` / `github` | `manifest` |
| `VIDEO_TOOLS_UPDATE_URL` | manifest 清单地址 | 空 → 未配置 |
| `VIDEO_TOOLS_UPDATE_REPO` | GitHub `owner/repo` | 空 |

> 构建时注入:[`scripts/build.sh`](../scripts/build.sh) 会把 `VIDEO_TOOLS_UPDATE_SOURCE/URL/REPO` 以 `-ldflags` 写入产物作为默认值;运行期环境变量/`.env` 仍优先。macOS 不注入(产物为 `.app.zip`,暂不支持自更新)。CI 默认注入 `github` + 当前仓库,可用仓库 Variables `VIDEO_TOOLS_UPDATE_SOURCE` / `VIDEO_TOOLS_UPDATE_URL` / `VIDEO_TOOLS_UPDATE_REPO` 覆盖。

本地文件(均在用户目录):

- 规则缓存:`<UserCacheDir>/video-tools/rules.json`
- 转码设置:`<UserConfigDir>/video-tools/config.json`
- 内嵌 ffmpeg 解压:`<UserCacheDir>/video-tools/bin/<version>/`
- 更新暂存:`<TempDir>/video-tools-update-*`,替换后保留 `<exe>.old`

契约细节见 [update-manifest.md](./update-manifest.md)、[validation-rules-api.md](./validation-rules-api.md)。

## 5. 构建与运行

前置:Go 1.25+、Node 18+、Wails CLI、ffmpeg(开发态可走 PATH)。

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest

wails dev        # 热重载
wails build      # 生产构建 → build/bin/video-tools.exe
```

**内嵌 ffmpeg(开箱即用)**

```bash
# 1) 把当前平台二进制放到 internal/ffbin/bin/
#    Windows: ffmpeg.exe ffprobe.exe ; 其它: ffmpeg ffprobe
# 2) 带标签构建(每平台各自构建)
wails build -tags embedff
```

**注入版本号**(供自更新比较):

```bash
wails build -ldflags "-X main.appVersion=1.3.0"
```

**多平台一键构建(读 `.env`)**

```bash
bash scripts/build.sh              # 按 BUILD_TARGETS;缺省=windows/amd64 linux/amd64 darwin/arm64
DRY_RUN=1 bash scripts/build.sh    # 只打印计划,不编译
```

相关 `.env` 键:`APP_VERSION`、`BUILD_TARGETS`、`FFMPEG_URL_<os>_<arch>`(下载内嵌)、`FFMPEG_LOCAL_<os>_<arch>`(本地目录)、`EMBED_<os>_<arch>`(是否内嵌,默认 1;显式 URL/LOCAL 时仍内嵌)、`VIDEO_TOOLS_UPDATE_*`(作为更新源默认值注入,仅非 darwin)。逐个目标:有下载地址/本地目录/主机系统 ffmpeg 才构建,否则跳过;`EMBED_<os>_<arch>=0` 时直接不内嵌、不带 `embedff` 标签(运行期用用户 ffmpeg)。产物在 `dist/`(含 LICENSE/NOTICE/SHA256SUMS/SHA256SUMS.sha256)。构建前后会备份并恢复 `internal/ffbin/bin/`,避免污染仓库。

> **macOS**:Homebrew 装的是动态链接 ffmpeg,内嵌后不可跨机分发,故默认 `EMBED_darwin_arm64=0`;运行时 `ffbin` 会自动发现 `/opt/homebrew/bin` 等目录(见 README「ffmpeg 二进制来源」),也可用 `VIDEO_TOOLS_FFMPEG` / `VIDEO_TOOLS_FFPROBE` / `VIDEO_TOOLS_FFMPEG_DIR` 覆盖。

> darwin/linux 的 Wails 构建依赖各自原生工具链,通常需在对应系统或 CI 矩阵上运行;在 Windows 上跨编 *nix 目标一般会失败,脚本会记录并跳过。

**CI 构建矩阵**:[`.github/workflows/build.yml`](../.github/workflows/build.yml) 在 `windows-latest` / `ubuntu-24.04` / `macos-15` 上分别构建 `windows/amd64`、`linux/amd64`、`darwin/arm64`,产物上传为 artifact;打 `v*` 标签时自动创建 GitHub Release。矩阵中 `embed` 字段决定各平台是否内嵌(macOS 为 0,不内嵌、不安装 ffmpeg);仓库 **Variables** 可配置 `FFMPEG_URL_WINDOWS_AMD64` / `FFMPEG_URL_LINUX_AMD64` / `FFMPEG_URL_DARWIN_ARM64` 指定内嵌 ffmpeg(未配置则回退安装运行器自带 ffmpeg 用于内嵌)。Linux 用 WebKitGTK 4.1,工作流已通过 `WAILS_TAGS=webkit2_41` 传入。

**国内网络**:Go 用 `GOPROXY=https://goproxy.cn,direct`;npm 用 `npm_config_registry=https://registry.npmmirror.com`。

> 前端 `vite` 固定在 `^7`:`@sveltejs/vite-plugin-svelte@6` 的 peer 要求为 vite 6/7,vite 8 会安装失败。

## 6. 测试

```bash
go test ./...          # 全部
go test ./internal/encode/ -run Integration -v   # 真实 ffmpeg 端到端
```

- 纯逻辑单测:probe 解析/选轨、encode 参数、validate 规则、runner 工具、update(httptest 模拟清单/下载/sha256)。
- `internal/encode/integration_test.go`:用真实 ffmpeg 生成"5.1 + 立体声"源 → 转码 → 断言输出仅 1 条 h264+立体声;无 ffmpeg 时 `t.Skip`。
- `app_test.go`:无界面验证 `startup` 解析 ffmpeg、载入示例规则后离线校验。

## 7. 常见扩展点

**新增校验规则类型**
1. 在 [`internal/validate/engine.go`](../internal/validate/engine.go) 的 `checkRule` 增加 `case "<type>"`,返回 `(ok, detail, skip)`;
2. 若需新字段,扩展 [`internal/validate/rules.go`](../internal/validate/rules.go) 的 `Rule`;
3. 更新 [validation-rules-api.md](./validation-rules-api.md) 的类型表与样例;
4. 建议在 `engine_test.go` 补用例。

**新增更新源**
1. 实现 `update.Provider` 接口(`Latest(ctx) (*Release, error)`),参考 [`internal/update/provider.go`](../internal/update/provider.go);
2. 在 `update.New` 的 `switch` 里注册新 source;
3. 文档补对应配置方式。

**调整"最正常音轨"策略**
- 改 [`internal/probe/probe.go`](../internal/probe/probe.go) 的 `audioScore`(立体声 > 默认 > AAC > 码率);
- 同步更新 README 的"音频策略"与 `encode.BuildArgs` 的 copy/转码分支(依据 `IsCopySafeAudio`)。

**调整 HDR / 编码参数**
- [`internal/encode/encode.go`](../internal/encode/encode.go):`tonemapChain`、`-pix_fmt`、码率/CRF、缩放、`+faststart`。
- HDR tonemap 依赖 ffmpeg 的 `zscale`。

**新增绑定方法(暴露给前端)**
- 在 `App` 上新增导出方法 → `wails build` 会重新生成 `frontend/wailsjs` 绑定;
- 前端用 `import * as api from '../wailsjs/go/main/App.js'` 调用;
- 异步进度用 `wruntime.EventsEmit` + 前端 `EventsOn`。

**新增子进程调用**
- 任何 `exec.Command` / `exec.CommandContext` 启动的控制台程序(ffmpeg/ffprobe 等)都要在 `Start()` 前调用 `proc.HideWindow(cmd)`,否则 GUI 程序在 Windows 会弹出黑框。GUI 程序(如 explorer)不要加,以免隐藏其窗口。

## 8. 排障

| 现象 | 排查 |
|------|------|
| 界面显示"ffmpeg 未就绪" | 未内嵌且环境变量/旁置/常见目录/PATH 都没有 ffmpeg/ffprobe;装到 PATH 或设 `VIDEO_TOOLS_FFMPEG_DIR` |
| HDR 转码报错(zscale) | 所用 ffmpeg 未编入 `zscale`;换全量构建或改「保留 10-bit」 |
| 前端 `not exported ... App.js` | wailsjs 绑定过期;执行 `wails build`(会重新生成) |
| `npm install` peer 冲突 | vite 必须 `^7`(见 §5) |
| 更新安装失败"目录不可写" | 程序装在受保护目录;改用户目录或以提权安装 |
| 自更新后仍旧版本 | 检查清单 `version` 是否大于当前;`sha256` 是否匹配;是否点"重启安装" |
| 校验/转码时弹出 cmd/黑框 | 子进程未隐藏控制台;所有 `exec.Command(ffmpeg/ffprobe...)` 需 `proc.HideWindow(cmd)`(见 [`internal/proc`](../internal/proc)) |
| 校验一直"不可用" | `VIDEO_TOOLS_RULES_URL` 未配且无缓存;点「载入示例规则」或联网 |
| 中文/空格路径 | 统一用 `exec.Command` 传参(勿拼字符串),已处理;如仍有问题附路径反馈 |

## 9. 版本与常量

- 当前版本:`var appVersion = "0.1.0"`(`-ldflags -X main.appVersion=...` 注入);
- 校验场景:`const validateScene = "classroom"`([`app.go`](../app.go));
- ffmpeg 解析顺序与内嵌标签:见 [`internal/ffbin/ffbin.go`](../internal/ffbin/ffbin.go)。
