# 自动更新清单接口 · 服务端约定

客户端通过 HTTP 拉取一个 JSON **清单(manifest)**,据此判断是否有新版本、下载并校验、替换主程序。**只更新主程序 exe**,不涉及 ffmpeg(旁置/内嵌)。

- 客户端实现:[`internal/update/provider.go`](../internal/update/provider.go)(`manifestProvider`)、[`internal/update/update.go`](../internal/update/update.go)
- 更新源配置:`VIDEO_TOOLS_UPDATE_SOURCE=manifest` + `VIDEO_TOOLS_UPDATE_URL=<本接口地址>`(可写入程序同目录 `.env`),见 [development.md §4](./development.md)

## 1. 请求

```
GET {VIDEO_TOOLS_UPDATE_URL}
```

- 客户端**原样请求配置的 URL**,不追加任何 query 参数。
- 若需区分渠道(如 `stable`/`beta`),把渠道写进 URL,例如
  `https://api.example.com/open/v1/video/updates?channel=stable`。
- 推荐**一个清单覆盖所有平台**(用 `assets` 按平台键区分),而不是每个平台一个地址。
- 协议必须是 **HTTPS**;`Content-Type: application/json; charset=utf-8`。
- 客户端使用默认 `http.Client`,**不支持条件请求**(不发 `If-None-Match`)。建议 `Cache-Control: no-store` 或很短 `max-age`,避免拿到旧版本。

## 2. 响应样例

```json
{
  "schemaVersion": 1,
  "version": "1.3.0",
  "notes": "修复 HDR tonemap 偏色；优化批量队列",
  "pubDate": "2026-12-02T10:00:00Z",
  "channel": "stable",
  "assets": {
    "windows-amd64": {
      "url": "https://cdn.example.com/video-tools/1.3.0/video-tools-windows-amd64.exe",
      "sha256": "9f2c1a7be4d0c3f1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f70819",
      "size": 11811123
    },
    "darwin-arm64": {
      "url": "https://cdn.example.com/video-tools/1.3.0/video-tools-darwin-arm64",
      "sha256": "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f70819a2b3c4d5e6f7081",
      "size": 10999812
    },
    "darwin-amd64": {
      "url": "https://cdn.example.com/video-tools/1.3.0/video-tools-darwin-amd64",
      "sha256": "…64 位十六进制…",
      "size": 11234567
    },
    "linux-amd64": {
      "url": "https://cdn.example.com/video-tools/1.3.0/video-tools-linux-amd64",
      "sha256": "…64 位十六进制…",
      "size": 11011223
    }
  }
}
```

## 3. 字段约定

### 顶层字段

| 字段 | 类型 | 必填 | 说明 |
|------|------|:---:|------|
| `version` | string | ✅ | 最新版本号。允许带 `v` 前缀;客户端按 `.` 分段取数字比较(见 §5) |
| `notes` | string | — | 更新说明,展示在界面横幅 |
| `assets` | object | ✅ | 平台资源表,键为 `osp-arch`(见 §4) |
| `schemaVersion` | int | — | 契约版本,保留;客户端当前忽略 |
| `pubDate` | string | — | 发布时间(RFC3339),保留 |
| `channel` | string | — | 渠道,保留;客户端当前忽略(请用 URL 区分) |
| `mandatory` | bool | — | 是否强制更新,保留;**客户端当前不强制** |
| `minAppVersion` | string | — | 允许升级的最低当前版本,保留;当前未启用 |
| `signature` | string | — | 清单签名,保留;当前未校验(预留) |

### `assets[<key>]` 字段

| 字段 | 类型 | 必填 | 说明 |
|------|------|:---:|------|
| `url` | string | ✅ | 该平台安装包下载地址(HTTPS 直链) |
| `sha256` | string | ⭐强烈建议 | 下载文件的小写十六进制 sha256(64 位)。**客户端校验**:提供了就强制比对,不匹配则丢弃并报错;为空则跳过校验 |
| `size` | int | — | 字节数。用于下载进度/ETA;缺省时用响应的 `Content-Length` |

