package ui

import "github.com/cntunglam/gogpui/pkg/gpui"

// Tooltip returns a function for DivElement.Tooltip that shows a text in the style of
// the theme.
func Tooltip(s string) func(w *gpui.Window, cx *gpui.App) gpui.Element {
	return func(_ *gpui.Window, cx *gpui.App) gpui.Element { return tooltip(s, cx) }
}

func tooltip(s string, cx *gpui.App) gpui.Element {
	t := ThemeOf(cx)
	// The margins keep the box and its shadow clear of the mouse and the window's edges.
	return gpui.Div().Mt(gpui.Px(16)).Mx(gpui.Px(8)).Mb(gpui.Px(8)).MaxW(gpui.Px(320)).Px(gpui.Px(8)).Py(gpui.Px(4)).
		Rounded(t.Radius).Bg(t.Raised).Border(1).BorderColor(t.Border).ShadowMd().
		TextColor(t.Text).TextSize(t.TextSize - 1).FontFamily(t.Font).Child(gpui.Text(s))
}
