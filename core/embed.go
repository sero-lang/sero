// Package core embeds the lm standard library (.x modules) into the binary
// so standalone executables and scripts run from any directory without needing
// the lm source tree on disk.
package core

import "embed"

// FS holds all embedded core/*.x and core/*/*.x module source files.
//
//go:embed *.x */*.x
var FS embed.FS
