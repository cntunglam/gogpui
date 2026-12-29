package main

import (
	"fmt"
	"strconv"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
)

const count = 600

var (
	background = RGB(0x080808)
	cardColor  = RGB(0x161616)
	hoverColor = RGB(0x333333)
	barColor   = RGB(0x3b5cf6)
	border     = RGB(0x2d2d2d)
	label      = RGB(0xaeaeae)
	number     = RGB(0xfafafa)
)

func value(frame, card int) int { return (frame + card*37) % 1000 }

func title(card int) string { return "Item " + strconv.Itoa(card) }

// cards shows 600 cards whose values change on every frame.
type cards struct {
	report  demo.Report
	frame   int
	clicked int
}

func (c *cards) Render(w *Window, cx *Context[cards]) Element {
	c.frame++
	c.report.Frame(w.Platform())
	w.Refresh()
	page := Div().SizeFull().Bg(background).Flex().Wrap().ContentStart().TextSize(8).LineHeight(9.6)
	for i := range count {
		page.Child(c.card(i, value(c.frame, i)))
	}
	return page
}

func (c *cards) card(i, value int) Element {
	return Div().ID("card", i).W(42).H(39).P(1).Child(
		Div().SizeFull().FlexCol().P(1).OverflowHidden().
			Rounded(4).Border(1).BorderColor(border).Bg(cardColor).
			Hover(func(s *StyleBuilder) { s.Bg(hoverColor) }).
			OnClick(func(ClickEvent, *Window, *App) { c.clicked = i; fmt.Println("clicked", i) }).
			Child(Div().TextColor(label).Child(Text(title(i)))).
			Child(Div().TextColor(number).Child(Text(strconv.Itoa(value)))).
			Child(Div().H(2).W(Px(36 * float32(value) / 1000)).Rounded(1).Bg(barColor)))
}
