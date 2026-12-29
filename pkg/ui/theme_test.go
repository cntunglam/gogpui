package ui

import (
	"testing"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// macAccents are the accent colors of System Settings.
var macAccents = map[string]uint32{
	"blue": 0x007aff, "purple": 0xa550a7, "pink": 0xf74f9e, "red": 0xff5257,
	"orange": 0xf7821b, "yellow": 0xffc600, "green": 0x62ba46, "graphite": 0x8c8c8c,
}

func TestThemeIsReadable(t *testing.T) {
	for name, accent := range macAccents {
		for _, dark := range []bool{false, true} {
			theme := MacTheme(gpui.PlatformAppearance{Dark: dark, Accent: gpui.RGB(accent)})
			for what, pair := range map[string][2]gpui.Color{
				"text":                    {theme.Text, theme.Background},
				"text on a surface":       {theme.Text, theme.Surface},
				"text above the content":  {theme.Text, theme.Raised},
				"muted text":              {theme.Muted, theme.Background},
				"muted text on a surface": {theme.Muted, theme.Surface},
				"muted text in a menu":    {theme.Muted, theme.Raised},
				"text on the accent":      {theme.OnAccent, theme.Accent},
				"danger":                  {theme.Danger, theme.Raised},
				"added":                   {theme.Added, theme.Background},
				"removed":                 {theme.Removed, theme.Background},
			} {
				if c := contrast(pair[0], pair[1]); c < 4.5 {
					t.Errorf("%s, dark %v: the contrast of %s is %.2f", name, dark, what, c)
				}
			}
		}
	}
}

type themed struct{ renders int }

func (p *themed) Render(_ *gpui.Window, cx *gpui.Context[themed]) gpui.Element {
	p.renders++
	return Page(cx.App).Child(gpui.Text("Tiếng Việt"))
}

func TestThemeFollowsTheSystem(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 200, H: 100}, func(*gpui.Window, *gpui.Context[themed]) themed { return themed{} })
	shown := func(what string, want Theme) {
		t.Helper()
		x.Step()
		if got := x.Scene().Quads[0].Background.Color0; got != inScene(want.Background) {
			t.Errorf("%s: the background is %v, want %v", what, got, want.Background)
		}
		if got := x.Scene().MonochromeSprites[0].Color; got != inScene(want.Text) {
			t.Errorf("%s: the text is %v, want %v", what, got, want.Text)
		}
		if ThemeOf(x.App()) != want {
			t.Errorf("%s: the theme is %v, want %v", what, ThemeOf(x.App()), want)
		}
	}
	light := platform.PlatformAppearance{}
	dark := platform.PlatformAppearance{Dark: true, Accent: gpui.RGB(macAccents["green"])}
	shown("light", MacTheme(light))
	x.Platform().SetAppearance(dark)
	shown("dark", MacTheme(dark))
	if MacTheme(dark).Accent == MacTheme(light).Accent {
		t.Error("the accent color does not count")
	}

	own := [2]Theme{MacTheme(light), MacTheme(dark)}
	own[0].Background, own[1].Background = gpui.RGB(0xfff8e0), gpui.RGB(0x102030)
	SetTheme(x.App(), own[0], own[1])
	shown("an own dark theme", own[1])
	x.Platform().SetAppearance(light)
	shown("an own light theme", own[0])

	n := x.Root().renders
	if x.Step(); x.Root().renders != n {
		t.Error("a theme that stays draws the window again")
	}
}

func TestSystemFont(t *testing.T) {
	x := gpuitest.New(t, scene.Size{W: 200, H: 100}, func(*gpui.Window, *gpui.Context[themed]) themed { return themed{} })
	bundled := len(x.Scene().MonochromeSprites)
	if bundled == 0 {
		t.Fatal("without the system's font, no text is shown")
	}
	x.UseInstalledFonts()
	if n := len(x.Scene().MonochromeSprites); n != bundled {
		t.Errorf("%d letters are shown, want %d", n, bundled)
	}
}
