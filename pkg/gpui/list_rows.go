package gpui

import (
	"math"
	"slices"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

// listRows decides which rows of a list are drawn, and where.
type listRows interface {
	// prepaintRows lays out and places the rows of b.
	prepaintRows(b *listBody, w *Window, cx *App)
	// scrollRows moves the rows, down if dy is positive. It reports whether they
	// can move.
	scrollRows(dy float64) bool
}

// listBody is the only child of a list's box. It lays out rows in Prepaint, when
// the size of the box is known.
type listBody struct {
	source     listRows
	box        *DivElement
	view       scene.Bounds // of the box, without its border
	padding    [4]float32   // from the top clockwise
	rows       []listRow
	numbers    map[int]int // of rows, by listRow.index
	placed     []int       // the numbers of rows from the back to the front
	nodes      *rowNodes
	scope      scope
	hitbox     Hitbox
	lineHeight float32
}

// listRow is a row that was laid out in this frame.
type listRow struct {
	child
	index       int
	height      float32
	scope       scope
	first, last int // its elements with IDs are frame.named[first:last]
	placed      bool
}

func clearListBody(b *listBody) {
	b.dropRows()
	*b = listBody{rows: b.rows, numbers: b.numbers, placed: b.placed[:0]}
}

func (b *listBody) dropRows() {
	clear(b.rows)
	clear(b.numbers)
	b.rows = b.rows[:0]
}

// rowNodes finds the row that contains the focus. It holds the rows of the last
// frame.
type rowNodes struct {
	frame uint64
	rows  []rowNode
}

type rowNode struct {
	index int
	node  int32 // in frame.nodes
}

// begin starts a frame. It returns the row with the focus, or -1.
func (n *rowNodes) begin(w *Window) (focused int) {
	focused = -1
	if f := w.shown; w.focus != 0 && f.id == n.frame {
		for at := f.nodeOf(w.focus); at >= 0 && focused < 0; at = f.nodes[at].parent {
			for _, r := range n.rows {
				if r.node == at {
					focused = r.index
				}
			}
		}
	}
	n.frame, n.rows = w.next.id, n.rows[:0]
	return focused
}

// splice follows ListState.Splice.
func (n *rowNodes) splice(from, to, moved int) {
	n.rows = slices.DeleteFunc(n.rows, func(r rowNode) bool { return r.index >= from && r.index < to })
	for i := range n.rows {
		if r := &n.rows[i]; r.index >= to {
			r.index += moved
		}
	}
}

// row returns row index if it was laid out, or nil.
func (b *listBody) row(index int) *listRow {
	if k, ok := b.numbers[index]; ok {
		return &b.rows[k]
	}
	return nil
}

// newList fills the box of a list whose rows come from source.
func newList(id ElementID, source listRows) (*DivElement, *listBody) {
	box, body := Div(), NewElement[listBody]()
	box.id, box.hasID, box.role = id, true, RoleList
	body.source, body.box = source, box
	box.children = append(box.children, child{element: body})
	return box, body
}

// RequestLayout implements Element.
func (b *listBody) RequestLayout(w *Window, _ *App) layout.LayoutID {
	return w.Layout(&emptyStyle, nil)
}

// Prepaint implements Element.
func (b *listBody) Prepaint(w *Window, cx *App, _ scene.Bounds) {
	b.scope = w.scope
	outer, insets, border := w.LayoutBounds(b.box.layoutID), w.tree.Insets(b.box.layoutID), b.box.style.layout.Border
	for i := range border {
		border[i] = notNegative(border[i])
		b.padding[i] = insets[i] - border[i]
	}
	b.view = scene.Bounds{
		X: outer.X + border[3], Y: outer.Y + border[0],
		W: max(outer.W-border[1]-border[3], 0), H: max(outer.H-border[0]-border[2], 0),
	}
	b.hitbox = w.InsertHitbox(outer, HitboxNormal) // beneath the rows
	b.source.prepaintRows(b, w, cx)
	w.scope = b.scope
}

// rowStyle stretches a row to the width of the list, and counts its margins.
var rowStyle = func() layout.Style {
	s := layout.DefaultStyle()
	s.Display, s.Direction = layout.Flex, layout.Column
	return s
}()

// layoutRow lays out e as row index of count rows, and returns its height. A row
// may be as high as it wants if height is not finite.
func (b *listBody) layoutRow(e Element, index, count int, height float32, w *Window, cx *App) *listRow {
	mark := uint64(index+1) * partMark
	r := listRow{child: child{element: e}, index: index, first: len(w.next.named), scope: scope{
		named: b.scope.named, auto: mix(b.scope.auto, mark), seal: mix(mix(b.scope.seal, uint64(count)), mark), in: b.scope.in,
	}}
	w.scope = r.scope
	first := len(w.ids)
	w.ids = append(w.ids, r.requestLayout(w, cx))
	style := rowStyle
	style.Size[0] = Px(max(b.view.W-b.padding[1]-b.padding[3], 0))
	if height-height == 0 {
		style.Size[1] = Px(height)
	}
	row := w.tree.Node(&style, w.ids[first:])
	w.ids = w.ids[:first]
	r.last = len(w.next.named)
	w.tree.Compute(row, layout.Size{W: b.view.W, H: height})
	r.height = w.tree.Bounds(row).H
	if b.numbers == nil {
		b.numbers = map[int]int{}
	}
	b.numbers[index] = len(b.rows)
	b.rows = append(b.rows, r)
	return &b.rows[len(b.rows)-1]
}

// placeRow puts a row at a distance from the top of the view.
func (b *listBody) placeRow(r *listRow, y float32, w *Window, cx *App) {
	outer, outerNode := w.origin, w.node
	w.next.nodes = append(w.next.nodes, dispatchNode{parent: w.node})
	w.node = int32(len(w.next.nodes) - 1)
	b.nodes.rows = append(b.nodes.rows, rowNode{r.index, w.node})
	b.placed = append(b.placed, b.numbers[r.index])
	w.origin, w.scope = scene.Point{X: b.view.X + b.padding[3], Y: b.view.Y + y}, r.scope
	r.prepaint(w, cx)
	r.placed, w.origin, w.node = true, outer, outerNode
}

// Paint implements Element.
func (b *listBody) Paint(w *Window, cx *App, _ scene.Bounds) {
	b.lineHeight = w.text.linePoints()
	w.next.listeners = append(w.next.listeners, b)
	outer := w.scope
	for _, i := range b.placed {
		r := &b.rows[i]
		w.scope = r.scope
		r.paint(w, cx)
	}
	w.scope = outer
}

// mouse implements listener.
func (b *listBody) mouse(e platform.Event, phase Phase, w *Window, _ *App) {
	s, ok := e.(ScrollEvent)
	if !ok || phase != Bubble || w.scrolled || !b.hitbox.scrolls(w) {
		return
	}
	_, y := scrolled(s, b.lineHeight)
	if y == 0 || y != y {
		return
	}
	if b.source.scrollRows(-float64(y)) {
		w.scrolled = true
		w.Refresh()
	}
}

// snap64 rounds a length to physical pixels.
func (w *Window) snap64(v float64) float64 {
	return math.Floor(v*float64(w.scale)+0.5) / float64(w.scale)
}
