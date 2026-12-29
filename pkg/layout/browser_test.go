package layout

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

type browserNode struct {
	CSS      string        `json:"css"`
	Children []browserNode `json:"children"`
}

// parseCSS returns the style for the declarations used by chrome.py, and the
// size of a leaf's content.
func parseCSS(t *testing.T, css string) (s Style, content Measurer) {
	s = DefaultStyle()
	number := func(v string) float32 {
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 32)
		if err != nil {
			t.Fatalf("number %q in %q", v, css)
		}
		return float32(f)
	}
	length := func(v string) Length {
		if v == "auto" {
			return Auto()
		}
		if p, ok := strings.CutSuffix(v, "%"); ok {
			return Rel(number(p) / 100)
		}
		return Px(number(v))
	}
	edges := func(v string) Edges {
		f := strings.Fields(v)
		for i := len(f); i < 4; i++ {
			f = append(f, f[max(i-2, 0)])
		}
		return Edges{length(f[0]), length(f[1]), length(f[2]), length(f[3])}
	}
	align := map[string]Align{"flex-start": AlignStart, "flex-end": AlignEnd, "center": AlignCenter, "stretch": AlignStretch,
		"space-between": AlignBetween, "space-around": AlignAround, "space-evenly": AlignEvenly}
	directions := map[string]Direction{"row": Row, "column": Column, "row-reverse": RowReverse, "column-reverse": ColumnReverse}
	sides := map[string]int{"top": 0, "right": 1, "bottom": 2, "left": 3}
	for _, d := range strings.Split(css, ";") {
		if d == "" {
			continue
		}
		k, v, _ := strings.Cut(d, ":")
		switch k {
		case "display":
			s.Display = map[string]Display{"flex": Flex, "grid": Grid, "none": None}[v]
		case "grid-template-columns", "grid-template-rows":
			axis := map[bool]int{false: 0, true: 1}[k == "grid-template-rows"]
			for _, f := range strings.Fields(v) {
				var track Track
				if fr, ok := strings.CutPrefix(f, "minmax(0,"); ok {
					track = Fr(number(strings.TrimSuffix(fr, "fr)")))
				} else if f == "min-content" {
					track = MinContent()
				} else if f == "max-content" {
					track = MaxContent()
				} else if f == "none" {
					continue
				} else {
					track = length(f)
				}
				s.Tracks[axis] = AppendTracks(s.Tracks[axis], track)
			}
		case "grid-column", "grid-row":
			axis := map[bool]int{false: 0, true: 1}[k == "grid-row"]
			start, end, _ := strings.Cut(v, " / ")
			for _, part := range []string{start, end} {
				if n, ok := strings.CutPrefix(part, "span "); ok {
					s.Span[axis] = int16(number(n))
				} else if part == "-1" {
					s.Span[axis] = -1
				} else if part != "" {
					s.Start[axis] = int16(number(part))
				}
			}
		case "position":
			s.Position = Absolute
		case "flex-direction":
			s.Direction = directions[v]
		case "flex-wrap":
			s.Wrap = true
		case "justify-content":
			s.Justify = align[v]
		case "align-items":
			s.Items = align[v]
		case "align-self":
			s.Self = align[v]
		case "align-content":
			s.Content = align[v]
		case "flex":
			f := strings.Fields(v)
			s.Grow, s.Shrink, s.Basis = number(f[0]), number(f[1]), length(f[2])
		case "flex-grow":
			s.Grow = number(v)
		case "flex-shrink":
			s.Shrink = number(v)
		case "flex-basis":
			s.Basis = length(v)
		case "width":
			s.Size[0] = length(v)
		case "height":
			s.Size[1] = length(v)
		case "min-width":
			s.Min[0] = length(v)
		case "min-height":
			s.Min[1] = length(v)
		case "max-width":
			s.Max[0] = length(v)
		case "max-height":
			s.Max[1] = length(v)
		case "margin":
			s.Margin = edges(v)
		case "padding":
			s.Padding = edges(v)
		case "inset":
			s.Inset = edges(v)
		case "top", "right", "bottom", "left":
			s.Inset[sides[k]] = length(v)
		case "border":
			if w, _, ok := strings.Cut(v, " "); ok {
				s.Border = [4]float32{number(w), number(w), number(w), number(w)}
			}
		case "border-width":
			for i, w := range strings.Fields(v) {
				s.Border[i] = number(w)
			}
		case "gap":
			f := strings.Fields(v)
			s.Gap = [2]Length{length(f[len(f)-1]), length(f[0])}
		case "column-gap":
			s.Gap[0] = length(v)
		case "overflow":
			s.Clips = [2]bool{true, true}
		case "--natural":
			f := strings.Fields(v)
			s.Natural = Size{number(f[0]), number(f[1])}
		case "--content":
			f := strings.Fields(v)
			content = fixed{number(f[0]), number(f[1])}
		case "--words":
			f := strings.Fields(v)
			content = words{int(number(f[0])), number(f[1]), number(f[2])}
		default:
			if side, ok := strings.CutPrefix(k, "margin-"); ok {
				s.Margin[sides[side]] = length(v)
				continue
			}
			t.Fatalf("unknown declaration %q", d)
		}
	}
	return s, content
}

