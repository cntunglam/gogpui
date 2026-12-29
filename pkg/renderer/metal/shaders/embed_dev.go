//go:build darwin && gogpui_devshaders

// Package shaders embeds the Metal shaders.
package shaders

import _ "embed"

// Source is compiled by macOS when a renderer is created.
//
//go:embed shaders.metal
var Source string