> 安全建议:生产环境 `sha256` **必须**提供,并保证其与 `url` 指向的字节一致。

## 4. 平台键(assets 的 key)

键 = `GOOS-GOARCH`:

| 键 | 平台 |
|----|------|
| `windows-amd64` | Windows 64 位 |
| `windows-arm64` | Windows ARM64(如构建) |
| `darwin-amd64` | macOS Intel |
| `darwin-arm64` | macOS Apple Silicon |
| `linux-amd64` | Linux 64 位 |
| `linux-arm64` | Linux ARM64 |

客户端只取**当前运行平台**对应的键;缺失该键会返回错误「更新清单缺少平台资源: xxx」。可只填实际发布的平台。

## 5. 版本比较规则

- 先去掉首尾空白与可选前缀 `v`;
- 按 `.` 分段,每段取**前导数字**后逐段比较(`1.0.10 > 1.0.9`);
- 段数不同时短的一方缺失段按 `0` 处理(`1.0` == `1.0.0`);
- 仅当 `latest > current` 才提示更新;**当前不支持降级**(若需回退,请发布一个更高的版本号)。

## 6. 下载与校验流程(客户端)

1. `GET` 清单 → 选 `assets[GOOS-GOARCH]`;
2. 下载 `url` 到系统临时目录,边下边算 sha256,进度通过 `update:progress` 事件推送;
3. `sha256` 存在则比对,不一致 → 删除临时文件并报错;
4. 应用更新:把当前 exe 改名为 `*.old` → 写入新文件(失败自动回滚)→ 依用户选择「立即重启」或「退出时安装」。
5. 目录不可写(如 Program Files)时替换失败并保留原程序。

## 7. 错误与降级

| 情况 | 客户端行为 |
|------|-----------|
| 非 200 | 检查失败,展示错误;转码/校验不受影响 |
| JSON 解析失败 / 缺平台键 | 检查失败 |
| 下载中断 / sha256 不匹配 | 下载失败,不替换 |
| 目录不可写 | 安装失败,原程序保持 |

> 与校验规则不同,**更新清单不做本地缓存**:离线时检查更新直接失败,但不影响任何离线功能。

## 8. 兼容与演进

- 客户端**忽略未知字段**,服务端可安全新增字段(`mandatory`/`signature` 等为预留)。
- **不要**重命名 `assets` 的键或删除正在使用的字段(破坏性变更)。
- 契约大改时提升 `schemaVersion`。

## 9. 备选:GitHub Releases 源

配置 `VIDEO_TOOLS_UPDATE_SOURCE=github` + `VIDEO_TOOLS_UPDATE_REPO=owner/repo` 时,客户端读取 `releases/latest`:

- 版本取 `tag_name`;
- 资源匹配按文件名包含的令牌:
  - OS:`windows`/`win`、`darwin`/`macos`/`osx`/`mac`、`linux`
  - 架构:`amd64`/`x86_64`/`x64`、`arm64`/`aarch64`、`386`/`i386`/`x86`
- 若发布内含名为 `*checksum*`、`*.sha256`、`*.sha256sum` 的校验文件,客户端会从中解析 `hash  filename` 行做校验。

发布资源命名示例:`video-tools-windows-amd64.exe`、`video-tools-darwin-arm64`、`video-tools-linux-amd64`。

## 10. 快速自测

```bash
curl -s "https://api.example.com/open/v1/video/updates?channel=stable" | jq '.version, .assets | keys'
```

发布发布前自检清单:

- [ ] `version` 比线上旧版更大
- [ ] 当前所有目标平台的 `assets` 键齐全
- [ ] 每个 `url` 可匿名 HTTPS 下载
- [ ] 每个 `sha256` 与实际文件一致(`sha256sum file`)
- [ ] 清单响应 `Cache-Control` 合理
