// Command text_wrapper shows long text that wraps, ends with an ellipsis, or is cut off.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/text_wrapper.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const words = "The longest word 你好世界这段是中文，こんにちはこの段落は日本語です in any of the major " +
	"English language dictionaries is pneumonoultramicroscopicsilicovolcanoconiosis, a word that " +
	"refers to a lung disease contracted from the inhalation of very fine silica particles, " +
	"a url https://github.com/zed-industries/zed/pull/35724?query=foo&bar=2, " +
	"specifically from a volcano; medically, it is the same as silicosis."

type textWrapper struct{}

func (*textWrapper) Render(*Window, *Context[textWrapper]) Element {
	short := func() *DivElement { return Div().Border(1).BorderColor(Red).TextEllipsis() }
	long := func(id string, c Color) *DivElement {
		return Div().ID(id).ShrinkNone().TextXl().Border(1).BorderColor(c).OverflowHidden()
	}
	return Div().SizeFull().FlexCol().P(8).Gap(8).Bg(White).
		Child(Div().Flex().ShrinkNone().Gap(8).
			Child(short().Flex().Child(Text("longer text in flex 1"))).
			Child(short().Flex().Child(Text("short flex"))).
			Child(short().OverflowHidden().WFull().Child(Text("A short text in normal div")))).
		Child(long("ellipsis", Blue).Truncate().Child(Text("ELLIPSIS: " + words))).
		Child(long("ellipsis 2", Blue).LineClamp(2).Child(Text("ELLIPSIS 2 lines: " + words))).
		Child(long("cut", Green).TextOverflow("").Child(Text("TRUNCATE: " + words))).
		Child(long("cut 3", Green).TextOverflow("").LineClamp(3).Child(Text("TRUNCATE 3 lines: " + words))).
		Child(long("no wrap", Black).NoWrap().Child(Text("NOWRAP: " + words))).
		Child(Div().ID("all").TextXl().WFull().Child(Text(words)))
}

func newTextWrapper(*Window, *Context[textWrapper]) textWrapper { return textWrapper{} }

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Text Wrapper", size, newTextWrapper) }
