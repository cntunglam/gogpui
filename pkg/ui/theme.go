package ui

import (
	"math"

	"github.com/cntunglam/gogpui/pkg/gpui"
)

// Theme holds the look of the components, by role.
type Theme struct {
	Background gpui.Color // of content, such as a chat
	Surface    gpui.Color // of parts beside the content, such as a sidebar
	Raised     gpui.Color // of what lies above the content, such as a menu
	Border     gpui.Color
	Text       gpui.Color
	Muted      gpui.Color // text of less importance
	Accent     gpui.Color // the color of the user's choice
	OnAccent   gpui.Color // text on Accent
	Hover      gpui.Color // laid over what is under the mouse
	Pressed    gpui.Color // laid over what is pressed
	Selection  gpui.Color // behind selected text
	Danger     gpui.Color // text of actions that destroy something
	Added      gpui.Color // text and marks of added lines
	Removed    gpui.Color // text and marks of removed lines

	Radius        float32 // of the corners of controls
	ControlHeight float32
	Spacing       float32 // between controls
	TextSize      float32

	Font     string // a family; the bundled font shows where it is missing
	MonoFont string // for code
}

// themes is the choice of an app.
type themes struct{ light, dark Theme }

// SetTheme replaces the look of the components. MacTheme returns a start for
// changes. All windows are drawn again.
func SetTheme(cx *gpui.App, light, dark Theme) { gpui.SetGlobal(cx, themes{light, dark}) }

// ThemeOf returns the theme for the user's settings: the one from SetTheme, or that
// of the Mac. Call it in Render, which runs again when the theme changes.
func ThemeOf(cx *gpui.App) Theme {
	a := cx.Appearance()
	own := gpui.Global[themes](cx)
	switch {
	case own == nil:
		return MacTheme(a)
	case a.Dark:
		return own.dark
	}
	return own.light
}

// MacTheme returns a theme that looks like the controls of macOS.
func MacTheme(a gpui.PlatformAppearance) Theme {
	accent := gpui.Color(a.Accent)
	if accent[3] == 0 {
		accent = gpui.RGB(0x007aff)
	}
	t := Theme{
		Background: gpui.RGB(0xffffff), Surface: gpui.RGB(0xf5f5f7), Raised: gpui.RGB(0xffffff),
		Border: gpui.RGBA(0x00000026), Text: gpui.RGB(0x1d1d1f), Muted: gpui.RGB(0x68686d),
		Hover: gpui.RGBA(0x0000000d), Pressed: gpui.RGBA(0x0000001f),
		Danger: gpui.RGB(0xc7000f), Added: gpui.RGB(0x1c7a35), Removed: gpui.RGB(0xc7000f),
		Radius: 6, ControlHeight: 28, Spacing: 8, TextSize: 13,
		Font: "System Font", MonoFont: ".SF NS Mono",
	}
	if a.Dark {
		t.Background, t.Surface, t.Raised = gpui.RGB(0x1e1e1e), gpui.RGB(0x282829), gpui.RGB(0x333335)
		t.Border, t.Text, t.Muted = gpui.RGBA(0xffffff26), gpui.RGB(0xf2f2f4), gpui.RGB(0xa6a6ab)
		t.Hover, t.Pressed = gpui.RGBA(0xffffff14), gpui.RGBA(0xffffff29)
		t.Danger, t.Added, t.Removed = gpui.RGB(0xff8078), gpui.RGB(0x4cd471), gpui.RGB(0xff8078)
	}
	t.Selection = accent.Opacity(0.3)
	t.Accent, t.OnAccent = readable(accent)
	return t
}

// The contrast that text needs, and one that a slightly darker background raises to it.
const enough, near = 4.5, 3

// readable returns a color for a background and one for text on it. The background
// gets a little darker for white text. Bright colors, such as yellow, get black text.
func readable(c gpui.Color) (background, ink gpui.Color) {
	if contrast(c, gpui.White) < near {
		return c, gpui.Black
	}
	return forWhite(c), gpui.White
}

// forWhite makes a color dark enough for white text.
func forWhite(c gpui.Color) gpui.Color {
	for contrast(c, gpui.White) < enough {
		for i := range c[:3] {
			c[i] *= 0.98
		}
	}
	return c
}

// contrast returns the contrast ratio of two opaque colors, from 1 to 21, as WCAG
// defines it.
func contrast(a, b gpui.Color) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(c gpui.Color) float64 {
	linear := func(v float32) float64 {
		if v <= 0.04045 {
			return float64(v) / 12.92
		}
		return math.Pow((float64(v)+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c[0]) + 0.7152*linear(c[1]) + 0.0722*linear(c[2])
}

// Page returns a box that fills the window, with the theme's background and style of
// text. It is the usual root of a window.
func Page(cx *gpui.App) *gpui.DivElement {
	t := ThemeOf(cx)
	return gpui.Div().SizeFull().FlexCol().Bg(t.Background).TextColor(t.Text).TextSize(t.TextSize).FontFamily(t.Font)
}
