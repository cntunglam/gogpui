//go:build darwin && !gogpui_devshaders

// Package shaders embeds the Metal shaders.
package shaders

import _ "embed"

// Library is shaders.metal, compiled by "make shaders".
//
//go:embed shaders.metallib
var Library string
