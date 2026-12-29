package gpui_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func photo(w, h int) *fstest.MapFile {
	m := image.NewGray(image.Rect(0, 0, w, h))
	for i := range m.Pix {
		m.Pix[i] = uint8(i)
	}
	m.SetGray(0, 0, color.Gray{Y: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return &fstest.MapFile{Data: b.Bytes()}
}

// gallery shows elements that a test changes.
type gallery struct {
	build  func() Element
	frames int
}

func (g *gallery) Render(*Window, *Context[gallery]) Element { g.frames++; return g.build() }

// album opens a window of 200 by 200 points, with 2 pixels per point, that shows
// files.
func album(t testing.TB, files fs.FS, build func() Element) *gpuitest.Test[gallery] {
	t.Helper()
	x := gpuitest.New(t, scene.Size{W: 200, H: 200}, func(_ *Window, cx *Context[gallery]) gallery {
		if files != nil {
			cx.SetAssets(files)
		}
		return gallery{build: build}
	})
	settle(x)
	return x
}

// settle draws until every picture is loaded.
func settle(x *gpuitest.Test[gallery]) {
	x.Window().Refresh()
	settleQuietly(x)
}

// settleQuietly draws only what asks for it.
func settleQuietly(x *gpuitest.Test[gallery]) {
	for range 5 {
		x.RunUntilParked()
		x.Step()
	}
}

// everyFrame draws until every picture is loaded, and calls f after each frame.
func everyFrame(x *gpuitest.Test[gallery], f func(s *scene.Scene)) {
	x.Window().Refresh()
	for quiet := 0; quiet < 5; {
		before := x.Root().frames
		x.Step()
		if x.Root().frames != before {
			f(x.Scene())
			quiet = 0
		} else if x.App().SpawnCount() > 0 {
			time.Sleep(100 * time.Microsecond)
		} else {
			quiet++
		}
	}
}

// textureLedger follows the textures that the scenes of a window make.
type textureLedger map[uint32]int

func (l textureLedger) add(t *testing.T, s *scene.Scene) (total int) {
	t.Helper()
	for _, u := range s.ImageUploads {
		l[u.Texture] = 4 * int(u.Width) * int(u.Height)
	}
	for _, p := range s.PolychromeSprites {
		if l[p.Texture] == 0 {
			t.Errorf("texture %d is drawn without an upload", p.Texture)
		}
	}
	for _, id := range s.ImageReleases {
		if l[id] == 0 {
			t.Errorf("texture %d is released without an upload", id)
		}
		delete(l, id)
	}
	for _, n := range l {
		total += n
	}
	return total
}

func named(name string, e Element) Element { return Div().ID(name).Child(e) }

func TestImg(t *testing.T) {
	files := fstest.MapFS{"wide.png": photo(60, 30), "icon.svg": {Data: []byte(`<svg width="10" height="20"><rect width="10" height="20" fill="red"/></svg>`)}}
	data := photo(8, 8).Data
	x := album(t, files, func() Element {
		return Div().FlexCol().ItemsStart().
			Child(named("natural", Img("wide.png"))).
			Child(named("by width", Img("wide.png").W(20))).
			Child(named("by height", Img("wide.png").H(20))).
			Child(named("limited", Img("wide.png").MaxW(30))).
			Child(Img("wide.png").Size(24).P(4).Border(2).BorderColor(Red).Rounded(10).Opacity(0.5).CursorPointer()).
			Child(Img("icon.svg")).
			Child(ImgBytes("data", data)).
			Child(Img("hidden.png").Hidden()).
			Child(Img("wide.png").Opacity(0))
	})
	for name, want := range map[string]scene.Bounds{
		"natural": bounds(0, 0, 60, 30), "by width": bounds(0, 30, 20, 10), "by height": bounds(0, 40, 40, 20), "limited": bounds(0, 60, 30, 15),
	} {
		if got := x.Bounds(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	got := x.Scene().PolychromeSprites
	if len(got) != 7 {
		t.Fatalf("%d pictures", len(got))
	}
	for i, s := range got[:5] {
		if s.Texture == 0 || s.Texture != got[0].Texture {
			t.Errorf("picture %d has texture %d, the first one %d", i, s.Texture, got[0].Texture)
		}
		if s.AtlasBounds != [4]float32{0, 0, 60, 30} {
			t.Errorf("picture %d shows %v of its texture", i, s.AtlasBounds)
		}
	}
	// The box has 12 by 12 points inside, from 6, 81.
	if s := got[4]; s.Bounds != [4]float32{12, 168, 24, 12} || s.Opacity != 0.5 || s.CornerRadii != [4]float32{8, 8, 8, 8} {
		t.Errorf("a picture in a box: %+v", s)
	}
	if s := got[5]; s.AtlasBounds != [4]float32{0, 0, 20, 40} {
		t.Errorf("an SVG is decoded at %v", s.AtlasBounds)
	}
	if n := PictureCount(x.Window()); n != 3 {
		t.Errorf("%d files are read, want 3", n)
	}
	if want := 4 * (60*30 + 20*40 + 8*8); PictureBytes(x.App()) != want {
		t.Errorf("%d bytes of textures, want %d", PictureBytes(x.App()), want)
	}
	x.Move(scene.Point{X: 5, Y: 80})
	if got := x.Platform().Cursor(); got != platform.CursorPointingHand {
		t.Errorf("cursor %v over a picture", got)
	}
}

func TestImgIsCut(t *testing.T) {
	x := album(t, fstest.MapFS{"wide.png": photo(400, 100)}, func() Element {
		return Div().
			Child(Img("wide.png").Size(50).ObjectFit(FitCover)).
			Child(Img("wide.png").Size(50).ObjectFit(FitNone))
	})
	got := x.Scene().PolychromeSprites
	if len(got) != 2 {
		t.Fatalf("%d pictures", len(got))
	}
	if s := got[0]; s.Bounds != [4]float32{0, 0, 100, 100} || s.AtlasBounds != [4]float32{150, 0, 100, 100} {
		t.Errorf("FitCover: %v of the texture at %v", s.AtlasBounds, s.Bounds)
	}
	if s := got[1]; s.Bounds != [4]float32{0, 100, 100, 100} || s.AtlasBounds != [4]float32{0, 0, 50, 50} {
		t.Errorf("FitNone: %v of the texture at %v", s.AtlasBounds, s.Bounds)
	}
}

func TestTextureFollowsSize(t *testing.T) {
	side, textures := float32(20), map[uint32]bool{}
	x := album(t, fstest.MapFS{"a.png": photo(300, 300)}, func() Element { return Img("a.png").Size(Px(side)) })
	texture := func() float32 { return x.Scene().PolychromeSprites[0].AtlasBounds[2] }
	if got := texture(); got != 40 {
		t.Errorf("the texture has %v pixels, want 40", got)
	}
	for _, c := range []struct{ side, want float32 }{{100, 200}, {190, 300}, {110, 300}, {104, 208}, {90, 208}, {10, 20}} {
		side = c.side
		x.Window().Refresh()
		x.Step()
		if len(x.Scene().PolychromeSprites) != 1 {
			t.Fatal("nothing is shown while another size is decoded")
		}
		settle(x)
		textures[x.Scene().PolychromeSprites[0].Texture] = true
		if got := texture(); max(got-c.want, c.want-got) > 0.01 {
			t.Errorf("at %v points the texture has %v pixels, want %v", c.side, got, c.want)
		}
	}
	if len(textures) != 4 {
		t.Errorf("%d textures, want 4", len(textures))
	}
}

func TestTexturesAreReleased(t *testing.T) {
	files := fstest.MapFS{"small": photo(10, 10)}
	for i := range 40 {
		files[fmt.Sprint(i)] = photo(100, 100)
	}
	first, side, n := 0, 50, 3
	x := album(t, nil, func() Element {
		d := Div().Flex().Wrap().Child(Img("small"))
		for i := range n {
			d.Child(Img(fmt.Sprint(first + i)).Size(Px(float32(side))))
		}
		return d
	})
	const each = 4 * 100 * 100
	SetPictureBudget(x.App(), 3*each+400)
	x.Update(func(_ *gallery, cx *Context[gallery]) { cx.SetAssets(files) })
	ledger := textureLedger{}
	for step, c := range [][3]int{{0, 50, 3}, {0, 40, 3}, {0, 50, 8}, {4, 50, 4}, {20, 50, 1}, {20, 10, 8}, {0, 50, 12}, {38, 5, 2}, {0, 50, 3}} {
		before := len(x.Scene().PolychromeSprites)
		if c[0] != first {
			before = 0
		}
		first, side, n = c[0], c[1], c[2]
		total := 0
		everyFrame(x, func(s *scene.Scene) {
			if total = ledger.add(t, s); total > 3*each+400 {
				t.Errorf("step %d: %d bytes of textures", step, total)
			}
			if shown := len(s.PolychromeSprites); shown < min(before, n+1) {
				t.Errorf("step %d: %d pictures are shown while others load, %d before", step, shown, before)
			}
		})
		if shown := len(x.Scene().PolychromeSprites); shown != n+1 {
			t.Errorf("step %d: %d pictures, want %d", step, shown, n+1)
		}
		if got := PictureBytes(x.App()); got != total {
			t.Errorf("step %d: %d bytes, but the renderer has %d", step, got, total)
		}
	}
}

// Textures may be larger than needed only while there is room.
func TestLooseTexturesMakeRoom(t *testing.T) {
	side, both := float32(50), false
	x := album(t, fstest.MapFS{"a": photo(100, 100), "b": photo(100, 100)}, func() Element {
		d := Div().Child(Img("a").Size(Px(side)))
		if both {
			d.Child(Img("b").Size(50))
		}
		return d
	})
	SetPictureBudget(x.App(), 4*16_000)
	side, both = 37.5, true
	settle(x)
	if got := x.Scene().PolychromeSprites; len(got) != 2 || got[0].AtlasBounds[2] != 75 || got[1].AtlasBounds[2] != 100 {
		t.Errorf("%+v", got)
	}
}

func TestWaitingPictureTakesFreedRoom(t *testing.T) {
	files := fstest.MapFS{"a": photo(100, 100), "b": photo(100, 100)}
	x := album(t, files, func() Element { return Img("a").Size(50) })
	SetPictureBudget(x.App(), 4*10_000)
	show := "b"
	other, err := x.App().OpenWindow(WindowOptions{Size: scene.Size{W: 200, H: 200}}, func(*Window, *Context[gallery]) gallery {
		return gallery{build: func() Element { return Img(show).Size(50) }}
	})
	if err != nil {
		t.Fatal(err)
	}
	settle(x)
	x.Update(func(g *gallery, cx *Context[gallery]) { g.build = func() Element { return Div() }; cx.Notify() })
	x.RunUntilParked()
	other.Refresh()
	x.RunUntilParked()
	if got := x.Scene().PolychromeSprites; len(got) != 1 || got[0].AtlasBounds[2] != 100 {
		t.Errorf("once the first window needs nothing: %+v", got)
	}
}

func TestPictureBudget(t *testing.T) {
	files := fstest.MapFS{}
	for i := range 10 {
		files[fmt.Sprint(i, ".png")] = photo(100, 100)
	}
	files["small.png"] = photo(10, 10)
	shown := []int{0, 1, 2}
	x := album(t, nil, func() Element {
		d := Div().Flex().Wrap().Child(Img("small.png"))
		for _, i := range shown {
			d.Child(Img(fmt.Sprint(i, ".png")).Size(50))
		}
		return d
	})
	const each = 4 * 100 * 100
	SetPictureBudget(x.App(), 3*each+400)
	x.Update(func(_ *gallery, cx *Context[gallery]) { cx.SetAssets(files) })
	settle(x)
	textures := func(names ...float32) {
		t.Helper()
		got := x.Scene().PolychromeSprites
		if len(got) != len(names) {
			t.Fatalf("%d pictures, want %d", len(got), len(names))
		}
		for i, want := range names {
			if got[i].AtlasBounds[2] != want {
				t.Errorf("picture %d has %v pixels, want %v", i, got[i].AtlasBounds[2], want)
			}
		}
		if n := PictureBytes(x.App()); n > 3*each+400 {
			t.Errorf("%d bytes of textures", n)
		}
	}
	textures(10, 100, 100, 100)

	// Pictures that are not shown make room.
	shown = []int{1, 2, 3}
	settle(x)
	textures(10, 100, 100, 100)

	// Then the larger ones share the memory.
	shown = []int{1, 2, 3, 4, 5, 6}
	settle(x)
	textures(10, 70, 70, 70, 70, 70, 70)
	settle(x)
	if n := len(x.Scene().ImageUploads); n != 0 {
		t.Errorf("%d pictures are uploaded again", n)
	}
	shown = []int{1, 6}
	settle(x)
	textures(10, 100, 100)

	// Another window needs memory too.
	other, err := x.App().OpenWindow(WindowOptions{Size: scene.Size{W: 200, H: 200}}, func(*Window, *Context[gallery]) gallery {
		return gallery{build: func() Element {
			return Div().Flex().Wrap().Children(Img("7.png").Size(50), Img("8.png").Size(50), Img("9.png").Size(50), Img("6.png").Size(50))
		}}
	})
	if err != nil {
		t.Fatal(err)
	}
	settle(x)
	if n := PictureBytes(x.App()); n > 3*each+400 || n < 2*each {
		t.Errorf("%d bytes for two windows", n)
	}
	other.Close()
	settleQuietly(x)
	textures(10, 100, 100)
	if n := PictureBytes(x.App()); n != 2*each+400 {
		t.Errorf("%d bytes once the other window is closed", n)
	}
}

// slowFiles waits before each file until it may go on.
type slowFiles struct {
	fstest.MapFS
	gate          chan struct{}
	running, most atomic.Int32
	opened        atomic.Int32
}

func (f *slowFiles) Open(name string) (fs.File, error) {
	n := f.running.Add(1)
	f.opened.Add(1)
	defer f.running.Add(-1)
	for old := f.most.Load(); n > old && !f.most.CompareAndSwap(old, n); old = f.most.Load() {
	}
	<-f.gate
	return f.MapFS.Open(name)
}

func (f *slowFiles) ReadFile(name string) ([]byte, error) { // fs.ReadFile prefers it
	file, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	file.Close()
	return f.MapFS.ReadFile(name)
}

func slowAlbum(t *testing.T, files *slowFiles, build func() Element) *gpuitest.Test[gallery] {
	x := gpuitest.New(t, scene.Size{W: 200, H: 200}, func(_ *Window, cx *Context[gallery]) gallery {
		cx.SetAssets(files)
		return gallery{build: build}
	})
	x.Step()
	return x
}

func TestLoadingAndFallback(t *testing.T) {
	files := &slowFiles{MapFS: fstest.MapFS{"a.png": photo(10, 10), "broken.png": {Data: []byte("no picture")}}, gate: make(chan struct{})}
	text := func(name string) func() Element {
		return func() Element { return Div().ID(name).Size(7).Bg(Red) }
	}
	quads := func(x *gpuitest.Test[gallery]) int { return len(x.Scene().Quads) }
	x := slowAlbum(t, files, func() Element {
		return Div().FlexCol().ItemsStart().Children(
			Div().ID("a").Child(Img("a.png").Loading(text("wait")).Fallback(text("sorry"))),
			Div().ID("b").Child(Img("broken.png").Loading(text("wait")).Fallback(text("sorry"))),
			Div().ID("c").Child(Img("missing.png").Size(20)),
		)
	})
	x.Advance(190 * time.Millisecond)
	x.Step()
	if n := quads(x); n != 0 {
		t.Errorf("%d elements are shown at once", n)
	}
	x.Advance(20 * time.Millisecond)
	x.Step()
	if n := quads(x); n != 2 || x.Bounds("a", "wait") != bounds(0, 0, 7, 7) {
		t.Errorf("%d elements are shown while files load", n)
	}
	close(files.gate)
	settle(x)
	if n := len(x.Scene().PolychromeSprites); n != 1 || quads(x) != 1 {
		t.Errorf("%d pictures and %d other elements", n, quads(x))
	}
	x.Scene().MissImage(x.Scene().PolychromeSprites[0].Texture)
	x.Window().Refresh()
	x.Step()
	if n := quads(x); n != 1 {
		t.Errorf("%d elements at once for a lost texture", n)
	}
	settle(x)
	if got := x.Bounds("b", "sorry"); got != bounds(0, 10, 7, 7) {
		t.Errorf("the element for a broken file is at %v", got)
	}
}

func TestPicturesAreDecodedInParallel(t *testing.T) {
	files := &slowFiles{MapFS: fstest.MapFS{}, gate: make(chan struct{}, 1000)}
	for i := range 20 {
		files.MapFS[fmt.Sprint(i)] = photo(10, 10)
	}
	first := 0
	x := slowAlbum(t, files, func() Element {
		d := Div().Flex().Wrap()
		for i := first; i < 20; i++ {
			d.Child(Img(fmt.Sprint(i)).Size(10))
		}
		return d
	})
	for files.running.Load() < 4 {
		time.Sleep(time.Millisecond)
	}
	if n := x.App().SpawnCount(); n != 4 {
		t.Errorf("%d goroutines", n)
	}
	first = 10 // the others that wait are skipped
	x.Window().Refresh()
	x.Step()
	for range 1000 {
		files.gate <- struct{}{}
	}
	settle(x)
	if n := files.opened.Load(); n > 24 {
		t.Errorf("%d files are opened", n)
	}
	if n := len(x.Scene().PolychromeSprites); n != 10 || files.most.Load() != 4 {
		t.Errorf("%d pictures, %d at once", n, files.most.Load())
	}
}

func TestLatePictures(t *testing.T) {
	files := func() *slowFiles {
		return &slowFiles{MapFS: fstest.MapFS{"a": photo(10, 10)}, gate: make(chan struct{})}
	}
	img := func() Element { return Img("a").Size(10) }

	old := files()
	x := slowAlbum(t, old, img)
	x.Update(func(_ *gallery, cx *Context[gallery]) { cx.SetAssets(fstest.MapFS{"a": photo(20, 20)}) })
	settleAfter(x, old)
	if got := x.Scene().PolychromeSprites; len(got) != 1 || got[0].AtlasBounds[2] != 20 {
		t.Errorf("after other files were set: %+v", got)
	}

	old = files()
	x = slowAlbum(t, old, img)
	x.Window().Close()
	close(old.gate)
	x.RunUntilParked()
	if n := PictureBytes(x.App()); n != 0 {
		t.Errorf("%d bytes for a closed window", n)
	}

	old = files()
	x = slowAlbum(t, old, img)
	x.App().Quit()
	close(old.gate)
	x.RunUntilParked()
}

func settleAfter(x *gpuitest.Test[gallery], files *slowFiles) {
	x.Step()
	close(files.gate)
	settle(x)
}

func TestLostTexture(t *testing.T) {
	x := album(t, fstest.MapFS{"a": photo(10, 10)}, func() Element { return Img("a") })
	first := x.Scene().PolychromeSprites[0].Texture
	x.Scene().MissImage(first)
	settle(x)
	if got := x.Scene().PolychromeSprites; len(got) != 1 || got[0].Texture == first || PictureBytes(x.App()) != 400 || len(x.Scene().MissingImages) != 0 {
		t.Errorf("after texture %d was lost: %+v, %d bytes", first, got, PictureBytes(x.App()))
	}
}

func TestPicturesOutsideTheWindow(t *testing.T) {
	files := fstest.MapFS{}
	top := float32(0)
	x := album(t, nil, func() Element {
		d := Div().Relative().Top(Px(top))
		for i := range 100 {
			d.Child(Img(fmt.Sprint(i)).Size(100).ObjectFit(FitFill))
		}
		return d
	})
	for i := range 100 {
		files[fmt.Sprint(i)] = photo(100, 100)
	}
	x.Update(func(_ *gallery, cx *Context[gallery]) { cx.SetAssets(files) })
	for range 30 {
		settle(x)
	}
	if n := PictureBytes(x.App()); n != 2*4*100*100 {
		t.Errorf("%d bytes, want those of 2 pictures", n)
	}
	top = -5000
	settle(x)
	if n := PictureBytes(x.App()); n != 4*4*100*100 || len(x.Scene().PolychromeSprites) != 2 {
		t.Errorf("%d bytes and %d pictures after scrolling", n, len(x.Scene().PolychromeSprites))
	}
}

func TestPicturesAreForgotten(t *testing.T) {
	first := 0
	data := photo(1, 1).Data
	x := album(t, nil, func() Element {
		d := Div()
		for i := range 200 {
			d.Child(ImgBytes(fmt.Sprint(first+i), data))
		}
		return d
	})
	SetPictureBudget(x.App(), 2000)
	for range 30 {
		first += 200
		redrawAlbum(x)
		x.RunUntilParked()
	}
	if got := PictureCount(x.Window()); got > 2500 {
		t.Errorf("a window knows %d of %d files", got, first)
	}
}

func redrawAlbum(x *gpuitest.Test[gallery]) {
	x.Window().Refresh()
	x.Step()
}

func TestStillPictures(t *testing.T) {
	x := album(t, fstest.MapFS{"a": photo(10, 10)}, func() Element { return Img("a") })
	frames := 0
	x.Update(func(g *gallery, _ *Context[gallery]) {
		g.build = func() Element { frames++; return Img("a") }
	})
	for range 10 {
		x.RunUntilParked()
		x.Step()
	}
	if frames != 0 {
		t.Errorf("%d frames without a change", frames)
	}
	if allocations := testing.AllocsPerRun(100, func() { redrawAlbum(x) }); allocations > 5 {
		t.Errorf("%v allocations for each frame", allocations)
	}
}

func TestMissingFilesAreReadOnce(t *testing.T) {
	reads := atomic.Int32{}
	x := album(t, countingFS{&reads}, func() Element { return Img("a") })
	for range 5 {
		settle(x)
	}
	if n := reads.Load(); n != 1 {
		t.Errorf("a missing file is read %d times", n)
	}
}

type countingFS struct{ n *atomic.Int32 }

func (f countingFS) Open(string) (fs.File, error) { f.n.Add(1); return nil, errors.New("no such file") }

// A window that does not draw keeps its picture while others need memory.
func TestBytesInAStillWindow(t *testing.T) {
	data := photo(100, 100).Data
	x := album(t, nil, func() Element {
		return boxed("a", data)
	})
	SetPictureBudget(x.App(), 4*20_000)
	other, err := x.App().OpenWindow(WindowOptions{Size: scene.Size{W: 200, H: 200}}, func(*Window, *Context[gallery]) gallery {
		return gallery{build: func() Element { return Div().Flex().Children(boxed("b", data), boxed("c", data)) }}
	})
	if err != nil {
		t.Fatal(err)
	}
	settleQuietly(x)
	if n := PictureBytes(x.App()); n > 4*20_000 || n < 4*15_000 {
		t.Errorf("%d bytes for two windows", n)
	}
	other.Close()
	settleQuietly(x)
	if got := x.Scene().PolychromeSprites; len(got) != 1 || got[0].AtlasBounds[2] != 100 || len(x.Scene().Quads) != 0 {
		t.Errorf("alone again: %+v", got)
	}
}

// boxed shows a red box if the picture is broken.
func boxed(key string, data []byte) Element {
	return ImgBytes(key, data).Size(50).Fallback(func() Element { return Div().Size(9).Bg(Red) })
}

// What an element shows while it loads does not change its size, once that is known.
func TestLoadingWithRelativeWidth(t *testing.T) {
	for name, wait := range map[string]func() Element{
		"full":     func() Element { return Div().SizeFull().Bg(Red) },
		"absolute": func() Element { return Div().Absolute().Top(0).Left(0).Size(5).Bg(Red) },
	} {
		files := &slowFiles{MapFS: fstest.MapFS{"a": photo(60, 30)}, gate: make(chan struct{})}
		x := slowAlbum(t, files, func() Element {
			return Div().W(100).Child(named("box", Img("a").W(Rel(1)).Loading(wait)))
		})
		x.Advance(300 * time.Millisecond)
		x.Step()
		files.gate <- struct{}{} // reads the size
		for start := time.Now(); files.opened.Load() < 2 && time.Since(start) < 10*time.Second; x.Step() {
			time.Sleep(time.Millisecond)
		}
		x.Advance(300 * time.Millisecond)
		x.Step()
		if got := x.Bounds("box"); got != bounds(0, 0, 100, 50) || len(x.Scene().Quads) != 1 {
			t.Errorf("%s: the box is at %v while the pixels load", name, got)
		}
		close(files.gate)
		settle(x)
		if n, opened := len(x.Scene().PolychromeSprites), files.opened.Load(); n != 1 || opened != 2 {
			t.Errorf("%s: %d pictures after %d reads", name, n, opened)
		}
	}
}

func TestPicturesKeepProportions(t *testing.T) {
	const small = `<svg viewBox="0 0 1 0.5"><rect width="1" height="1"/></svg>`
	const large = `<svg viewBox="0 0 20000 10000"><rect width="1" height="1"/></svg>`
	files := fstest.MapFS{"a": photo(60, 30), "a.svg": {Data: []byte(`<svg viewBox="0 0 60 30"/>`)}, "small": {Data: []byte(small)}, "large": {Data: []byte(large)}}
	img := func(style func(*ImgElement) *ImgElement) func() Element {
		return func() Element { return Div().W(100).H(80).Relative().Child(style(Img("a").Bg(Red))) }
	}
	tall := func() Element { return Div().W(20).H(100) }
	for name, c := range map[string]struct {
		build func() Element
		w, h  float32
	}{
		"row":             {func() Element { return Div().Flex().Child(Img("a").Bg(Red)).Child(tall()) }, 60, 30},
		"row, one side":   {func() Element { return Div().Flex().Child(Img("a").Bg(Red).W(20)).Child(tall()) }, 20, 10},
		"narrow row":      {func() Element { return Div().Flex().W(40).Child(Img("a").Bg(Red).MinW(0)) }, 40, 20},
		"column":          {func() Element { return Div().FlexCol().W(40).Child(Img("a").Bg(Red)) }, 60, 30},
		"width":           {img(func(i *ImgElement) *ImgElement { return i.W(20) }), 20, 10},
		"height":          {img(func(i *ImgElement) *ImgElement { return i.H(10) }), 20, 10},
		"both":            {img(func(i *ImgElement) *ImgElement { return i.W(20).H(40) }), 20, 40},
		"most width":      {img(func(i *ImgElement) *ImgElement { return i.MaxW(20) }), 20, 10},
		"most height":     {img(func(i *ImgElement) *ImgElement { return i.MaxH(10) }), 20, 10},
		"least height":    {img(func(i *ImgElement) *ImgElement { return i.MinH(60) }), 120, 60},
		"relative height": {img(func(i *ImgElement) *ImgElement { return i.H(Rel(0.5)) }), 80, 40},
		"relative width":  {img(func(i *ImgElement) *ImgElement { return i.W(Rel(0.5)) }), 50, 25},
		"padding":         {img(func(i *ImgElement) *ImgElement { return i.W(30).P(5) }), 30, 20},
		"insets":          {img(func(i *ImgElement) *ImgElement { return i.Absolute().Top(10).Bottom(10) }), 120, 60},
		"insets, limited": {img(func(i *ImgElement) *ImgElement { return i.Absolute().Top(0).Bottom(0).MaxH(20) }), 40, 20},
		"pane": {func() Element {
			return Div().Flex().Child(Div().W(40)).Child(Div().Flex1().Child(Div().Child(Img("a").Bg(Red).W(Rel(1)))))
		}, 160, 80},
		"icon":          {func() Element { return SVG("a.svg").Bg(Red).MaxH(10) }, 20, 10},
		"small drawing": {func() Element { return Img("small").Bg(Red).W(100) }, 100, 50},
		"large drawing": {func() Element { return Img("large").Bg(Red).W(100) }, 100, 50},
	} {
		x := album(t, files, c.build)
		if got := x.Scene().Quads; len(got) != 1 || got[0].Bounds[2] != 2*c.w || got[0].Bounds[3] != 2*c.h {
			t.Errorf("%s: %+v, want %v by %v", name, got, c.w, c.h)
		}
	}
}

// One of two elements with the same file shows something while it loads.
func TestLoadingBesideAnother(t *testing.T) {
	for _, first := range []bool{true, false} {
		files := &slowFiles{MapFS: fstest.MapFS{"a": photo(10, 10)}, gate: make(chan struct{})}
		x := slowAlbum(t, files, func() Element {
			patient := Img("a").Size(10).Loading(func() Element { return Div().Size(5).Bg(Red) })
			if first {
				return Div().Child(patient).Child(Img("a").Size(10))
			}
			return Div().Child(Img("a").Size(10)).Child(patient)
		})
		x.Advance(300 * time.Millisecond)
		x.Step()
		if n := len(x.Scene().Quads); n != 1 {
			t.Errorf("patient element first %v: %d elements are shown meanwhile", first, n)
		}
		close(files.gate)
		settle(x)
	}
}
