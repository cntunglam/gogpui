package text

import "math"

// grid sorts the edges of a shape by the tiles that they touch, one row of tiles
// at a time. A tile gets the edges to its left as a covered area for each row of
// pixels.
type grid struct {
	edges       []pathEdge
	x, y        float64           // of the corner of tile (0, 0), in the space of the edges
	first, last [2]int            // the tiles in use, by column and row
	rows        lists             // edges by row
	touching    lists             // edges by column, in the present row
	ending      lists             // edges by the column to the right of them
	row, column int               // the present tile
	left        [tileSize]float32 // the covered area to the left of the tile
}

// lists holds linked lists of edges.
type lists struct {
	heads []int32 // 1 + the index of an item, or 0
	items []listItem
}

type listItem struct{ edge, next int32 }

func (l *lists) reset(n int) {
	l.items = l.items[:0]
	if n > cap(l.heads) {
		l.heads = make([]int32, n)
	}
	l.heads = l.heads[:n]
	clear(l.heads)
}

func (l *lists) add(list int, edge int32) {
	l.items = append(l.items, listItem{edge, l.heads[list]})
	l.heads[list] = int32(len(l.items))
}

// tileOf returns the tile at a distance from the first corner, within a range.
func tileOf(distance float64, first, last int) int {
	return int(min(max(math.Floor(distance/tileSize), float64(first)), float64(last)))
}

func (g *grid) reset(edges []pathEdge, x, y float64, first, last [2]int) {
	g.edges, g.x, g.y, g.first, g.last, g.row = edges, x, y, first, last, first[1]-1
	g.rows.reset(last[1] - first[1] + 1)
	bottom := float64(last[1]+1) * tileSize
	for i, e := range edges {
		low, high := min(e.y0, e.y1)-y, max(e.y0, e.y1)-y
		if low == high || high <= float64(first[1])*tileSize || low >= bottom {
			continue
		}
		for r := tileOf(low, first[1], last[1]); r <= tileOf(high, first[1], last[1]); r++ {
			g.rows.add(r-first[1], int32(i))
		}
	}
}

// beginRow sorts the edges of a row by column.
func (g *grid) beginRow(row int) {
	g.row, g.column = row, g.first[0]-1
	columns := g.last[0] - g.first[0] + 1
	g.touching.reset(columns)
	g.ending.reset(columns)
	clear(g.left[:])
	top := g.y + float64(row)*tileSize
	for n := g.rows.heads[row-g.first[1]]; n > 0; n = g.rows.items[n-1].next {
		i := g.rows.items[n-1].edge
		e := &g.edges[i]
		x0, x1 := e.x0, e.x1
		if slope := (e.x1 - e.x0) / (e.y1 - e.y0); slope != 0 { // the part in this row
			low, high := min(x0, x1), max(x0, x1)
			at := func(y float64) float64 { return min(max(e.x0+(y-e.y0)*slope, low), high) }
			ya, yb := min(e.y0, e.y1), max(e.y0, e.y1)
			x0, x1 = at(max(ya, top)), at(min(yb, top+tileSize))
		}
		// A pixel more on both sides allows for rounding.
		from, to := min(x0, x1)-g.x-1, max(x0, x1)-g.x+1
		if from >= float64(g.last[0]+1)*tileSize {
			continue
		}
		end := g.first[0]
		if to > float64(g.first[0])*tileSize {
			end = tileOf(to, g.first[0], g.last[0]) + 1
			for c := tileOf(from, g.first[0], g.last[0]); c < end; c++ {
				g.touching.add(c-g.first[0], i)
			}
		}
		if end <= g.last[0] {
			g.ending.add(end-g.first[0], i)
		}
	}
}

// draw adds the edges of a tile to an empty canvas. The tiles of a row are drawn
// from the left to the right.
func (g *grid) draw(c *canvas, column, row int) {
	if row != g.row {
		g.beginRow(row)
	}
	x, y := g.x+float64(column)*tileSize, g.y+float64(row)*tileSize
	for g.column < column {
		g.column++
		for n := g.ending.heads[g.column-g.first[0]]; n > 0; n = g.ending.items[n-1].next {
			e := g.edges[g.ending.items[n-1].edge]
			e.x0, e.x1 = x-1, x-1
			c.add(e, x, y)
		}
	}
	for i := range c.rows {
		g.left[i] += c.rows[i].start
		c.rows[i].start = g.left[i]
	}
	for n := g.touching.heads[column-g.first[0]]; n > 0; n = g.touching.items[n-1].next {
		c.add(g.edges[g.touching.items[n-1].edge], x, y)
	}
}
