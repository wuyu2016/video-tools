# 视频校验规则接口 · 服务端约定

客户端「校验」按钮联网拉取一套**声明式规则**,对**本地真实文件**逐条判定(不上传视频,只下载规则)。校验与转码互相独立:离线只影响校验,不影响转码。

- 客户端实现:[`internal/validate/`](../internal/validate)(`remote.go` 拉取/缓存、`engine.go` 判定、`rules.go` 默认样例)
- 配置:`VIDEO_TOOLS_RULES_URL=https://api.example.com`(Base,不含路径;可写入程序同目录 `.env`),`VIDEO_TOOLS_RULES_SCENE` 可改场景(默认 `classroom`)

## 1. 请求

```
GET {BASE}/open/v1/video/validation-rules?scene=classroom
```

| 参数 | 说明 |
|------|------|
| `scene` | 业务场景,当前固定 `classroom` |

- 仅当返回 `200` 且 `rules` 非空时采用远端规则并写缓存;否则回退本地缓存。
- Base 未配置时:只用本地缓存(无网纯离线)。
- 建议 `Content-Type: application/json; charset=utf-8`。

## 2. 响应样例

```json
{
  "version": 3,
  "publishedAt": "2026-12-02T10:00:00Z",
  "scene": "classroom",
  "rules": [
    {"id":"duration","type":"duration_range","level":"error","minSec":60,"maxSec":7200,"message":"时长需在 1 分钟到 2 小时之间"},
    {"id":"res","type":"resolution_min","level":"error","width":1280,"height":720,"message":"分辨率不低于 1280x720"},
    {"id":"vcodec","type":"codec_in","level":"error","stream":"video","allowed":["h264"],"message":"视频编码需为 H.264"},
    {"id":"acount","type":"audio_track_count","level":"error","minTracks":1,"maxTracks":1,"message":"仅允许一条音轨"},
    {"id":"achan","type":"audio_channels_max","level":"warn","max":2,"message":"建议音频为立体声"},
    {"id":"fps","type":"fps_range","level":"warn","min":15,"max":60,"message":"帧率建议 15-60"},
    {"id":"vfr","type":"not_vfr","level":"warn","message":"建议使用恒定帧率"}
  ]
}
```

## 3. 顶层字段

| 字段 | 类型 | 说明 |
|------|------|------|
| `version` | int | 规则版本号,界面显示 `v{version}` |
| `publishedAt` | string | 发布时间(RFC3339) |
| `scene` | string | 场景标识 |
| `rules` | array | 规则列表(为空的响应会被视为无效,回退缓存) |

## 4. 规则(Rule)字段

| 字段 | 适用类型 | 说明 |
|------|----------|------|
| `id` | 全部 | 规则唯一标识 |
| `type` | 全部 | 见 §5 |
| `level` | 全部 | `error`(不通过=失败)或 `warn`(仅告警) |
| `message` | 全部 | 失败时的提示语(会与具体数值一起展示) |
| `stream` | `codec_in` | `video` 或 `audio` |
| `allowed` | `codec_in` | 允许的编码列表 |
| `minSec` / `maxSec` | `duration_range` | 时长范围(秒);`maxSec<=0` 表示不限上界 |
| `min` / `max` | `fps_range` | 帧率范围;`max<=0` 表示不限上界 |
| `width` / `height` | `resolution_min` / `resolution_max` | 分辨率阈值 |
| `minTracks` / `maxTracks` | `audio_track_count` | 音轨数范围;`0` 表示该侧不限 |
| `max` | `audio_channels_max` | 选定音轨的最大声道数 |

> 客户端**忽略未知字段**;新增字段向后兼容。

## 5. 支持的规则类型

| type | 判定 | 依据 |
|------|------|------|
| `duration_range` | `minSec ≤ 时长 ≤ maxSec` | 容器时长 |
| `resolution_min` | 宽≥`width` 且 高≥`height` | 视频流 |
| `resolution_max` | 宽≤`width` 且 高≤`height`(`0` 表示该维不限) | 视频流 |
| `codec_in` | `stream` 对应流编码 ∈ `allowed` | `video`→视频编码;`audio`→**被选中那条**音频编码 |
| `audio_track_count` | `minTracks ≤ 音轨数 ≤ maxTracks` | 音频流数量 |
| `audio_channels_max` | 被选中音频声道数 ≤ `max` | 被选中音频 |
| `fps_range` | `min ≤ 帧率 ≤ max` | 帧率 |
| `not_vfr` | 非可变帧率(VFR)则通过 | 帧率判定 |

**未知 `type`**:标记为 `skip`(跳过,不计入通过/失败),便于服务端先行下发新规则、客户端后续再支持。

> `audio` 相关规则均针对「客户端会保留的那条最正常音轨」(立体声/默认/AAC 优先),与转码策略一致。校验**原始文件**时,若其仍是 HEVC/多音轨,`vcodec`/`acount` 等规则理应不通过——这正提示用户"先转码,再校验产物"。

## 6. 判定与结果

- 每条规则结果 `status`:`pass` / `fail` / `warn` / `skip`;
- `level=error` 且不满足 → `fail`,`errorCount++`;
- `level=warn` 且不满足 → `warn`,`warnCount++`;
- 报告 `passed = (errorCount == 0)`(warn 不影响通过);
- 报告包含 `version` / `fetchedAt` / `results[]`(每条含 `ruleId`、`type`、`status`、`message`)。

## 7. 离线与缓存

- 缓存文件:`<UserCacheDir>/video-tools/rules.json`(Windows `%LocalAppData%\video-tools`,macOS `~/Library/Caches`,Linux `~/.cache`),内容为 `{fetchedAt, ruleset}`。
- 拉取成功即覆盖缓存;无网/非 200/解析失败 → 使用缓存(界面标注来源 `cache`)。
- 从未联网且无缓存 → 校验不可用;界面提供「载入示例规则」(内置 `DefaultRuleset`)便于离线跑通。
- 更新检查失败不影响校验;校验失败更不影响转码。

## 8. 安全与隐私

- 建议 HTTPS;客户端不校验规则签名(预留)。
- **不上传任何视频内容**;仅发出一次规则拉取请求(带 `scene` 参数)。
- 规则决定"是否通过",不改变转码行为(校验不阻断转码)。

## 9. 契约变更建议

- 新增规则类型:服务端可先下发,老客户端会 `skip`,不阻塞。
- 删除/重命名字段属破坏性变更,请提升 `version` 并同步客户端。
- 客户端新增支持某规则类型后,旧规则数据的语义不应改变。
