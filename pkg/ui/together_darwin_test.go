package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
	"time"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/renderer/metal"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func plainPicture(side int, c color.Color) *fstest.MapFile {
	m := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			m.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return &fstest.MapFile{Data: b.Bytes()}
}

const pictures = 12

// page shows everything that draws at once.
type page struct {
	input gpui.Entity[TextInput]
	count int
	step  int // of the pictures' size
	turn  float32
}

func (p *page) Render(*gpui.Window, *gpui.Context[page]) gpui.Element {
	row := gpui.Div().Flex().Wrap().Gap(4)
	for i := range pictures {
		row.Child(gpui.Img(fmt.Sprint(i, ".png")).Size(gpui.Px(float32(20 + p.step))).Rounded(3))
	}
	return gpui.Div().FlexCol().ItemsStart().Gap(6).P(10).SizeFull().Bg(gpui.White).TextSize(14).
		Child(SelectableText("text", "Xin chào 👋🏽 thế giới 🌏", gpui.TextRun{Len: 9, Weight: gpui.WeightBold, Color: gpui.Red})).
		Child(gpui.Div().ID("input").W(200).Child(gpui.ViewOf(p.input))).
		Child(gpui.Text(fmt.Sprintf("Count %d", p.count))).
		Child(gpui.SVG("icon.svg").Size(24).TextColor(gpui.Blue).Rotate(p.turn)).
		Child(gpui.Canvas(nil, func(b scene.Bounds, _ any, w *gpui.Window, _ *gpui.App) {
			if path, err := gpui.NewPath().MoveTo(b.X, b.Y).QuadTo(b.X+b.W, b.Y, b.X+b.W, b.Y+b.H).Stroke(3).Build(); err == nil {
				w.PaintPath(path, gpui.Solid(gpui.Green))
			}
		}).W(60).H(20)).
		Child(row)
}

// mirror shows the page in another window.
type mirror struct{ page gpui.Entity[page] }

func (m *mirror) Render(*gpui.Window, *gpui.Context[mirror]) gpui.Element { return gpui.ViewOf(m.page) }

