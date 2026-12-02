# ffmpeg/ffprobe 二进制放置目录

把当前平台的二进制放到本目录,再用 `-tags embedff` 构建即可静态内嵌:

- Windows: `ffmpeg.exe`、`ffprobe.exe`
- macOS / Linux: `ffmpeg`、`ffprobe`

不带 `embedff` 标签构建时,程序按以下顺序查找:程序旁的 `bin/` → PATH。

> 注意:含 libx264 的 ffmpeg 为 GPL。对外分发内嵌版本需遵守 GPL(开源或提供源码)。
