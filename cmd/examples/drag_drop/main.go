// Command drag_drop shows three boxes to drag onto a target, which also takes files
// from Finder.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/drag_drop.rs.
package main

import (
	"fmt"
	"path/filepath"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

type item struct {
	number int
	color  Color
}

type board struct {
	dropped *item
	files   FilePaths
}

func newBoard(*Window, *Context[board]) board { return board{} }

// preview shows an item with its center at the mouse.
func preview(i item, grabbed scene.Point, _ *Window, _ *App) Element {
	const w, h = 120, 50
	return Div().Pl(Px(max(grabbed.X-w/2, 0))).Pt(Px(max(grabbed.Y-h/2, 0))).
		Child(Div().Flex().JustifyCenter().ItemsCenter().W(w).H(h).Bg(i.color.Opacity(0.5)).TextColor(White).TextXs().ShadowMd().
			Child(Text(fmt.Sprintf("Item %d", i.number))))
}

func (b *board) Render(_ *Window, cx *Context[board]) Element {
	items := Div().WFull().Mb(40).JustifyCenter().Flex().FlexRow().Gap(16).ItemsCenter()
	for i, color := range []Color{Blue, Red, Green} {
		items.Child(Div().ID("item", i).Size(128).Flex().JustifyCenter().ItemsCenter().Border(2).BorderColor(color).TextColor(color).
			CursorGrab().Hover(func(s *StyleBuilder) { s.Bg(color.Opacity(0.2)) }).
			Child(Text(fmt.Sprintf("Item (%d)", i))).
			OnDrag(item{i, color}, preview))
	}
	border, words := Black, []string{"Drop items here"}
	if b.dropped != nil {
		border = b.dropped.color
	}
	for _, path := range b.files {
		words = append(words, filepath.Base(path))
	}
	target := Div().ID("drop-target").W(512).MinH(128).P(8).FlexCol().JustifyCenter().ItemsCenter().Border(3).BorderColor(border).
		When(b.dropped != nil, func(d *DivElement) { d.Bg(b.dropped.color.Opacity(0.5)) }).
		OnDrop(Listener(cx, func(b *board, i item, _ *Window, cx *Context[board]) {
			b.dropped = &i
			cx.Notify()
		})).
		OnDrop(Listener(cx, func(b *board, p FilePaths, _ *Window, cx *Context[board]) {
			b.files = p
			cx.Notify()
		})).
		DragOver[item](func(s *StyleBuilder) { s.BorderColor(RGB(0x999999)) }).
		DragOver[FilePaths](func(s *StyleBuilder) { s.BorderColor(RGB(0x999999)) })
	for _, s := range words {
		target.Child(Text(s))
	}
	return Div().SizeFull().FlexCol().Gap(20).Bg(White).JustifyCenter().ItemsCenter().TextColor(RGB(0x333333)).
		Child(Div().TextXl().Child(Text("Drag & Drop"))).
		Children(items, target)
}

var size = scene.Size{W: 800, H: 600}

func main() { demo.Run("Drag & Drop", size, newBoard) }
