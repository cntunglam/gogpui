package ui

import (
	"github.com/cntunglam/gogpui/pkg/gpui"
)

const iconSize = 16

// ButtonElement is a push button. Like the buttons of macOS, it leaves the focus
// where it is when it is clicked.
type ButtonElement struct {
	gpui.Element
	id, label         string
	icon              []byte
	tip               string
	primary, danger   bool
	iconOnly, blocked bool
	held              bool // looks pressed
	onClick           func(*gpui.Window, *gpui.App)
	copies            func() string // of a CopyButton
}

// Button returns a button with a label.
//
//	ui.Button("send", "Send").Primary().OnClick(send)
func Button(id, label string) *ButtonElement {
	b := gpui.NewElement[ButtonElement]()
	b.id, b.label, b.Element = id, label, gpui.Once(b)
	return b
}

// IconButton returns a button that shows only an icon. Its label is its tooltip, and
// describes it for assistive technology.
func IconButton(id string, svg []byte, label string) *ButtonElement {
	b := Button(id, label).Icon(svg).Tooltip(label)
	b.iconOnly = true
	return b
}

// Primary gives the button the accent color. A window has at most one such button.
func (b *ButtonElement) Primary() *ButtonElement { b.primary = true; return b }

// Danger marks a button that destroys something.
func (b *ButtonElement) Danger() *ButtonElement { b.danger = true; return b }

// Icon sets an icon in the color of the label, from the content of an SVG file.
func (b *ButtonElement) Icon(svg []byte) *ButtonElement { b.icon = svg; return b }

// Disabled turns the button off.
func (b *ButtonElement) Disabled(on bool) *ButtonElement { b.blocked = on; return b }

// Tooltip sets a text that shows when the mouse rests on the button.
func (b *ButtonElement) Tooltip(s string) *ButtonElement { b.tip = s; return b }

// OnClick sets the function that a click, Space, and Enter call.
func (b *ButtonElement) OnClick(f func(w *gpui.Window, cx *gpui.App)) *ButtonElement {
	b.onClick = f
	return b
}

// buttonState keeps the functions of a button, so that a frame creates none.
type buttonState struct {
	hover, pressed, accent gpui.Color
	onClick                func(*gpui.Window, *gpui.App)
	tip                    string

	whenHovered, whenPressed, whenFocused func(*gpui.StyleBuilder)
	click                                 func(gpui.ClickEvent, *gpui.Window, *gpui.App)
	tooltip                               func(*gpui.Window, *gpui.App) gpui.Element
}

func newButtonState() *buttonState {
	s := &buttonState{}
	s.whenHovered = func(b *gpui.StyleBuilder) { b.Bg(s.hover) }
	s.whenPressed = func(b *gpui.StyleBuilder) { b.Bg(s.pressed) }
	s.whenFocused = func(b *gpui.StyleBuilder) { focusRing(b, s.accent) }
	s.click = func(_ gpui.ClickEvent, w *gpui.Window, cx *gpui.App) {
		if s.onClick != nil {
			s.onClick(w, cx)
		}
	}
	s.tooltip = func(_ *gpui.Window, cx *gpui.App) gpui.Element { return tooltip(s.tip, cx) }
	return s
}

// focusRing is the look of a control that has the focus while the user works with
// the keyboard.
func focusRing(b *gpui.StyleBuilder, accent gpui.Color) {
	b.BorderColor(accent).Shadow(gpui.BoxShadow{Color: accent.Opacity(0.45), Spread: 3})
}

// keepFocus keeps a press on a control from the elements around it, and the focus
// where it is.
func keepFocus(_ gpui.MouseEvent, w *gpui.Window, cx *gpui.App) {
	w.PreventDefault()
	cx.StopPropagation()
}

// over returns the opaque color that a translucent one gives on a base.
func over(top, base gpui.Color) gpui.Color {
	if base[3] == 0 {
		return top
	}
	for i := range base[:3] {
		base[i] += (top[i] - base[i]) * top[3]
	}
	return base
}

// Render implements gpui.Component.
func (b *ButtonElement) Render(w *gpui.Window, cx *gpui.App) gpui.Element {
	t, mark := ThemeOf(cx), 0
	if b.copies != nil {
		own := *b // the element can be rendered again
		b, mark = &own, own.prepareCopy(w)
	}
	s := *gpui.ElementState(w, gpui.ElementID{Name: b.id}, newButtonState)
	fill, ink, border := t.Raised, t.Text, t.Border
	switch {
	case b.primary && b.danger:
		red := t.Danger
		red[1], red[2] = red[1]*0.5, red[2]*0.5 // the text color is pale in a dark theme
		fill, ink, border = forWhite(red), gpui.White, gpui.Transparent
	case b.primary:
		fill, ink, border = t.Accent, t.OnAccent, gpui.Transparent
	case b.danger:
		ink = t.Danger
	}
	if b.iconOnly && !b.primary {
		fill, border = gpui.Transparent, gpui.Transparent
	}
	s.hover, s.pressed, s.accent, s.onClick, s.tip = over(t.Hover, fill), over(t.Pressed, fill), t.Accent, b.onClick, b.tip

	if b.held {
		fill, s.hover = s.pressed, s.pressed
	}

	d := gpui.Div().ID(b.id).Role(gpui.RoleButton).Label(b.label).Flex().ItemsCenter().JustifyCenter().Gap(gpui.Px(6)).
		H(gpui.Px(t.ControlHeight)).ShrinkNone().NoWrap().Rounded(t.Radius).Border(1).BorderColor(border).Bg(fill).
		TextColor(ink).TextSize(t.TextSize).FontFamily(t.Font).CursorDefault()
	if b.icon != nil {
		icon := gpui.SVGBytes(b.icon).Size(gpui.Px(iconSize)).ShrinkNone()
		if mark > 0 {
			icon.TimedTransformation(gpui.ElementID{Name: "copied", Index: mark}, appear, appearing)
		}
		d.Child(icon)
	}
	if b.iconOnly {
		d.W(gpui.Px(t.ControlHeight))
	} else {
		d.Px(gpui.Px(12)).Child(gpui.Text(b.label))
	}
	if b.tip != "" {
		d.Tooltip(s.tooltip)
	}
	if b.blocked {
		return d.Opacity(0.4).OnMouseDown(0, keepFocus)
	}
	return d.TabStop(true).Hover(s.whenHovered).Active(s.whenPressed).FocusVisible(s.whenFocused).
		OnMouseDown(0, keepFocus).OnClick(s.click)
}