func TestEverythingTogether(t *testing.T) {
	files := fstest.MapFS{"icon.svg": {Data: []byte(`<svg viewBox="0 0 24 24"><rect width="24" height="24"/></svg>`)}}
	red := color.RGBA{200, 0, 0, 255}
	for i := range pictures {
		files[fmt.Sprint(i, ".png")] = plainPicture(100+i, red)
	}
	var view gpui.Entity[page]
	x := gpuitest.New(t, scene.Size{W: 300, H: 400}, func(_ *gpui.Window, cx *gpui.Context[page]) page {
		cx.SetAssets(files)
		view = cx.Entity()
		return page{input: NewTextInput(cx.App)}
	})
	r, err := metal.NewOffscreen(600, 800)
	if err != nil {
		t.Skip(err)
	}
	defer func() { r.Destroy() }()
	x.Platform().SetRenderer(func(s *scene.Scene) error { return r.Draw(s) })
	replace := func(w, h uint32, scale float32) { // the GPU, which loses all textures
		r.Destroy()
		if r, err = metal.NewOffscreen(w, h); err != nil {
			t.Fatal(err)
		}
		if err := r.Resize(w, h, scale); err != nil {
			t.Fatal(err)
		}
		x.Scene().AtlasLost = true
		for _, p := range x.Scene().PolychromeSprites {
			if p.Texture != 0 {
				x.Scene().MissImage(p.Texture)
			}
		}
		x.Window().Refresh()
	}
	replace(600, 800, 2)
	x.UseInstalledFonts()
	x.Send(platform.FocusEvent{Focused: true})

	const counts = 300
	x.App().Spawn(func() {
		for range counts {
			x.App().Dispatch(func(a *gpui.App) {
				view.Update(a, func(p *page, cx *gpui.Context[page]) { p.count++; cx.Notify() })
			})
			time.Sleep(200 * time.Microsecond)
		}
	})

	typed := ""
	x.Click("input")
	for i := range 40 {
		s := string(rune('a'+i%26)) + "ệ"
		x.Type(s)
		typed += s
		switch i % 8 {
		case 1:
			x.Resize(scene.Size{W: float32(250 + 5*i), H: 400}, 2)
			if err := r.Resize(uint32(500+10*i), 800, 2); err != nil {
				t.Fatal(err)
			}
		case 3:
			x.Resize(scene.Size{W: 300, H: 400}, 1.5)
			if err := r.Resize(450, 600, 1.5); err != nil {
				t.Fatal(err)
			}
		case 5:
			x.Update(func(p *page, cx *gpui.Context[page]) { p.step, p.turn = i%30, float32(i*10); cx.Notify() })
		case 7:
			replace(450, 600, 1.5)
		}
	}
	x.Resize(scene.Size{W: 300, H: 400}, 2)
	if err := r.Resize(600, 800, 2); err != nil {
		t.Fatal(err)
	}
	x.RunUntilParked()

	if got := x.Root().count; got != counts {
		t.Errorf("the counter is at %d, want %d", got, counts)
	}
	if got := x.Root().input.Read(x.App()).Value(); got != typed {
		t.Errorf("the text box contains %q, want %q", got, typed)
	}
	x.Key("cmd-a")
	x.Key("cmd-c")
	if got := x.Platform().ReadClipboard(); got != typed {
		t.Errorf("%q was copied from the text box", got)
	}
	b := x.Bounds("text")
	x.Down(scene.Point{X: b.X + 1, Y: b.Y + b.H/2})
	x.Send(platform.MouseEvent{Kind: platform.MouseDrag, Position: scene.Point{X: b.X + 1000, Y: b.Y + b.H/2}})
	x.Up(scene.Point{X: b.X + 1000, Y: b.Y + b.H/2})
	x.Key("cmd-c")
	if got := x.Platform().ReadClipboard(); got != "Xin chào 👋🏽 thế giới 🌏" {
		t.Errorf("%q was copied from the message", got)
	}

	x.RunUntilParked()
	s, shown := x.Scene(), 0
	for _, p := range s.PolychromeSprites {
		if p.Texture == 0 {
			continue
		}
		shown++
		c := r.Pixels().NRGBAAt(int(p.Bounds[0]+p.Bounds[2]/2), int(p.Bounds[1]+p.Bounds[3]/2))
		if c != (color.NRGBA{200, 0, 0, 255}) {
			t.Errorf("a picture at %v is %v", p.Bounds, c)
		}
	}
	if shown != pictures || len(s.Paths) == 0 || len(s.MissingImages) != 0 || s.AtlasLost {
		t.Errorf("%d pictures, %d paths, missing textures %v, atlas lost %v", shown, len(s.Paths), s.MissingImages, s.AtlasLost)
	}

	// Everything looks as in a window that never lost anything.
	x.Click("input") // ends the selection
	x.Window().Blur()
	replace(600, 800, 2)
	x.RunUntilParked()
	got := r.Pixels()
	old := r
	defer old.Destroy()
	if r, err = metal.NewOffscreen(600, 800); err != nil {
		t.Fatal(err)
	}
	other, err := x.App().OpenWindow(gpui.WindowOptions{Size: scene.Size{W: 300, H: 400}}, func(*gpui.Window, *gpui.Context[mirror]) mirror {
		return mirror{view}
	})
	if err != nil {
		t.Fatal(err)
	}
	x.RunUntilParked()
	fresh, different := r.Pixels(), 0
	for i := range got.Pix {
		if d := int(got.Pix[i]) - int(fresh.Pix[i]); d < -2 || d > 2 {
			different++
		}
	}
	if different > 0 {
		t.Errorf("%d bytes differ from a fresh window", different)
	}
	other.Close()

	system := x.Window().TextSystem()
	x.Window().Close()
	x.RunUntilParked()
	if n := system.AtlasBytes(); n != 0 {
		t.Errorf("%d bytes of textures after the window is closed", n)
	}
}
