# 文档索引

本目录维护 video-tools 的设计与运维文档,便于长期维护。

| 文档 | 内容 |
|------|------|
| [update-manifest.md](./update-manifest.md) | 自动更新清单接口:**服务端返回样例与字段约定** |
| [validation-rules-api.md](./validation-rules-api.md) | 视频校验规则接口:返回样例、规则类型、离线缓存策略 |
| [compliance.md](./compliance.md) | 合规文档:GPL/ffmpeg 分发、第三方许可、签名、数据与安全 |
| [development.md](./development.md) | 开发文档:架构、包职责、配置、构建、扩展点、排障 |

> 约定:服务端契约以 `docs/` 为准;客户端实现位于 `internal/` 下对应包。契约变更请同步本文档与 README。
