package text

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync/atomic"

	"golang.org/x/image/colornames"
	"golang.org/x/image/draw"

	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	maxSVGDepth  = 64
	maxFineSide  = 256 // pixels of a drawing up to which it is drawn with finer ones
	maxSVGPoints = 1_000_000
	maxSVGDashes = 256
	maxSVGWork   = 1 << 28 // steps for one drawing, which gets coarser to keep to them
	maxIconWork  = 1 << 25 // the same for a drawing in one color, which is made while a frame is built
	minSVGSide   = 128     // pixels of the coarsest drawing, which leaves out shapes that are too much work
)

// SVG is a drawing read from an SVG file. It does not change.
type SVG struct {
	Width, Height float32 // in points
	id            uint32
	view          [4]float32 // the visible area in the drawing's own units
	fit           svgFit
	shapes        []svgShape
}

// svgFit is how the visible area fills a space with other proportions.
type svgFit struct {
	stretch, cover bool
	alignX, alignY float32 // the share of the free space to the left and above
}

type svgShape struct {
	*Path
	color   [4]float32 // not premultiplied
	current bool       // the color is black in place of the text's
}

type svgPaint struct {
	none    bool
	current bool // the property color, or the color of the text for color itself
	color   [4]float32
}

// svgState holds the properties that elements inherit.
type svgState struct {
	matrix                               Matrix
	fill, stroke                         svgPaint
	fillAlpha, strokeAlpha, alpha, outer float32
	color                                svgPaint
	rule                                 FillRule
	line                                 stroke
	hidden, gone                         bool
}

type svgParser struct {
	svg    *SVG
	points int
}

var svgIDs atomic.Uint32

var errTooComplex = errors.New("text: the SVG has more than a million points")

