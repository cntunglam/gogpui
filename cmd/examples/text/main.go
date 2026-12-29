// Command text shows characters of many scripts and one sentence in nine sizes.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/text.rs.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// scale holds the text settings of the whole application.
type scale struct{ size, lineHeight, step float32 }

type typography struct{ family int }

func newTypography(_ *Window, cx *Context[typography]) typography {
	SetGlobal(cx.App, scale{size: 16, lineHeight: 1.3, step: 1.33})
	return typography{}
}

var families = []string{"Menlo", "", "Monaco", "Courier New"}

var characters = []string{
	"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "A", "B", "C", "D", "E", "F", "G",
	"H", "I", "J", "K", "L", "M", "N", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y",
	"Z", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "p", "q",
	"r", "s", "t", "u", "v", "w", "x", "y", "z", "ẞ", "ſ", "ß", "ð", "Þ", "þ", "α", "β",
	"Γ", "γ", "Δ", "δ", "η", "θ", "ι", "κ", "Λ", "λ", "μ", "ν", "ξ", "π", "τ", "υ", "φ",
	"χ", "ψ", "∂", "а", "в", "Ж", "ж", "З", "з", "К", "к", "л", "м", "Н", "н", "Р", "р",
	"У", "у", "ф", "ч", "ь", "ы", "Э", "э", "Я", "я", "ij", "öẋ", ".,", "⣝⣑", "~", "*",
	"_", "^", "`", "'", "(", "{", "«", "#", "&", "@", "$", "¢", "%", "|", "?", "¶", "µ",
	"❮", "<=", "!=", "==", "--", "++", "=>", "->", "🏀", "🎊", "😍", "❤️", "👍", "👎",
}

func characterGrid() Element {
	grid := Div().ID("characters").Grid().GridCols(Repeat(20, Fr(1))).P(16).GapY(8)
	for _, c := range characters {
		grid.Child(Div().H(62).TextCenter().TextSize(24).LineHeight(Rel(1)).Child(Text(c)))
	}
	return grid
}

// specimen is a sentence at a multiple of the application's text size.
type specimen struct {
	factor  float32
	inverse bool
}

func (s specimen) Render(_ *Window, cx *App) Element {
	settings := Global[scale](cx)
	back, front := White, Black
	if s.inverse {
		back, front = front, back
	}
	return Div().Bg(back).TextColor(front).TextSize(settings.size * s.factor).LineHeight(Rel(settings.lineHeight)).P(10).
		Child(Text("The quick brown fox jumps over the lazy dog"))
}

func (v *typography) Render(_ *Window, cx *Context[typography]) Element {
	settings := Global[scale](cx.App)
	name := families[v.family]
	if name == "" {
		name = "System font"
	}
	next := Div().ID("family").FlexNone().Px(12).Py(4).Bg(Black).TextColor(White).Child(Text(name)).
		Active(func(s *StyleBuilder) { s.Opacity(0.8) }).
		OnClick(Listener(cx, func(v *typography, _ ClickEvent, _ *Window, cx *Context[typography]) {
			v.family = (v.family + 1) % len(families)
			cx.Notify()
		}))

	page := Div().ID("page").OverflowYScroll().OverflowXHidden().Bg(White).Flex1().
		Child(Div().FlexCol().P(12).TextSize(settings.size).LineHeight(Rel(settings.lineHeight)).Children(
			Text("CJK: 中文「日本語」한글"),
			Text("Kana: が / か\u3099; Hangul: 각 / \u1100\u1161\u11a8"),
			Text("Emoji: 😀 ❤️ ❤\ufe0e 👍🏽 🇯🇵 1\ufe0f\u20e3 👩‍💻 👨‍👩‍👧‍👦"),
			Text("Tiếng Việt: Nguyễn, đường, trường học"),
		)).
		Child(characterGrid())
	factor := 1 / (settings.step * settings.step)
	for range 9 {
		page.Child(Once(specimen{factor: factor})).Child(Once(specimen{factor: factor, inverse: true}))
		factor *= settings.step
	}
	return Div().FontFamily(families[v.family]).SizeFull().FlexCol().
		Child(Div().Bg(White).BorderB(1).BorderColor(Black).P(12).Flex().Child(next)).
		Child(page)
}

var size = scene.Size{W: 920, H: 720}

func main() { demo.Run("GPUI Typography", size, newTypography) }
