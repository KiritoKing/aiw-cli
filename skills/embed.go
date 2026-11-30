package skills

import "embed"

// Files is the build-time AIW skill snapshot used by the bundled fallback.
//
//go:embed aiw-init aiw-reference aiw-context
var Files embed.FS
