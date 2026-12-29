// Command list_example shows a list that starts at its end, beside a scroll bar.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/list_example.rs.
package main

import (
	"fmt"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	itemCount      = 40
	scrollbarWidth = 12
)

type bottomList struct{ list ListState }

func newBottomList(_ *Window, cx *Context[bottomList]) bottomList {
	l := NewListState(itemCount, AlignBottom, 500).MeasureAll()
	self := cx.Entity().Downgrade()
	l.OnScroll(func(_ ListScroll, _ *Window, cx *App) { // the scroll bar shows the position of the last frame
		if e, ok := self.Upgrade(); ok {
			e.Update(cx, func(_ *bottomList, cx *Context[bottomList]) { cx.Notify() })
		}
	})
	return bottomList{l}
}

func (b *bottomList) Render(*Window, *Context[bottomList]) Element {
	offset, most := b.list.PixelOffset()
	view := float64(b.list.Bounds().H)
	fraction := 0.0
	if most > 0 {
		fraction = offset / most
	}
	thumb := 30.0
	if total := view + most; total > 0 {
		thumb = max(view*view/total, thumb)
	}
	thumbTop := (view - thumb) * fraction

	status, statusColor, thumbColor := "OK: fraction <= 1.0 — thumb is within track.", RGB(0x008800), RGB(0x888888)
	if fraction > 1 {
		status = fmt.Sprintf("BUG: fraction is %.3f (> 1.0) — thumb is off-track!", fraction)
		statusColor, thumbColor = RGB(0xcc0000), RGB(0xcc0000)
	}
	return Div().SizeFull().Bg(White).FlexCol().P(Px(16)).Gap(Px(8)).
		Child(Div().TextSm().FlexCol().Gap(Px(4)).
			Child(Text(fmt.Sprintf("offset: %.0f / max: %.0f | fraction: %.3f", offset, most, fraction))).
			Child(Div().TextColor(statusColor).Child(Text(status)))).
		Child(Div().Flex1().MinH(Px(0)).FlexRow().OverflowHidden().Border(1).BorderColor(RGB(0xcccccc)).Rounded(2).
			Child(List("list", b.list, item).Flex1()).
			Child(Div().ID("track").W(scrollbarWidth).HFull().ShrinkNone().Bg(RGB(0xe0e0e0)).Relative().
				Child(Div().ID("thumb").Absolute().Top(Px(float32(thumbTop))).WFull().H(Px(float32(thumb))).Bg(thumbColor).Rounded(2))))
}

func item(i int, _ *Window, _ *App) Element {
	bg := White
	if i%2 == 0 {
		bg = RGB(0xfafafa)
	}
	return Div().ID("item", i).H(Px(float32(30 + i%5*10))).WFull().Flex().ItemsCenter().Px(Px(12)).
		BorderB(1).BorderColor(RGB(0xeeeeee)).Bg(bg).TextSm().Child(Text(fmt.Sprintf("Item %d", i)))
}

var size = scene.Size{W: 400, H: 500}

func main() { demo.Run("List", size, newBottomList) }