type fixed Size

func (f fixed) Measure(known, available Size) Size { return Size(f) }

// words is a text of n words of the same size.
type words struct {
	n    int
	w, h float32
}

func (t words) Measure(known, available Size) Size {
	perLine := t.n
	if room := min(available.W, or(known.W, unlimited)); room < unlimited {
		perLine = min(max(int(room/t.w+0.001), 1), t.n)
	}
	return Size{float32(perLine) * t.w, float32((t.n+perLine-1)/perLine) * t.h}
}

// Chrome rounds positions to 1/64 of a pixel, and does so for every track of a
// grid.
const tolerance, gridTolerance = 0.02, 0.05

func TestBrowserCases(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name          string
		Width, Height float32
		Tree          browserNode
		Boxes         [][4]float32
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 60 {
		t.Fatalf("only %d cases", len(cases))
	}
	var tree Tree
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			tree.Reset()
			var ids []LayoutID // in the order of c.Boxes: parents first
			var build func(n browserNode) LayoutID
			build = func(n browserNode) LayoutID {
				s, content := parseCSS(t, n.CSS)
				at := len(ids)
				ids = append(ids, 0)
				if content != nil {
					ids[at] = tree.Leaf(&s, content)
					return ids[at]
				}
				var children []LayoutID
				for _, k := range n.Children {
					children = append(children, build(k))
				}
				ids[at] = tree.Node(&s, children)
				return ids[at]
			}
			page := DefaultStyle()
			page.Size = [2]Length{Px(c.Width), Px(c.Height)}
			tree.Compute(tree.Node(&page, []LayoutID{build(c.Tree)}), Size{c.Width, c.Height})
			tolerance := tolerance
			if strings.HasPrefix(c.Name, "grid ") {
				tolerance = gridTolerance
			}
			for i, want := range c.Boxes {
				b := tree.Bounds(ids[i])
				got := [4]float32{b.X, b.Y, b.W, b.H}
				for k := range got {
					if math.Abs(float64(got[k]-want[k])) > tolerance {
						t.Errorf("box %d: got %v, want %v", i, got, want)
						break
					}
				}
			}
		})
	}
}

func TestComputeAgain(t *testing.T) {
	var tree Tree
	s := DefaultStyle()
	s.Padding = Edges{Px(5), Px(5), Px(5), Px(5)}
	inner := tree.Node(&s, nil)
	root := tree.Node(&s, []LayoutID{tree.Node(&s, []LayoutID{inner})})
	for _, width := range []float32{100, 100, 60, 100} {
		tree.Compute(root, Size{width, 100})
		if got, want := tree.Bounds(inner), (Rect{10, 10, width - 20, 10}); got != want {
			t.Errorf("at width %v: %v, want %v", width, got, want)
		}
	}
}

func TestComputeAtAnotherSize(t *testing.T) {
	var tree Tree
	add := func(change func(*Style), children ...LayoutID) LayoutID {
		s := DefaultStyle()
		change(&s)
		return tree.Node(&s, children)
	}
	inner := add(func(s *Style) { s.Size[1] = Px(1) })
	root := add(func(*Style) {}, add(func(s *Style) { s.Size[0], s.Padding[3] = Px(50), Rel(0.1) }, inner))
	for _, width := range []float32{100, 200} {
		tree.Compute(root, Size{width, 100})
		if x := tree.Bounds(inner).X; x != width/10 {
			t.Errorf("padding %v at width %v", x, width)
		}
	}

	half := add(func(s *Style) { s.Size[1] = Rel(0.5) })
	root = add(func(s *Style) { s.Size[1] = Rel(1) }, add(func(s *Style) { s.Size[1], s.Min[1] = Rel(0.8), Px(80) }, half))
	for _, c := range [][2]float32{{unlimited, 0}, {100, 40}} {
		tree.Compute(root, Size{100, c[0]})
		if h := tree.Bounds(half).H; h != c[1] {
			t.Errorf("height %v in a root of height %v, want %v", h, c[0], c[1])
		}
	}
}
