package text

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

func parse(t testing.TB, s string) *SVG {
	t.Helper()
	v, err := ParseSVG([]byte(s))
	if err != nil {
		t.Fatalf("%v in %.200s", err, s)
	}
	return v
}

// cover returns the coverage of a drawing in one color, from 0 to 255.
func cover(s *SVG, w, h int) [][]int {
	b := s.mask(new(rasterizer), w, h, 0)
	out := make([][]int, h)
	for y := range out {
		for x := range w {
			out[y] = append(out[y], int(b.pixels[y*(w+1)+x]))
		}
	}
	return out
}

func total(pixels [][]int) float64 {
	sum := 0
	for _, row := range pixels {
		for _, v := range row {
			sum += v
		}
	}
	return float64(sum) / 255
}

// Each pair looks the same.
func TestSVGEquivalents(t *testing.T) {
	const line = `<path stroke="#000" fill="none" stroke-width="10" d="M10 30L50 30L50 80"`
	for _, c := range [][2]string{
		{`<rect x="10" y="20" width="30" height="40"/>`, `<path d="M10 20H40V60H10Z"/>`},
		{`<rect x="10%" y="20%" width="30%" height="40%"/>`, `<path d="M10 20H40V60H10Z"/>`},
		{`<rect x="10" y="20" width="60" height="40" rx="10"/>`, `<path d="M20 20h40a10 10 0 0 1 10 10v20a10 10 0 0 1-10 10h-40a10 10 0 0 1-10-10v-20a10 10 0 0 1 10-10z"/>`},
		{`<rect x="10" y="20" width="60" height="40" ry="100"/>`, `<path d="M40 20A30 20 0 0 1 40 60A30 20 0 0 1 40 20"/>`},
		{`<circle cx="50" cy="50" r="30"/>`, `<path d="M20 50a30 30 0 1 0 60 0a30 30 0 1 0-60 0"/>`},
		{`<ellipse cx="50" cy="50" rx="30" ry="20"/>`, `<path d="M20 50a30 20 0 1 0 60 0a30 20 0 1 0-60 0"/>`},
		{`<line x1="10" y1="10" x2="80" y2="40" stroke="black" stroke-width="5"/>`, `<path d="M10 10L80 40" stroke="black" stroke-width="5"/>`},
		{`<polyline points="10,10 80,10 80,80" fill="none" stroke="black"/>`, `<path d="M10 10L80 10L80 80" fill="none" stroke="black"/>`},
		{`<polygon points="10,10 80,10 80,80 7" stroke="black"/>`, `<path d="M10 10L80 10L80 80Z" stroke="black"/>`},
		// Numbers and flags that run together, and repeated commands.
		{`<path d="M50 50a10 10 0 01.5.5L80 80V9z"/>`, `<path d="M50 50 a 10 10 0 0 1 0.5 0.5 L 80 80 V 9 Z"/>`},
		{`<path d="M10 10a20 20 0 1130 5-20-10z"/>`, `<path d="M10 10a20 20 0 1 1 30 5"/>`},
		{`<path d="M10-5.5.5e1,40-1E1-2z"/>`, `<path d="M 10 -5.5 L 5 40 L -10 -2 Z"/>`},
		{`<path d="m10 10 60 0 0 60zl20 60z"/>`, `<path d="M10 10L70 10L70 70ZM10 10L30 70z"/>`},
		{`<path d="M10 10 70 10 70 70z"/>`, `<path d="M10 10H70V70"/>`},
		{`<path d="M10 10h20 30v60z"/>`, `<path d="M10 10H60V70"/>`},
		{`<path d="M10 50C10 20 40 20 40 50S70 80 70 50z"/>`, `<path d="M10 50c0-30 30-30 30 0c0 30 30 30 30 0z"/>`},
		{`<path d="M10 50S40 20 70 50z"/>`, `<path d="M10 50C10 50 40 20 70 50z"/>`},
		{`<path d="M10 50Q25 20 40 50T70 50z"/>`, `<path d="M10 50q15-30 30 0q15 30 30 0z"/>`},
		{`<path d="M10 50t60 30v-60z"/>`, `<path d="M10 50L70 80V20z"/>`},
		{`<path d="M10 10H70V70L3 xx 9"/>`, `<path d="M10 10H70V70"/>`}, // up to the mistake
		{`<path d="L50 50 80 10z"/>`, ``},
		{`<path d="M10 10H70V70z 5 5L3 3"/>`, `<path d="M10 10H70V70"/>`},
		// Transformations
		{`<rect width="20" height="20" transform="translate(30 10)"/>`, `<rect x="30" y="10" width="20" height="20"/>`},
		{`<rect width="20" height="20" transform="translate(30)"/>`, `<rect x="30" width="20" height="20"/>`},
		{`<rect x="5" width="20" height="20" transform="scale(2 1.5)"/>`, `<rect x="10" width="40" height="30"/>`},
		{`<rect x="5" width="20" height="20" transform="scale(2)"/>`, `<rect x="10" width="40" height="40"/>`},
		{`<rect x="10" y="10" width="20" height="30" transform="rotate(90)translate(0,-60)"/>`, `<rect x="20" y="10" width="30" height="20"/>`},
		{`<rect x="10" y="10" width="20" height="30" transform="rotate(90 50 50)"/>`, `<rect x="60" y="10" width="30" height="20"/>`},
		{`<rect width="20" height="20" transform="matrix(2 0 0 3 10 20)"/>`, `<rect x="10" y="20" width="40" height="60"/>`},
		{`<rect width="20" height="20" transform="skewX(45)"/>`, `<path d="M0 0H20L40 20H20z"/>`},
		{`<rect width="20" height="20" transform="skewY(45)"/>`, `<path d="M0 0L20 20V40L0 20z"/>`},
		{`<rect width="20" height="20" transform="spin(3)"/>`, `<rect width="20" height="20"/>`},
		{`<g transform="translate(10 0)"><g transform="scale(2)"><rect x="5" width="9" height="9" transform="translate(0 5)"/></g></g><rect width="5" height="5"/>`,
			`<rect x="20" y="10" width="18" height="18"/><rect width="5" height="5"/>`},
		{`<path transform="scale(1 2)" d="M10 20H60" stroke="#000" stroke-width="10"/>`, `<rect x="10" y="30" width="50" height="20"/>`},
		// Properties
		{`<path fill-rule="evenodd" d="M0 0H60V60H0zM10 10H50V50H10z"/>`, `<path d="M0 0H60V60H0zM10 10V50H50V10z"/>`},
		{`<g fill-rule="evenodd"><path fill-rule="nonzero" d="M0 0H60V60H0zM10 10H50V50H10z"/></g>`, `<path d="M0 0H60V60H0z"/>`},
		{line + ` stroke-linecap="square"/>`, `<path d="M5 25H55V85H45V35H5z"/>`},
		{line + `/>`, `<path d="M10 25H55V80H45V35H10z"/>`},
		{line + ` stroke-miterlimit="1"/>`, line + ` stroke-linejoin="bevel"/>`},
		{line + ` stroke-dasharray="10,5" stroke-dashoffset="5"/>`, `<g fill="none" stroke="#000" stroke-width="10"><path d="M10 30H15M20 30H30M35 30H45M50 30V40M50 45V55M50 60V70M50 75V80" /></g>`},
		{`<g style="fill:none;stroke : black ; stroke-width:4px!important" stroke-width="9"><path d="M10 10H50"/></g>`, `<rect x="10" y="8" width="40" height="4"/>`},
		{`<g stroke="#000" stroke-width="4" stroke-linecap="round"><path d="M10 10H50" stroke-width="10%" stroke-linecap="butt"/></g>`, `<rect x="10" y="5" width="40" height="10"/>`},
		{`<rect width="20" height="20" opacity=".5"/>`, `<rect width="20" height="20" fill="#00000080"/>`},
		{`<g opacity="50%"><rect width="20" height="20" fill-opacity=".5"/></g>`, `<rect width="20" height="20" fill="rgba(0,0,0,.25)"/>`},
		{`<g opacity=".5"><rect width="20" height="20" opacity=".9" style="opacity:.5"/></g>`, `<rect width="20" height="20" fill="#00000040"/>`},
		{line + ` stroke-dasharray="5 x"/>`, line + `/>`},
		{strings.Repeat("<g>", 60) + `<rect width="9" height="9"/>` + strings.Repeat("</g>", 60), `<rect width="9" height="9"/>`},
		{strings.Repeat("<g>", 70) + `<rect width="9" height="9"/>` + strings.Repeat("</g>", 70), ``},
		{`<path d="M10 10H50" stroke="red" stroke-width="10" stroke-opacity=".5"/>`, `<rect x="10" y="5" width="40" height="10" fill="rgb(0 0 0/50%)"/>`},
		{`<rect width="20" height="20" visibility="hidden"/><g visibility="hidden"><rect width="9" height="9" visibility="visible"/></g>`, `<rect width="9" height="9"/>`},
		{`<g display="none"><rect width="9" height="9" display="inline"/></g>`, ``},
		// Skipped
		{`<defs><rect width="50" height="50"/></defs><text>x</text><foo><rect width="50" height="50"/></foo><rect width="9" height="9"/>`, `<rect width="9" height="9"/>`},
		{`<x:rect xmlns:x="http://example.com" width="50" height="50"/><title>a &amp; b</title><rect width="9" height="9"/>`, `<rect width="9" height="9"/>`},
		{`<rect width="0" height="50" stroke="black"/><circle cx="50" cy="50" r="-5"/><path/><polygon/><rect width="9" height="9" fill="transparent"/>`, ``},
	} {
		wrap := func(s string) *SVG {
			return parse(t, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`+s+`</svg>`)
		}
		a, b := cover(wrap(c[0]), 100, 100), cover(wrap(c[1]), 100, 100)
		worst := 0
		for y := range a {
			for x := range a[y] {
				worst = max(worst, a[y][x]-b[y][x], b[y][x]-a[y][x])
			}
		}
		if worst > 3 || (c[1] != "") != (total(a) > 0) {
			t.Errorf("%s\ndiffers by up to %d from\n%s", c[0], worst, c[1])
		}
	}
}

func TestSVGSize(t *testing.T) {
	for _, c := range []struct {
		attributes string
		w, h       float32
	}{
		{`viewBox="0 0 24 12"`, 24, 12},
		{`viewBox="0,0,24,12" width="48"`, 48, 24},
		{`viewBox="0 0 24 12" height="6"`, 12, 6},
		{`viewBox="0 0 24 12" width="100%" height="100%"`, 24, 12},
		{`width="1in" height="12pt"`, 96, 16},
		{`viewBox="0 0 9 9" width="1in" height="2.54CM"`, 96, 96},
		{`width="2em" height="2.54cm"`, 32, 96},
		{`viewBox="0 0 0 12" width="7" height="8"`, 7, 8},
		{`viewBox="0 0 24"`, 100, 100},
		{``, 100, 100},
	} {
		s := parse(t, `<svg `+c.attributes+`/>`)
		if math.Abs(float64(s.Width-c.w)) > 0.001 || math.Abs(float64(s.Height-c.h)) > 0.001 {
			t.Errorf("%s: %v by %v, want %v by %v", c.attributes, s.Width, s.Height, c.w, c.h)
		}
	}
}

// A square drawing on an area of 40 by 20 pixels.
func TestSVGFit(t *testing.T) {
	for _, c := range []struct {
		fit            string
		x0, y0, x1, y1 int
	}{
		{``, 10, 0, 30, 20},
		{`xMinYMin`, 0, 0, 20, 20},
		{`xMaxYMid meet`, 20, 0, 40, 20},
		{`none`, 0, 0, 40, 20},
		{`xMidYMid slice`, 0, 0, 40, 20},
	} {
		s := parse(t, `<svg viewBox="-5 5 10 10" preserveAspectRatio="`+c.fit+`"><rect x="-5" y="5" width="10" height="10"/></svg>`)
		for y, row := range cover(s, 40, 20) {
			for x, v := range row {
				want := 0
				if x >= c.x0 && x < c.x1 && y >= c.y0 && y < c.y1 {
					want = 255
				}
				if v != want {
					t.Fatalf("%q: pixel %d, %d is %d, want %d", c.fit, x, y, v, want)
				}
			}
		}
	}
	// The top edge is what differs once the drawing covers the area.
	for fit, want := range map[string]int{"xMidYMin slice": 255, "xMidYMid slice": 0} {
		s := parse(t, `<svg viewBox="0 0 10 10" preserveAspectRatio="`+fit+`"><rect width="10" height="2.5"/></svg>`)
		if got := cover(s, 40, 20)[0][20]; got != want {
			t.Errorf("%s: %d at the top, want %d", fit, got, want)
		}
	}
}

// Icons without room are not rasterized in each frame.
func TestLargeIconsWithoutRoom(t *testing.T) {
	captureLog(t)
	var sc scene.Scene
	a := NewSystem().NewAtlas()
	var icons []*SVG
	for i := range 20 {
		s, err := ParseSVG(fmt.Appendf(nil, `<svg viewBox="0 0 100 100"><circle cx="50" cy="50" r="%d"/></svg>`, 20+i))
		if err != nil {
			t.Fatal(err)
		}
		icons = append(icons, s)
	}
	draw := func() {
		sc.Drawn = true
		sc.Clear()
		a.Begin(&sc, 2)
		for _, s := range icons {
			a.DrawSVG(s, scene.Bounds{W: 500, H: 500}, Matrix{1, 0, 0, 1, 0, 0}, [4]float32{}, scene.Bounds{W: 1000, H: 800})
		}
	}
	draw()
	if last := sc.MonochromeSprites; len(last) != len(icons) || last[len(last)-1].AtlasBounds[2] > 600 {
		t.Fatalf("%d icons, the last %+v", len(last), last[len(last)-1])
	}
	if n := testing.AllocsPerRun(5, draw); n > 0 {
		t.Errorf("%v allocations in an unchanged frame", n)
	}
}

func TestLongColor(t *testing.T) {
	start := time.Now()
	if c, ok := svgColor(strings.Repeat("url()", 200_000)); !ok || !c.current || time.Since(start) > 200*time.Millisecond {
		t.Errorf("%v %v after %v", c, ok, time.Since(start))
	}
}

func TestSVGColors(t *testing.T) {
	for in, want := range map[string][4]byte{ // blue, green, red, alpha
		"#f80": {0, 136, 255, 255}, "#ff880080": {0, 68, 128, 128}, "#F808": {0, 73, 136, 136},
		"Tomato": {71, 99, 255, 255}, "rgb(10, 20, 30)": {30, 20, 10, 255}, "rgb(100% 0% 50% / 1)": {128, 0, 255, 255},
		"hsl(120, 100%, 25%)": {0, 128, 0, 255}, "hsla(-60deg 100% 50% / .5)": {128, 0, 128, 128},
		"currentColor": {3, 2, 1, 255}, "url(#a) #0000ff": {255, 0, 0, 255}, "url(#a)": {3, 2, 1, 255},
		"nonsense": {0, 0, 0, 255}, "#12345": {0, 0, 0, 255}, "rgb(1)": {0, 0, 0, 255}, "lab(1 2 3)": {0, 0, 0, 255}, "none": {},
	} {
		// The color can follow the fill.
		s := parse(t, `<svg viewBox="0 0 1 1"><rect fill="`+in+`" color="#010203" width="1" height="1"/></svg>`)
		if got := [4]byte(s.Image(1, 1)); got != want {
			t.Errorf("%s: %v, want %v", in, got, want)
		}
	}
	s := parse(t, `<svg viewBox="0 0 2 1"><rect fill="red" width="2" height="1"/><rect fill="#00f" fill-opacity=".5" width="1" height="1"/></svg>`)
	if got := s.Image(2, 1); !bytes.Equal(got, []byte{128, 0, 128, 255, 0, 0, 255, 255}) {
		t.Errorf("blue over red: %v", got)
	}
}

// difference compares an area with Chrome's black drawing on white, from 0 to 255.
func difference(ours [][]int, chrome image.Image, x0, y0 int) (mean float64, worst int) {
	sum, n := 0, 0
	for y, row := range ours {
		for x, v := range row {
			r, _, _, _ := chrome.At(x0+x, y0+y).RGBA()
			d := v - (255 - int(r>>8))
			d = max(d, -d)
			sum, worst, n = sum+d, max(worst, d), n+1
		}
	}
	return float64(sum) / float64(n), worst
}

// testdata/lucide holds 40 icons, and a screenshot of Chrome that shows them at
// 48 by 48 pixels, 8 in each row.
func TestIconsLikeChrome(t *testing.T) {
	var set struct{ Names, Icons []string }
	data, err := os.ReadFile("testdata/lucide/icons.json")
	if err == nil {
		err = json.Unmarshal(data, &set)
	}
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/lucide/icons.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	chrome, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Icons) != 40 {
		t.Fatalf("%d icons", len(set.Icons))
	}
	for i, icon := range set.Icons {
		s := parse(t, icon)
		if s.Width != 24 || s.Height != 24 {
			t.Errorf("%s: %v by %v", set.Names[i], s.Width, s.Height)
		}
		mean, worst := difference(cover(s, 48, 48), chrome, i%8*48, i/8*48)
		t.Logf("%s: %.2f, at most %d", set.Names[i], mean, worst)
		if mean > 3 || worst > 90 {
			t.Errorf("%s differs from Chrome by %.2f on average and at most %d", set.Names[i], mean, worst)
		}
	}
}

func TestHostileSVG(t *testing.T) {
	heavy(t)
	circles := strings.Repeat(`<circle r="1e9" stroke="red" stroke-width="1e8" stroke-dasharray="1"/>`, 5000)
	for name, s := range map[string]string{
		"empty":        ``,
		"text":         `hello`,
		"HTML":         `<html><svg/></html>`,
		"broken":       `<svg><g`,
		"points":       `<svg><path d="M0 0` + strings.Repeat("h1", 1_000_001) + `"/></svg>`,
		"many points":  `<svg>` + strings.Repeat(`<polyline points="`+strings.Repeat("1 2 ", 400_000)+`"/>`, 3) + `</svg>`,
		"!deep":        `<svg>` + strings.Repeat("<g>", 200_000) + `<rect width="9" height="9"/>` + strings.Repeat("</g>", 200_000) + `</svg>`,
		"!deep defs":   `<svg><defs>` + strings.Repeat("<g>", 200_000) + strings.Repeat("</g>", 200_000) + `</defs></svg>`,
		"!huge":        `<svg viewBox="0 0 1e-30 1e30"><path d="M-1e38-1e38L1e38 1e38 1e38 0" stroke="red" stroke-width="1e38"/></svg>`,
		"!overflow":    `<svg><path d="M1e39 0L5 5 9 9z"/><rect width="1e38" height="1e38" transform="scale(1e30)scale(1e30)"/></svg>`,
		"!many shapes": `<svg>` + circles + `</svg>`,
		"!dashes":      `<svg><path stroke="red" stroke-dasharray="1e-9" d="` + strings.Repeat("M0 0L90 90 0 80 70 0", 100_000) + `"/></svg>`,
		"!outside":     `<svg viewBox="0 0 20 20"><g stroke="red" fill="none" stroke-dasharray=".02 .02" stroke-linecap="round" transform="translate(-9999 -9999)">` + strings.Repeat(`<path d="M0 0H900"/>`, 20_000) + `</g></svg>`,
		"!half out":    `<svg viewBox="0 0 20 20"><g stroke="red" fill="none" stroke-dasharray=".02 .02" stroke-linecap="round">` + strings.Repeat(`<path d="M-9999-9999L0 0H900"/>`, 20_000) + `</g></svg>`,
		"!long dashes": `<svg><g stroke="red" stroke-dasharray="` + strings.Repeat("1 ", 400_000) + `">` + strings.Repeat(`<path d="M0 0H9"/>`, 20_000) + `</g></svg>`,
		"!entity":      `<!DOCTYPE svg [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;">]><svg><title>&b;</title><rect width="9" height="9"/></svg>`,
		"!no numbers":  `<svg viewBox="a b c d" width="x"><rect width="nan" height="inf"/><path d="A"/><path d="L 5 5"/><polyline points=","/></svg>`,
	} {
		start := time.Now()
		v, err := ParseSVG([]byte(s))
		name, valid := strings.CutPrefix(name, "!")
		if valid != (err == nil) {
			t.Errorf("%s: error %v", name, err)
			continue
		}
		if v != nil {
			v.Image(200, 200)
			begin := time.Now()
			for _, side := range []int{20, 200, 1024} {
				v.mask(new(rasterizer), side, side, 1)
			}
			if took := time.Since(begin); took > 5*time.Second {
				t.Errorf("%s: icons took %v", name, took)
			}
		}
		took := time.Since(start)
		t.Logf("%s: %v", name, took)
		if took > 20*time.Second {
			t.Errorf("%s took %v", name, took)
		}
	}
}

func FuzzParseSVG(f *testing.F) {
	f.Add([]byte(`<svg viewBox="0 0 9 9"><g transform="rotate(5 1 2)"><path d="M1 2a1 1 0 01.5.5z" style="stroke:red;stroke-dasharray:1 2"/></g></svg>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if s, err := ParseSVG(data); err == nil {
			s.Image(16, 16)
		}
	})
}

// The stroke of a tight curve overlaps itself on the inner side.
func TestTightCurve(t *testing.T) {
	s := parse(t, `<svg viewBox="0 0 24 24"><path fill="none" stroke="#000" stroke-width="2" stroke-linejoin="round" d="M3.3 15.3A1 1 0 0 0 4 17h16a1 1 0 0 0 .7-1.7"/></svg>`)
	coarse, fine := cover(s, 48, 48), cover(s, 240, 240)
	for y := range coarse {
		for x, v := range coarse[y] {
			sum := 0
			for i := range 25 {
				sum += fine[5*y+i/5][5*x+i%5]
			}
			if d := v - sum/25; d > 25 || d < -25 {
				t.Errorf("pixel %d, %d is %d, want %d", x, y, v, sum/25)
			}
		}
	}
}

// drawIcon adds one drawing to a new frame.
func drawIcon(a *Atlas, sc *scene.Scene, s *SVG, b scene.Bounds, m Matrix) []scene.MonochromeSprite {
	sc.Drawn = true
	sc.Clear()
	a.Begin(sc, 2)
	a.DrawSVG(s, b, m, [4]float32{1, 0, 0, 1}, scene.Bounds{W: 500, H: 500})
	return sc.MonochromeSprites
}

func TestDrawSVG(t *testing.T) {
	icon := parse(t, `<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`)
	a := NewSystem().NewAtlas()
	var sc scene.Scene
	at := scene.Bounds{X: 10.1, Y: 20, W: 16, H: 8}
	got := drawIcon(a, &sc, icon, at, identity)
	if len(got) != 1 || got[0].Bounds != [4]float32{19, 39, 34, 18} || got[0].AtlasBounds[2] != 34 || got[0].AtlasBounds[3] != 18 {
		t.Fatalf("sprites %+v", got)
	}
	if u := sc.Uploads; len(u) != 1 || u[0].Pixels[0] != 0 || u[0].Pixels[35*9+17] != 255 {
		t.Errorf("%d uploads", len(u))
	}
	if drawIcon(a, &sc, icon, at, identity); len(sc.Uploads) != 0 {
		t.Error("a known icon is uploaded again")
	}
	moved := drawIcon(a, &sc, icon, at, Matrix{1, 0, 0, 1, 5, 6})
	if len(sc.Uploads) != 0 || moved[0].Bounds != [4]float32{29, 51, 34, 18} || moved[0].Translation != [2]float32{} {
		t.Errorf("%d uploads for a moved icon, at %v", len(sc.Uploads), moved[0].Bounds)
	}
	turned := drawIcon(a, &sc, icon, at, Matrix{0, 1, -1, 0, 5, 6})
	if len(sc.Uploads) != 0 || turned[0].Transform != [4]float32{0, 1, -1, 0} || turned[0].Translation != [2]float32{10, 12} {
		t.Errorf("%d uploads for a turned icon, drawn by %+v", len(sc.Uploads), turned[0])
	}
	uploads := 0
	for i := range 100 {
		grow := 1 + float32(i)/50
		s := drawIcon(a, &sc, icon, at, Matrix{grow, 0, 0, grow, 0, 0})
		uploads += len(sc.Uploads)
		if w := s[0].AtlasBounds[2] - 2; w < 32*grow*0.98 || s[0].Bounds[2] > 34.3 {
			t.Fatalf("at %v times the size: bitmap %v, bounds %v", grow, s[0].AtlasBounds, s[0].Bounds)
		}
	}
	if uploads != 2 {
		t.Errorf("%d uploads while an icon grows, want 2", uploads)
	}
	for name, n := range map[string]int{
		"outside":     len(drawIcon(a, &sc, icon, scene.Bounds{X: 600, W: 10, H: 10}, identity)),
		"moved away":  len(drawIcon(a, &sc, icon, at, Matrix{1, 0, 0, 1, 0, -500})),
		"no size":     len(drawIcon(a, &sc, icon, scene.Bounds{W: 10}, identity)),
		"scaled to 0": len(drawIcon(a, &sc, icon, at, Matrix{})),
		"no number":   len(drawIcon(a, &sc, icon, at, Matrix{float32(math.NaN()), 0, 0, 1, 0, 0})),
	} {
		if n != 0 {
			t.Errorf("%s: %d sprites", name, n)
		}
	}
	big := drawIcon(a, &sc, icon, scene.Bounds{W: 5000, H: 2500}, identity)
	if len(big) != 1 || big[0].AtlasBounds[2] != 1026 || big[0].AtlasBounds[3] != 514 || big[0].Bounds[2] < 10000 {
		t.Errorf("a large icon: %+v", big)
	}
}

// A large icon leaves room for letters when other windows have the memory.
func TestIconBesideLetters(t *testing.T) {
	s := NewSystem()
	s.atlasBytes = maxAtlasBytes - 1<<20
	a := s.NewAtlas()
	icon := parse(t, `<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="5"/></svg>`)
	for range 3 {
		var sc scene.Scene
		sc.Drawn = true
		a.Begin(&sc, 2)
		a.DrawSVG(icon, scene.Bounds{W: 500, H: 500}, identity, [4]float32{}, scene.Bounds{W: 1000, H: 1000})
		a.Draw(s.Shape("Heading", Style{Size: 40}), 0, 50, [4]float32{}, scene.Bounds{W: 1000, H: 1000})
		if n := len(sc.MonochromeSprites); n != 8 || a.glyphs.size != minAtlasSize {
			t.Errorf("%d of 8 sprites, in an atlas of %d", n, a.glyphs.size)
		}
	}
}

func TestIconsInCrowdedAtlas(t *testing.T) {
	s := NewSystem()
	a := s.NewAtlas()
	var sc scene.Scene
	a.Begin(&sc, 1)
	small := 0
	for i := range 40 {
		icon := parse(t, fmt.Sprintf(`<svg viewBox="0 0 10 10"><rect width="%d" height="10"/></svg>`, i+1))
		a.DrawSVG(icon, scene.Bounds{W: 1000, H: 1000}, identity, [4]float32{}, scene.Bounds{W: 1000, H: 1000})
	}
	for _, p := range sc.MonochromeSprites {
		if p.AtlasBounds[2] < 1000 {
			small++
		}
	}
	if n := len(sc.MonochromeSprites); n != 40 || small == 0 || small > 35 {
		t.Errorf("%d icons drawn, %d at a lower resolution", n, small)
	}
}

func BenchmarkIcon(b *testing.B) {
	data, _ := os.ReadFile("testdata/lucide/icons.json")
	var set struct{ Icons []string }
	if err := json.Unmarshal(data, &set); err != nil {
		b.Fatal(err)
	}
	b.Run("parse", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			parse(b, set.Icons[33])
		}
	})
	s := parse(b, set.Icons[33])
	b.Run("rasterize", func(b *testing.B) {
		var r rasterizer
		b.ReportAllocs()
		for b.Loop() {
			s.mask(&r, 32, 32, 1)
		}
	})
	b.Run("draw", func(b *testing.B) {
		a := NewSystem().NewAtlas()
		var sc scene.Scene
		b.ReportAllocs()
		for b.Loop() {
			drawIcon(a, &sc, s, scene.Bounds{W: 16, H: 16}, identity)
		}
	})
}

// A drawing with many large shapes gets coarser and stays whole.
func TestManyLayers(t *testing.T) {
	heavy(t)
	log := captureLog(t)
	layers := func(n int) *SVG {
		return parse(t, `<svg viewBox="0 0 160 90">`+strings.Repeat(`<rect width="160" height="90" fill="blue" fill-opacity="0.02"/>`, n)+`<circle cx="80" cy="45" r="20" fill="red"/></svg>`)
	}
	for _, size := range [][2]int{{160, 90}, {256, 144}, {1024, 576}, {2560, 1440}} {
		w, h := size[0], size[1]
		pixels := layers(200).Image(w, h)
		if len(pixels) != 4*w*h {
			t.Fatalf("%d bytes for %d by %d pixels", len(pixels), w, h)
		}
		if p := pixels[4*(h/2*w+w/2):][:4]; p[2] < 250 || p[0] > 5 {
			t.Errorf("%d by %d: the last shape is missing, its center is %v", w, h, p)
		}
	}
	for _, side := range []int{64, 256, 257, 1024} {
		s := parse(t, `<svg viewBox="0 0 100 100">`+strings.Repeat(`<rect width="100" height="100" fill="none" stroke="red" stroke-width="3"/>`, 60)+`<circle cx="50" cy="50" r="20"/></svg>`)
		b := s.mask(new(rasterizer), side, side, 1)
		if v := b.pixels[(side/2+1)*(b.w+1)+side/2+1]; v < 250 {
			t.Errorf("icon of %d pixels: the last shape is missing, its center is %d", side, v)
		}
		if v := b.pixels[(side/4+1)*(b.w+1)+side/4+1]; v > 5 {
			t.Errorf("icon of %d pixels: %d beside the shapes", side, v)
		}
	}
	if log.Len() > 0 {
		t.Error(log)
	}
}
