// Package pascal provides project-owned guest sources to native and WebAssembly builds.
package pascal

import _ "embed"

// CommandSource is the same ASCII command interpreter that can be opened in VP.
//
//go:embed PMCMD.PAS
var CommandSource string