// ParseSVG reads a drawing. It knows paths, basic shapes, and groups with
// transformations, fills, and strokes of one color. It skips everything else.
func ParseSVG(data []byte) (*SVG, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	black := [4]float32{0, 0, 0, 1}
	states := []svgState{{
		matrix: identity, fill: svgPaint{color: black}, stroke: svgPaint{none: true}, color: svgPaint{current: true, color: black},
		fillAlpha: 1, strokeAlpha: 1, alpha: 1, rule: NonZero, line: stroke{width: 1, miterLimit: 4},
	}}
	var p svgParser
	for {
		t, err := d.Token()
		if err == io.EOF && p.svg != nil {
			return p.svg, nil
		}
		if err != nil {
			return nil, fmt.Errorf("text: cannot read the SVG: %w", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if s := t.Name.Space; s != "" && s != "http://www.w3.org/2000/svg" && !strings.HasPrefix(s, "&") {
				name = ""
			}
			if p.svg == nil {
				if name != "svg" {
					return nil, fmt.Errorf("text: the file is not an SVG but <%s>", t.Name.Local)
				}
				p.svg = &SVG{id: svgIDs.Add(1)}
				p.svg.open(t.Attr)
			} else if name != "g" && !basicShapes[name] || len(states) > maxSVGDepth {
				if err := d.Skip(); err != nil {
					return nil, fmt.Errorf("text: cannot read the SVG: %w", err)
				}
				continue
			}
			s := states[len(states)-1]
			p.apply(&s, t.Attr)
			states = append(states, s)
			if basicShapes[name] && !s.hidden && !s.gone {
				if err := p.shape(name, &s, t.Attr); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if len(states) > 1 {
				states = states[:len(states)-1]
			}
		}
	}
}

var basicShapes = map[string]bool{"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polyline": true, "polygon": true}

func attribute(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name && a.Name.Space == "" {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// open reads the size of the drawing.
func (s *SVG) open(attrs []xml.Attr) {
	var view []float32
	n := numberList{rest: attribute(attrs, "viewBox")}
	for len(view) < 4 {
		v, ok := n.next()
		if !ok {
			break
		}
		view = append(view, v)
	}
	if len(view) < 4 || !(view[2] > 0 && view[3] > 0) {
		view = nil
	}
	size := func(name string) float32 {
		v := attribute(attrs, name)
		if l, ok := svgLength(v, 0); ok && l > 0 {
			return l
		}
		return 0
	}
	w, h := size("width"), size("height")
	if view == nil {
		if w == 0 {
			w = 100
		}
		if h == 0 {
			h = 100
		}
		view = []float32{0, 0, w, h}
	}
	switch { // a missing side follows from the proportions
	case w == 0 && h == 0:
		w, h = view[2], view[3]
	case w == 0:
		w = h * view[2] / view[3]
	case h == 0:
		h = w * view[3] / view[2]
	}
	s.view, s.Width, s.Height = [4]float32(view), w, h

	s.fit = svgFit{alignX: 0.5, alignY: 0.5}
	fields := strings.Fields(attribute(attrs, "preserveAspectRatio"))
	if len(fields) == 0 {
		return
	}
	share := map[string]float32{"Min": 0, "Mid": 0.5, "Max": 1}
	if a := fields[0]; a == "none" {
		s.fit.stretch = true
	} else if len(a) == 8 {
		if x, ok := share[a[1:4]]; ok {
			s.fit.alignX = x
		}
		if y, ok := share[a[5:8]]; ok {
			s.fit.alignY = y
		}
	}
	s.fit.cover = len(fields) > 1 && fields[1] == "slice"
}

// apply sets the properties that attributes give an element.
func (p *svgParser) apply(s *svgState, attrs []xml.Attr) {
	var style string
	s.outer = s.alpha
	for _, a := range attrs {
		if a.Name.Space != "" {
			continue
		}
		switch a.Name.Local {
		case "style":
			style = a.Value
		case "transform":
			s.matrix = svgTransform(a.Value).then(s.matrix)
		default:
			p.property(s, a.Name.Local, a.Value)
		}
	}
	for _, d := range strings.Split(style, ";") {
		if name, value, ok := strings.Cut(d, ":"); ok {
			value, _, _ = strings.Cut(value, "!")
			p.property(s, strings.ToLower(strings.TrimSpace(name)), value)
		}
	}
}

func (p *svgParser) property(s *svgState, name, value string) {
	value = strings.TrimSpace(value)
	number := func(to *float32, low float32) {
		if v, ok := svgLength(value, p.svg.diagonal()); ok && v >= low {
			*to = v
		}
	}
	alpha := func(to *float32, outer float32) {
		if v, ok := svgLength(value, 1); ok {
			*to = outer * min(max(v, 0), 1)
		}
	}
	switch name {
	case "color":
		if c, ok := svgColor(value); ok && !c.current {
			s.color = c
		}
	case "fill":
		if c, ok := svgColor(value); ok {
			s.fill = c
		}
	case "stroke":
		if c, ok := svgColor(value); ok {
			s.stroke = c
		}
	case "opacity":
		alpha(&s.alpha, s.outer)
	case "fill-opacity":
		alpha(&s.fillAlpha, 1)
	case "stroke-opacity":
		alpha(&s.strokeAlpha, 1)
	case "fill-rule":
		switch value {
		case "evenodd":
			s.rule = EvenOdd
		case "nonzero":
			s.rule = NonZero
		}
	case "stroke-width":
		number(&s.line.width, 0)
	case "stroke-miterlimit":
		number(&s.line.miterLimit, 1)
	case "stroke-dashoffset":
		number(&s.line.dashOffset, float32(math.Inf(-1)))
	case "stroke-linecap":
		switch value {
		case "butt":
			s.line.cap = CapButt
		case "round":
			s.line.cap = CapRound
		case "square":
			s.line.cap = CapSquare
		}
	case "stroke-linejoin":
		switch value {
		case "miter", "miter-clip", "arcs":
			s.line.join = JoinMiter
		case "round":
			s.line.join = JoinRound
		case "bevel":
			s.line.join = JoinBevel
		}
	case "stroke-dasharray":
		s.line.dash = nil
		for _, f := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
			v, ok := svgLength(f, p.svg.diagonal())
			if !ok {
				s.line.dash = nil
				break
			}
			if s.line.dash = append(s.line.dash, v); len(s.line.dash) > maxSVGDashes {
				s.line.dash = nil
				break
			}
		}
	case "visibility":
		s.hidden = value == "hidden" || value == "collapse"
	case "display":
		s.gone = s.gone || value == "none"
	}
}

func (s *SVG) diagonal() float32 {
	return float32(math.Hypot(float64(s.view[2]), float64(s.view[3])) / math.Sqrt2)
}

// shape adds a basic shape to the drawing.
func (p *svgParser) shape(name string, s *svgState, attrs []xml.Attr) error {
	view := p.svg.view
	get := func(name string, whole float32) float32 {
		v, _ := svgLength(attribute(attrs, name), whole)
		return v
	}
	b := NewPath()
	switch name {
	case "path":
		svgPath(b, attribute(attrs, "d"), maxSVGPoints-p.points)
	case "rect":
		x, y, w, h := get("x", view[2]), get("y", view[3]), get("width", view[2]), get("height", view[3])
		rx, okX := svgLength(attribute(attrs, "rx"), view[2])
		ry, okY := svgLength(attribute(attrs, "ry"), view[3])
		if !okX {
			rx = ry
		} else if !okY {
			ry = rx
		}
		if !(w > 0 && h > 0) {
			return nil
		}
		if rx, ry = min(rx, w/2), min(ry, h/2); !(rx > 0 && ry > 0) {
			b.MoveTo(x, y).LineTo(x+w, y).LineTo(x+w, y+h).LineTo(x, y+h).Close()
			break
		}
		b.MoveTo(x+rx, y).LineTo(x+w-rx, y).ArcTo(rx, ry, 0, false, true, x+w, y+ry).
			LineTo(x+w, y+h-ry).ArcTo(rx, ry, 0, false, true, x+w-rx, y+h).
			LineTo(x+rx, y+h).ArcTo(rx, ry, 0, false, true, x, y+h-ry).
			LineTo(x, y+ry).ArcTo(rx, ry, 0, false, true, x+rx, y).Close()
	case "circle", "ellipse":
		x, y := get("cx", view[2]), get("cy", view[3])
		rx, ry := get("rx", view[2]), get("ry", view[3])
		if name == "circle" {
			rx = get("r", p.svg.diagonal())
			ry = rx
		}
		if !(rx > 0 && ry > 0) {
			return nil
		}
		b.MoveTo(x+rx, y)
		for _, to := range [][2]float32{{x, y + ry}, {x - rx, y}, {x, y - ry}, {x + rx, y}} {
			b.ArcTo(rx, ry, 0, false, true, to[0], to[1])
		}
		b.Close()
	case "line":
		b.MoveTo(get("x1", view[2]), get("y1", view[3])).LineTo(get("x2", view[2]), get("y2", view[3]))
	case "polyline", "polygon":
		n := numberList{rest: attribute(attrs, "points")}
		for i := 0; p.points+i <= maxSVGPoints; i++ {
			x, ok := n.next()
			y, ok2 := n.next()
			if !ok || !ok2 {
				break
			}
			if i == 0 {
				b.MoveTo(x, y)
			} else {
				b.LineTo(x, y)
			}
		}
		if name == "polygon" {
			b.Close()
		}
	}
	if p.points += len(b.segments); p.points > maxSVGPoints {
		return errTooComplex
	}
	b.matrix, b.rule, b.stroke = s.matrix, s.rule, s.line
	add := func(c svgPaint, alpha float32) {
		if c.current {
			c = s.color
		}
		c.color[3] *= alpha * s.alpha
		if c.none || c.color[3] <= 0 {
			return
		}
		if path, err := b.Build(); err == nil { // others have numbers without a meaning
			p.svg.shapes = append(p.svg.shapes, svgShape{path, c.color, c.current})
		}
	}
	add(s.fill, s.fillAlpha)
	if s.line.width > 0 {
		b.stroked = true
		add(s.stroke, s.strokeAlpha)
	}
	return nil
}

// numberList reads numbers whose separators are optional.
type numberList struct{ rest string }

func (n *numberList) skip() {
	n.rest = strings.TrimLeft(n.rest, " \t\r\n\f")
	if after, ok := strings.CutPrefix(n.rest, ","); ok {
		n.rest = strings.TrimLeft(after, " \t\r\n\f")
	}
}

// next returns the next number, which ends where it cannot go on.
func (n *numberList) next() (float32, bool) {
	n.skip()
	s, i := n.rest, 0
	digits := func() bool {
		from := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		return i > from
	}
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	ok := digits()
	if i < len(s) && s[i] == '.' {
		i++
		ok = digits() || ok
	}
	if !ok {
		return 0, false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		end := i
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if !digits() { // the letter belongs to a unit, such as em
			i = end
		}
	}
	v, err := strconv.ParseFloat(s[:i], 32)
	if err != nil {
		return 0, false
	}
	n.rest = s[i:]
	return float32(v), true
}

// flag returns the next digit of an arc's flags.
func (n *numberList) flag() (on, ok bool) {
	n.skip()
	if n.rest == "" || n.rest[0] != '0' && n.rest[0] != '1' {
		return false, false
	}
	on = n.rest[0] == '1'
	n.rest = n.rest[1:]
	return on, true
}

var svgUnits = map[string]float32{"": 1, "px": 1, "pt": 4. / 3, "pc": 16, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4, "em": 16, "rem": 16, "ex": 8}

// svgLength reads a number with a unit. A percentage is a part of whole.
func svgLength(s string, whole float32) (float32, bool) {
	n := numberList{rest: s}
	v, ok := n.next()
	if !ok {
		return 0, false
	}
	unit := strings.TrimSpace(n.rest)
	if unit == "%" {
		return v * whole / 100, true
	}
	f, ok := svgUnits[strings.ToLower(unit)]
	return v * f, ok && finite(v*f)
}

// svgPath adds the commands of a path, up to the first mistake.
func svgPath(b *PathBuilder, data string, limit int) {
	n := numberList{rest: data}
	var command byte
	var control [2]float32 // the last control point, for S and T
	var last byte          // the command before, in upper case
	for len(b.segments) <= limit {
		n.skip()
		if n.rest == "" {
			return
		}
		if c := n.rest[0]; strings.IndexByte("MmLlHhVvCcSsQqTtAaZz", c) >= 0 {
			command, n.rest = c, n.rest[1:]
		} else if command == 0 || command == 'Z' || command == 'z' {
			return
		}
		kind := command &^ 0x20
		if last == 0 && kind != 'M' {
			return
		}
		at := b.current
		var from [2]float32
		if command != kind {
			from = at
		}
		var v [6]float32
		count := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 3}[kind]
		for i := range count {
			var ok bool
			if v[i], ok = n.next(); !ok {
				return
			}
			if kind != 'A' && kind != 'H' && kind != 'V' {
				v[i] += from[i%2]
			}
		}
		mirrored := func(after string) [2]float32 {
			if strings.IndexByte(after, last) < 0 {
				return at
			}
			return [2]float32{2*at[0] - control[0], 2*at[1] - control[1]}
		}
		switch kind {
		case 'M':
			b.MoveTo(v[0], v[1])
			command = 'L' | command&0x20 // for further points
		case 'L':
			b.LineTo(v[0], v[1])
		case 'H':
			b.LineTo(v[0]+from[0], at[1])
		case 'V':
			b.LineTo(at[0], v[0]+from[1])
		case 'C':
			b.CubicTo(v[0], v[1], v[2], v[3], v[4], v[5])
			control = [2]float32{v[2], v[3]}
		case 'S':
			c := mirrored("CS")
			b.CubicTo(c[0], c[1], v[0], v[1], v[2], v[3])
			control = [2]float32{v[0], v[1]}
		case 'Q':
			b.QuadTo(v[0], v[1], v[2], v[3])
			control = [2]float32{v[0], v[1]}
		case 'T':
			control = mirrored("QT")
			b.QuadTo(control[0], control[1], v[0], v[1])
		case 'A':
			large, ok1 := n.flag()
			sweep, ok2 := n.flag()
			x, ok3 := n.next()
			y, ok4 := n.next()
			if !ok1 || !ok2 || !ok3 || !ok4 {
				return
			}
			b.ArcTo(v[0], v[1], v[2], large, sweep, x+from[0], y+from[1])
		case 'Z':
			b.Close()
		}
		last = kind
	}
}

// svgTransform reads a list of transformations. A mistake makes it the identity.
func svgTransform(s string) Matrix {
	m := identity
	for {
		s = strings.TrimLeft(s, " \t\r\n,")
		if s == "" {
			return m
		}
		name, rest, ok := strings.Cut(s, "(")
		args, after, ok2 := strings.Cut(rest, ")")
		if !ok || !ok2 {
			return identity
		}
		s = after
		var v []float32
		n := numberList{rest: args}
		for len(v) < 7 {
			a, ok := n.next()
			if !ok {
				break
			}
			v = append(v, a)
		}
		tan := func(degrees float32) float32 { return float32(math.Tan(float64(degrees) * math.Pi / 180)) }
		var t Matrix
		switch name = strings.TrimSpace(name); {
		case name == "matrix" && len(v) == 6:
			t = Matrix(v)
		case name == "translate" && len(v) == 1:
			t = Matrix{1, 0, 0, 1, v[0], 0}
		case name == "translate" && len(v) == 2:
			t = Matrix{1, 0, 0, 1, v[0], v[1]}
		case name == "scale" && len(v) == 1:
			t = Matrix{v[0], 0, 0, v[0], 0, 0}
		case name == "scale" && len(v) == 2:
			t = Matrix{v[0], 0, 0, v[1], 0, 0}
		case name == "rotate" && len(v) == 1:
			t = Rotation(v[0])
		case name == "rotate" && len(v) == 3:
			t = Matrix{1, 0, 0, 1, -v[1], -v[2]}.then(Rotation(v[0])).then(Matrix{1, 0, 0, 1, v[1], v[2]})
		case name == "skewX" && len(v) == 1:
			t = Matrix{1, 0, tan(v[0]), 1, 0, 0}
		case name == "skewY" && len(v) == 1:
			t = Matrix{1, tan(v[0]), 0, 1, 0, 0}
		default:
			return identity
		}
		m = t.then(m)
	}
}

// svgColor reads a color. A reference, such as to a gradient, becomes the color
// that follows it, or else the current one.
func svgColor(s string) (svgPaint, bool) {
	s = strings.ToLower(s)
	if strings.HasPrefix(s, "url(") {
		_, after, _ := strings.Cut(s, ")")
		if after = strings.TrimSpace(after); !strings.HasPrefix(after, "url(") {
			if c, ok := svgColor(after); ok {
				return c, true
			}
		}
		return svgPaint{current: true}, true
	}
	solid := func(r, g, b, a float32) (svgPaint, bool) {
		return svgPaint{color: [4]float32{min(max(r, 0), 1), min(max(g, 0), 1), min(max(b, 0), 1), min(max(a, 0), 1)}}, true
	}
	switch s {
	case "none", "transparent":
		return svgPaint{none: true}, true
	case "currentcolor":
		return svgPaint{current: true}, true
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		if len(hex) == 3 || len(hex) == 4 {
			var long []byte
			for i := range len(hex) {
				long = append(long, hex[i], hex[i])
			}
			hex = string(long)
		}
		if len(hex) == 6 {
			hex += "ff"
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil || len(hex) != 8 {
			return svgPaint{}, false
		}
		return solid(float32(v>>24)/255, float32(v>>16&255)/255, float32(v>>8&255)/255, float32(v&255)/255)
	}
	if name, args, ok := strings.Cut(s, "("); ok {
		parts := strings.FieldsFunc(args, func(r rune) bool { return strings.ContainsRune(" ,/)\t\r\n", r) })
		if len(parts) != 3 && len(parts) != 4 {
			return svgPaint{}, false
		}
		v := [4]float32{3: 1}
		for i, part := range parts {
			whole, unit := float32(255), float32(255)
			switch {
			case i == 3:
				whole, unit = 1, 1
			case strings.HasPrefix(name, "hsl") && i == 0:
				part, whole, unit = strings.TrimSuffix(part, "deg"), 360, 360
			case strings.HasPrefix(name, "hsl"):
				whole, unit = 1, 1
			}
			n, ok := svgLength(part, whole)
			if !ok {
				return svgPaint{}, false
			}
			v[i] = n / unit
		}
		switch name {
		case "rgb", "rgba":
			return solid(v[0], v[1], v[2], v[3])
		case "hsl", "hsla":
			hue, s, l := v[0]-float32(math.Floor(float64(v[0]))), min(max(v[1], 0), 1), min(max(v[2], 0), 1)
			channel := func(n float32) float32 {
				k := float32(math.Mod(float64(n+hue*12), 12))
				return l - s*min(l, 1-l)*max(-1, min(k-3, 9-k, 1))
			}
			return solid(channel(0), channel(8), channel(4), v[3])
		}
		return svgPaint{}, false
	}
	c, ok := colornames.Map[s]
	if !ok {
		return svgPaint{}, false
	}
	c = color.RGBA(c)
	return solid(float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, 1)
}

// matrix maps the drawing to an area of w by h pixels.
func (s *SVG) matrix(w, h float32) Matrix {
	x, y := w/s.view[2], h/s.view[3]
	if !s.fit.stretch {
		if x > y == s.fit.cover {
			y = x
		} else {
			x = y
		}
	}
	return Matrix{x, 0, 0, y, (w-s.view[2]*x)*s.fit.alignX - s.view[0]*x, (h-s.view[3]*y)*s.fit.alignY - s.view[1]*y}
}

// fitted calls draw with the size in pixels at which a drawing of w by h pixels takes
// about as many steps as work, and with the finer pixels for each of them. If that
// was too optimistic, draw is called again with a coarser size.
func (s *SVG) fitted(w, h, work int, draw func(w, h, fine int) drawResult) {
	// Areas that overlap within a pixel, such as the inner side of a stroke's
	// tight curve, count twice. Smaller pixels make that invisible.
	fine := 1
	if max(w, h) <= maxFineSide {
		fine = 4
	}
	coarser := func() bool {
		switch {
		case fine > 1:
			fine = 1
		case max(w, h) > minSVGSide:
			w, h = max((w+1)/2, 1), max((h+1)/2, 1)
		default:
			return false
		}
		return true
	}
	for s.pixels(w, h, fine) > float64(work)*3/4 && coarser() {
	}
	for {
		switch draw(w, h, fine) {
		case drawnWhole:
			return
		case tooLarge:
			if coarser() {
				coarser() // the estimate was far off
				continue
			}
		}
		slog.Warn("text: an SVG is too complex and lacks some shapes")
		return
	}
}

type drawResult uint8

const (
	drawnWhole drawResult = iota
	tooLarge              // for the steps that were allowed
	tooComplex            // at any size
)

// pixels estimates how many pixels all shapes together touch.
func (s *SVG) pixels(w, h, fine int) (sum float64) {
	f := float32(fine)
	m := s.matrix(float32(w), float32(h)).then(Matrix{f, 0, 0, f})
	right, bottom := float64(w*fine), float64(h*fine)
	for i := range s.shapes {
		placed, ok := s.shapes[i].placed(m)
		if !ok {
			continue
		}
		b := s.shapes[i].shape.reach(placed)
		dx, dy := float64(placed[4]), float64(placed[5])
		sum += max(min(b.x1+dx, right)-max(b.x0+dx, 0), 0) * max(min(b.y1+dy, bottom)-max(b.y0+dy, 0), 0)
	}
	return sum
}

// placed returns the matrix of a shape within the drawing, or false if it is not
// finite.
func (c *svgShape) placed(m Matrix) (Matrix, bool) {
	p := c.matrix
	p[4], p[5] = c.x, c.y
	p = p.then(m)
	return p, finite(p[:]...)
}

// draw rasterizes the shapes from the back to the front on w by h pixels, and
// passes on the coverage of the part that each one touches. It stops
// when that takes more steps than work.
func (s *SVG) draw(r *rasterizer, w, h, fine, work int, add func(c *svgShape, x, y, w, h int, coverage []byte)) drawResult {
	allowed, lines := work, 0 // steps, and those that a lower resolution does not save
	stopped := func() drawResult {
		if lines > allowed/2 {
			return tooComplex
		}
		return tooLarge
	}
	m := s.matrix(float32(w), float32(h)).then(Matrix{float32(fine), 0, 0, float32(fine)})
	var pixels []byte
	for i := range s.shapes {
		c := &s.shapes[i]
		placed, ok := c.placed(m)
		if !ok {
			continue
		}
		dx, dy, f := float64(placed[4]), float64(placed[5]), float64(fine)
		work -= len(c.shape.segments)
		if b := c.shape.reach(placed); b.x1+dx < 0 || b.y1+dy < 0 || b.x0+dx > float64(w)*f || b.y0+dy > float64(h)*f {
			continue
		}
		edges := r.outlineIn(c.shape, placed)
		lines += 4 * len(edges)
		if work -= 4 * len(edges); work < 0 {
			return stopped()
		}
		b := boundsOf(edges)
		x0, y0 := max(math.Floor((b.x0+dx)/f), 0), max(math.Floor((b.y0+dy)/f), 0)
		x1, y1 := min(math.Ceil((b.x1+dx)/f), float64(w)), min(math.Ceil((b.y1+dy)/f), float64(h))
		if !(x0 < x1 && y0 < y1) {
			continue
		}
		cw, ch := int(x1-x0), int(y1-y0)
		fw, fh := cw*fine, ch*fine
		if work -= fw * fh; work < 0 {
			return stopped()
		}
		r.canvas.reset(fw, fh)
		for _, e := range edges {
			r.canvas.add(e, x0*f-dx, y0*f-dy)
			if r.canvas.steps > work {
				break
			}
		}
		if n := fw * fh; n > cap(pixels) {
			pixels = make([]byte, n)
		}
		r.canvas.coverage(c.rule, pixels[:fw*fh], fw)
		if work -= r.canvas.steps; work < 0 {
			return stopped()
		}
		if fine > 1 {
			shrinkCoverage(pixels, cw, ch, fine)
		}
		add(c, int(x0), int(y0), cw, ch, pixels[:cw*ch])
	}
	return drawnWhole
}

// shrinkCoverage replaces the first w*fine by h*fine pixels by the averages of
// squares, which take the first w by h.
func shrinkCoverage(pixels []byte, w, h, fine int) {
	for y := range h {
		for x := range w {
			sum := fine * fine / 2
			for v := range fine {
				at := (y*fine+v)*w*fine + x*fine
				for _, p := range pixels[at : at+fine] {
					sum += int(p)
				}
			}
			pixels[y*w+x] = byte(sum / (fine * fine))
		}
	}
}

// Image draws the SVG on w by h pixels. It returns premultiplied BGRA.
func (s *SVG) Image(w, h int) []byte {
	var out *image.RGBA // with red and blue exchanged
	r := new(rasterizer)
	// Large drawings are made in the background and may take longer.
	work := max(maxSVGWork, 64*w*h)
	s.fitted(w, h, work, func(w, h, fine int) drawResult {
		out = image.NewRGBA(image.Rect(0, 0, w, h))
		return s.draw(r, w, h, fine, work, func(c *svgShape, x, y, cw, ch int, coverage []byte) {
			for v := range ch {
				row := out.Pix[4*((y+v)*w+x):]
				for u, a := range coverage[v*cw : (v+1)*cw] {
					if a == 0 {
						continue
					}
					alpha := c.color[3] * float32(a) / 255
					p := row[4*u : 4*u+4]
					for i, channel := range [4]float32{c.color[2], c.color[1], c.color[0], 1} {
						p[i] = byte(channel*alpha*255 + float32(p[i])*(1-alpha) + 0.5)
					}
				}
			}
		})
	})
	return enlarged(out, w, h).Pix
}

// enlarged returns a picture at w by h pixels.
func enlarged(m *image.RGBA, w, h int) *image.RGBA {
	if m.Rect.Dx() == w && m.Rect.Dy() == h {
		return m
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(out, out.Rect, m, m.Rect, draw.Src, nil)
	return out
}

// mask draws the SVG in one color on w by h pixels, with an empty edge of pad
// pixels.
func (s *SVG) mask(r *rasterizer, w, h, pad int) bitmap {
	var out []byte
	width := 0
	s.fitted(w, h, maxIconWork, func(w, h, fine int) drawResult {
		out, width = make([]byte, w*h), w
		return s.draw(r, w, h, fine, maxIconWork, func(c *svgShape, x, y, cw, ch int, coverage []byte) {
			for v := range ch {
				row := out[(y+v)*w+x:]
				for u, a := range coverage[v*cw : (v+1)*cw] {
					alpha := c.color[3] * float32(a) / 255
					row[u] = byte(alpha*255 + float32(row[u])*(1-alpha) + 0.5)
				}
			}
		})
	})
	if len(out) != w*h {
		small := image.NewRGBA(image.Rect(0, 0, width, len(out)/width))
		for i, a := range out {
			small.Pix[4*i], small.Pix[4*i+3] = a, 255
		}
		large := enlarged(small, w, h)
		out = make([]byte, w*h)
		for i := range out {
			out[i] = large.Pix[4*i]
		}
	}
	b := bitmap{w: w + 2*pad, h: h + 2*pad}
	b.pixels = make([]byte, (b.w+1)*(b.h+1))
	for y := range h {
		copy(b.pixels[(y+pad)*(b.w+1)+pad:], out[y*w:(y+1)*w])
	}
	return b
}

const (
	svgFont    = pathFont - 1 // of glyphKeys that belong to drawings
	maxSVGSide = 1024         // of a bitmap in the atlas
)

// DrawSVG adds a drawing in one color to the scene. It fills bounds, in points.
// The transformation is relative to their center. The color is premultiplied.
func (a *Atlas) DrawSVG(s *SVG, b scene.Bounds, m Matrix, color [4]float32, mask scene.Bounds) {
	a.drawSVG(s, b, m, nil, color, mask, 0)
}

// DrawMovingSVG is like DrawSVG for a drawing whose sprite MoveSprite moves later.
// The scene keeps the area of the given poses for it, which DrawMovingSVG returns in
// physical pixels. The sprite gets the ID. drawn reports whether there is a sprite.
func (a *Atlas) DrawMovingSVG(s *SVG, b scene.Bounds, m Matrix, poses []Matrix, color [4]float32, mask scene.Bounds, id uint32) (area scene.Bounds, drawn bool) {
	return a.drawSVG(s, b, m, poses, color, mask, id)
}

// MoveSprite changes the transformation of a sprite from DrawMovingSVG. It reports
// whether the sprite stays in its area.
func (a *Atlas) MoveSprite(s *scene.MonochromeSprite, m Matrix, area scene.Bounds) (inside bool) {
	if !m.Finite() {
		return true
	}
	s.Transform, s.Translation = [4]float32{m[0], m[1], m[2], m[3]}, [2]float32{m[4] * a.scale, m[5] * a.scale}
	const slack = 0.5
	b := a.around(s.Bounds, m)
	return b.X >= area.X-slack && b.Y >= area.Y-slack && b.X+b.W <= area.X+area.W+slack && b.Y+b.H <= area.Y+area.H+slack
}

// Finite reports whether the matrix has neither infinities nor NaN.
func (m Matrix) Finite() bool { return finite(m[:]...) }

// around returns what a sprite covers when m moves it about its center.
func (a *Atlas) around(b [4]float32, m Matrix) scene.Bounds {
	w := max(m[0], -m[0])*b[2] + max(m[2], -m[2])*b[3]
	h := max(m[1], -m[1])*b[2] + max(m[3], -m[3])*b[3]
	return scene.Bounds{X: b[0] + b[2]/2 + m[4]*a.scale - w/2, Y: b[1] + b[3]/2 + m[5]*a.scale - h/2, W: w, H: h}
}

func (a *Atlas) drawSVG(s *SVG, b scene.Bounds, m Matrix, poses []Matrix, color [4]float32, mask scene.Bounds, id uint32) (moves scene.Bounds, drawn bool) {
	scale := float64(a.scale)
	area := [4]float32{b.X * a.scale, b.Y * a.scale, b.W * a.scale, b.H * a.scale}
	stretch := m.stretch()
	for _, p := range poses {
		if p.Finite() {
			stretch = max(stretch, p.stretch())
		}
	}
	if !finite(area[:]...) || !finite(m[:]...) || !(area[2] > 0 && area[3] > 0 && stretch > 0) {
		return moves, false
	}
	upright := poses == nil && m == Matrix{1, 0, 0, 1, m[4], m[5]}
	// Bitmaps fit exactly when they are not turned. Others have a size that is a
	// power of 2 larger, so that an animation does not need one for each frame.
	w, h := math.Max(math.Round(float64(area[2])), 1), math.Max(math.Round(float64(area[3])), 1)
	if upright {
		x, y := math.Round(float64(b.X+m[4])*scale), math.Round(float64(b.Y+m[5])*scale)
		area = [4]float32{float32(x), float32(y), float32(w), float32(h)}
		m[4], m[5] = 0, 0
	}
	bw, bh := w, h
	if stretch > 1 {
		grow := math.Exp2(math.Ceil(math.Log2(float64(stretch)) - 0.01))
		bw, bh = w*grow, h*grow
	}
	if longest := math.Max(bw, bh); longest > maxSVGSide {
		bw, bh = math.Max(math.Round(bw*maxSVGSide/longest), 1), math.Max(math.Round(bh*maxSVGSide/longest), 1)
	}
	clip := [4]float32{mask.X * a.scale, mask.Y * a.scale, mask.W * a.scale, mask.H * a.scale}
	// The bitmap has an empty edge, which smooths the drawing's own when it turns.
	padX, padY := area[2]/float32(bw), area[3]/float32(bh)
	sprite := scene.MonochromeSprite{
		Bounds:      [4]float32{area[0] - padX, area[1] - padY, area[2] + 2*padX, area[3] + 2*padY},
		ContentMask: clip,
		Color:       color,
		Transform:   [4]float32{m[0], m[1], m[2], m[3]},
		Translation: [2]float32{m[4] * a.scale, m[5] * a.scale},
		ID:          id,
	}
	cx, cy := area[0]+area[2]/2, area[1]+area[3]/2
	reach := (area[2] + area[3] + 2*padX + 2*padY) * float32(stretch)
	x0, y0 := cx+sprite.Translation[0], cy+sprite.Translation[1]
	x1, y1 := x0, y0
	for _, p := range poses {
		if !p.Finite() {
			continue
		}
		x, y := cx+p[4]*a.scale, cy+p[5]*a.scale
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	if x1+reach < clip[0] || y1+reach < clip[1] || x0-reach > clip[0]+clip[2] || y0-reach > clip[1]+clip[3] {
		return moves, false
	}
	var e *glyphEntry
	for halved := 0; e == nil; bw, bh, halved = math.Ceil(bw/2), math.Ceil(bh/2), halved+1 { // at a lower resolution if there is no room
		key := glyphKey{svgFont, s.id, uint32(bw), uint32(bh)}
		least := math.Max(bw, bh) <= 16
		e = a.glyphs.entries[key]
		if (e == nil || e.counted != a.frame) && !least && !a.iconFits(int(bw+3)*int(bh+3), halved) {
			e = nil
			continue
		}
		// Without a place there is no need for the bitmap.
		if e == nil && a.glyphs.place(int(bw)+3, int(bh)+3) != nil {
			e = a.glyphs.add(key, s.mask(&a.raster, int(bw), int(bh), 1))
		}
		if e == nil && least {
			a.full()
			return moves, false
		}
	}
	e.shelf.used = a.frame
	if e.counted != a.frame {
		e.counted = a.frame
		a.icons += (e.w + 1) * e.shelf.h
	}
	sprite.AtlasBounds = [4]float32{float32(e.x), float32(e.y), float32(e.w), float32(e.h)}
	if !upright { // linear sampling reaches half a pixel further
		for i, pad := range [2]float32{padX, padY} {
			sprite.Bounds[i] += pad / 2
			sprite.Bounds[i+2] -= pad
			sprite.AtlasBounds[i] += 0.5
			sprite.AtlasBounds[i+2]--
		}
	}
	if poses == nil {
		a.scene.AddMonochromeSprite(sprite)
		return moves, true
	}
	moves = a.around(sprite.Bounds, m)
	for _, p := range poses {
		if p.Finite() {
			b := a.around(sprite.Bounds, p)
			x, y := min(moves.X, b.X), min(moves.Y, b.Y)
			moves = scene.Bounds{X: x, Y: y, W: max(moves.X+moves.W, b.X+b.W) - x, H: max(moves.Y+moves.H, b.Y+b.H) - y}
		}
	}
	return moves, a.scene.AddMovingSprite(sprite, moves)
}
