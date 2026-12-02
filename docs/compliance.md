# 合规文档

本工具会**调用/分发 ffmpeg**,并对**主程序做自更新**,分发前请按本文核对许可、签名、数据与安全事项。本文为工程提示,不构成法律意见;正式商用请法务复核。

## 1. 交付形态

| 形态 | 说明 | 影响 |
|------|------|------|
| 旁置 ffmpeg | 程序与 `ffmpeg(.exe)`/`ffprobe(.exe)` 一起分发,运行时按"旁置 bin/ → PATH"查找 | 二者为独立文件 |
| 内嵌 ffmpeg(`-tags embedff`) | 二进制被打进主程序,首次运行解压到缓存再 **exec 调用** | 体积大;仍以子进程调用,不链接进主程序 |
| 依赖系统 PATH | 不随包分发 ffmpeg,由用户自行安装 | 体积最小,但非开箱即用 |

关键事实:**本项目 Go 侧 `CGO_ENABLED=0`,从不把 libx264 静态链接进主程序;ffmpeg 始终作为独立可执行程序被调用。**

## 2. 第三方许可清单

| 组件 | 许可(以各仓库 LICENSE 为准) | 说明 |
|------|------|------|
| Wails v2 | MIT | 桌面框架 |
| Svelte / Vite / TypeScript | MIT | 前端构建 |
| ffmpeg(默认构建) | LGPL-2.1-or-later | 不含 `--enable-gpl` 时 |
| ffmpeg(启用 `--enable-gpl` + `--enable-libx264`) | **GPL-2.0-or-later** | 官方/gyan `full` 构建属于此类 |
| libx264 | **GPL-2.0-or-later**(或商业授权) | H.264 软件编码器 |
| zimg(zscale 滤镜) | 依上游 LICENSE(BSD 系) | HDR tonemap 依赖 |
| openh264(可选替代) | BSD-2-Clause | 思科,含其专利/二进制分发条款 |

> 判定你手上 ffmpeg 是否 GPL:`ffmpeg -version` / `ffmpeg -buildconf`,看是否含 `--enable-gpl`、`--enable-libx264`。

## 3. GPL 义务(分发含 x264 的 ffmpeg 时)

若随包分发 **GPL 版 ffmpeg**,你需要:

1. 随附 ffmpeg 的 **LICENSE(GPL-2.0)** 文本与版权声明;
2. 提供**对应源码**或**书面要约**(指向你构建所用源码,含构建脚本/配置);
3. 不改动/不附加额外限制其 GPL 权利;
4. 记录**版本与构建来源**(便于追溯)。

**关于"你的程序是否也要 GPL":** 本项目通过**独立进程**调用 ffmpeg(即便内嵌也是解压后 exec),不链接其库,通常按"聚合/独立程序"处理,主程序可不被传染为 GPL;但这是有争议的边界,**正式分发请法务确认**,并保持"仅通过进程边界交互、不静态链接 GPL 库"的设计。

## 4. 想规避 GPL 的选项

- **硬件编码**:`h264_nvenc` / `h264_qsv` / `h264_amf` / `h264_videotoolbox`(程序已自动探测,界面可选),配合 **LGPL 版 ffmpeg**(不带 `--enable-gpl`);
- **openh264**:BSD,但受思科专利/二进制分发条款约束;
- 自建 LGPL-only ffmpeg 构建(去掉 x264、x265 等 GPL 组件),H.264 走硬件或 openh264。

> 注意:去掉 x264 后,纯软件 H.264(libx264)不可用;需确保目标机器支持相应硬件编码。

## 5. 代码签名与公证

| 平台 | 建议 |
|------|------|
| Windows | Authenticode 签名(exe 与更新产物);否则 SmartScreen 告警 |
| macOS | Developer ID 签名 + `notarytool` 公证;`.app` 自更新需处理 bundle 与签名一致性 |
| Linux | 提供 `.deb`/`.rpm`/AppImage 并附校验和 |

自更新下载的**新 exe 也应带签名**;否则用户每次更新都会触发系统安全提示。

## 6. 自动更新安全

- 必须 **HTTPS**;清单中 `sha256` 应**必填**,客户端会强制校验;
- 更新包落地系统临时目录,校验通过才替换;替换采用"改名旧文件→写新文件,失败回滚",并保留 `*.old` 备份;
- 更新只替换**主程序**,不触碰 ffmpeg;
- 程序目录需可写(建议装到用户目录,而非 Program Files),否则替换失败并保留原程序;
- 保留增强项:对清单做**签名校验**(字段 `signature` 已预留,当前未启用)。

## 7. 数据、隐私与网络请求

本工具**不上传用户视频内容**。对外网络请求仅:

| 时机 | 请求 | 携带数据 |
|------|------|----------|
| 校验 | `GET {RULES_BASE}/open/v1/video/validation-rules?scene=...` | 仅 `scene`;视频在**本地**分析 |
| 检查更新 | `GET {UPDATE_URL}` 或 `GET api.github.com/.../releases/latest` | 无用户数据 |
| 下载更新 | `GET <asset url>` | 无用户数据 |

- **无遥测**、无埋点、无账号体系;
- 规则/配置缓存位置:`<UserCacheDir>/video-tools`、`<UserConfigDir>/video-tools`(仅本地);
- 不内置任何密钥;服务地址通过 `.env`(程序同目录)或真实环境变量配置,`.env` 不入库。

## 8. 分发前检查清单

- [ ] 明确交付形态(旁置 / 内嵌 / PATH),据此准备许可材料
- [ ] 附 ffmpeg LICENSE 与源码要约(若为 GPL 构建)
- [ ] 记录 ffmpeg 版本、构建参数、来源
- [ ] 主程序与更新产物签名(Windows/macOS)
- [ ] 更新清单启用 HTTPS + `sha256`
- [ ] 安装目录可写(或在提权/安装器阶段处理)
- [ ] 校验/更新 Base 地址在部署环境正确配置
- [ ] 保留第三方许可汇总(NOTICE)与 SBOM(可选:`go version -m`、`npm ls`)
