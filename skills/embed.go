package skills

import "embed"

// Files is the build-time AIW skill snapshot used by the bundled fallback.
//
//go:embed aiw-init aiw-reference aiw-context aiw-archive-session
var Files embed.FS
