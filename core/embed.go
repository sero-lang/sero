// Package core embeds the sero standard library (.sr modules) into the binary
// so standalone executables and scripts run from any directory without needing
// the sero source tree on disk.
package core

import "embed"

// FS holds all embedded core/*.sr and core/*/*.sr module source files.
//
//go:embed *.sr */*.sr
var FS embed.FS
