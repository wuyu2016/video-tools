//go:build embedff

// This file is only compiled with -tags embedff. It embeds whatever is placed in
// ./bin (the current platform's ffmpeg/ffprobe). For multi-platform releases,
// build each target on the matching OS with the right binaries in ./bin.
package ffbin

import (
	"embed"
	"io/fs"
)

//go:embed bin
var embedFS embed.FS

func init() {
	if sub, err := fs.Sub(embedFS, "bin"); err == nil {
		embeddedBinFS = sub
	}
}
