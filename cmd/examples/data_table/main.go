// Command data_table shows 10,000 rows of made-up stock prices with 24 columns.
//
// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Translated and changed from GPUI 0.3.0, examples/data_table.rs. The scroll bar is
// the one of pkg/ui.
package main

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

const total = 10_000

type quote struct {
	name, symbol, dividendDate                                     string
	lastDone, prevClose, open, high, low, volume, turnover         float64
	ttm, marketCap, floatCap, shares                               float64
	dividend, dividendYield, dividendPerShare, dividendPaid, clock float64
}

func randomQuote(r *rand.Rand) *quote {
	between := func(low, high float64) float64 { return low + r.Float64()*(high-low) }
	letter := func() string { return string(rune('A' + r.IntN(26))) }
	q := &quote{prevClose: between(100, 200)}
	q.lastDone = q.prevClose + between(-5, 5)
	q.open = q.prevClose + between(-3, 3)
	q.high = max(q.prevClose+between(0, 10), q.open)
	q.low = min(q.prevClose-between(0, 10), q.open)
	q.clock = float64(r.IntN(86400))
	q.volume = float64(1_000_000 + r.IntN(99_000_000))
	q.turnover = q.lastDone * q.volume
	if r.IntN(2) == 0 {
		q.symbol = fmt.Sprintf("%03d.%d.%s", 100+r.IntN(900), r.IntN(10), letter())
	} else {
		q.symbol = letter() + letter() + "." + letter()
	}
	q.name = fmt.Sprintf("%s %d - #%d", q.symbol, 1+r.IntN(99), 10000+r.IntN(90000))
	q.ttm, q.marketCap, q.shares = between(0, 10), between(1e6, 1e7), between(100, 1000)
	q.floatCap = q.marketCap + between(1e3, 1e4)
	q.dividend, q.dividendYield, q.dividendPerShare, q.dividendPaid = between(0, 10), between(0, 10), between(0, 10), between(0, 10)
	q.dividendDate = fmt.Sprintf("%d-%d-%d", 2000+r.IntN(23), 1+r.IntN(11), 1+r.IntN(27))
	return q
}

func (q *quote) change() float64 { return (q.lastDone - q.prevClose) / q.prevClose * 100 }

// field is a column. The values of a trend are green if the price rose, and red
// otherwise.
type field struct {
	key   string
	width float32
	trend bool
	value func(i int, q *quote) string
}

func number(format string, scale float64, of func(q *quote) float64) func(int, *quote) string {
	return func(_ int, q *quote) string { return fmt.Sprintf(format, of(q)/scale) }
}

func perShare(q *quote) float64 { return q.marketCap / q.shares }

var fields = []field{
	{"id", 64, false, func(i int, _ *quote) string { return fmt.Sprint(i) }},
	{"symbol", 64, false, func(_ int, q *quote) string { return q.symbol }},
	{"name", 180, false, func(_ int, q *quote) string { return q.name }},
	{"last_done", 80, true, number("%.3f", 1, func(q *quote) float64 { return q.lastDone })},
	{"prev_close", 80, true, number("%.3f", 1, func(q *quote) float64 { return q.prevClose })},
	{"open", 80, true, number("%.2f", 1, func(q *quote) float64 { return q.open })},
	{"low", 80, true, number("%.2f", 1, func(q *quote) float64 { return q.low })},
	{"high", 80, true, number("%.2f", 1, func(q *quote) float64 { return q.high })},
	{"ttm", 50, true, number("%.2f", 1, func(q *quote) float64 { return q.ttm })},
	{"market_cap", 96, false, number("%.2f M", 1e6, func(q *quote) float64 { return q.marketCap })},
	{"float_cap", 96, false, number("%.2f M", 1e6, func(q *quote) float64 { return q.floatCap })},
	{"turnover", 120, false, number("%.2f M", 1e6, func(q *quote) float64 { return q.turnover })},
	{"volume", 100, false, number("%.2f M", 1e6, func(q *quote) float64 { return q.volume })},
	{"turnover_ratio", 96, false, number("%.2f%%", 1, func(q *quote) float64 { return q.volume / q.turnover * 100 })},
	{"pe", 64, false, number("%.2f", 1, perShare)},
	{"pb", 64, false, number("%.2f", 1, perShare)},
	{"eps", 64, true, number("%.2f", 1, perShare)},
	{"shares", 96, false, number("%.2f", 1, func(q *quote) float64 { return q.shares })},
	{"dividend", 64, false, number("%.2f", 1, func(q *quote) float64 { return q.dividend })},
	{"yield", 64, false, number("%.2f%%", 1, func(q *quote) float64 { return q.dividendYield })},
	{"dividend_per_share", 64, false, number("%.2f", 1, func(q *quote) float64 { return q.dividendPerShare })},
	{"dividend_date", 96, false, func(_ int, q *quote) string { return q.dividendDate }},
	{"dividend_payment", 64, false, number("%.2f", 1, func(q *quote) float64 { return q.dividendPaid })},
	{"timestamp", 120, true, number("%.0f", 1, func(q *quote) float64 { return q.clock })},
}

type dataTable struct {
	quotes   []*quote
	from, to int // the rows in view
	scroll   UniformListHandle
}

func newDataTable(*Window, *Context[dataTable]) dataTable {
	r := rand.New(rand.NewPCG(1, 2))
	t := dataTable{scroll: NewUniformListHandle()}
	for range total {
		t.quotes = append(t.quotes, randomQuote(r))
	}
	return t
}

func (t *dataTable) row(i int) Element {
	q, trend, bg := t.quotes[i], Red, RGB(0xffffff)
	if q.change() > 0 {
		trend = Green
	}
	if i%2 == 1 {
		bg = RGB(0xfafafa)
	}
	row := Div().ID("quote", i).Flex().BorderB(1).BorderColor(RGB(0xe0e0e0)).Bg(bg).Py(Px(2)).Px(Px(8))
	for _, f := range fields {
		cell := Div().ShrinkNone().Truncate().W(Px(f.width)).Px(Px(4)).Child(Text(f.value(i, q)))
		if f.trend {
			cell.TextColor(trend)
		}
		row.Child(cell)
	}
	return row
}

func (t *dataTable) Render(*Window, *Context[dataTable]) Element {
	line := RGB(0xe0e0e0)
	head := Div().Flex().WFull().OverflowHidden().BorderB(1).BorderColor(line).TextColor(RGB(0x555555)).Bg(RGB(0xf0f0f0)).Py(Px(4)).Px(Px(8)).TextXs()
	for _, f := range fields {
		head.Child(Div().ShrinkNone().Truncate().Px(Px(4)).W(Px(f.width)).Child(Text(strings.ToUpper(strings.ReplaceAll(f.key, "_", " ")))))
	}
	rows := UniformList("items", len(t.quotes), func(from, to int, w *Window, _ *App) []Element {
		if (to > from+1 || len(t.quotes) == 1) && (t.from != from || t.to != to) { // a list also asks for its first row alone, to measure it
			t.from, t.to = from, to
			w.Refresh() // for the line above the table
		}
		items := make([]Element, 0, to-from)
		for i := from; i < to; i++ {
			items = append(items, t.row(i))
		}
		return items
	}).SizeFull().TrackScroll(t.scroll)
	return Div().Bg(White).TextSm().SizeFull().P(Px(16)).Gap(Px(8)).FlexCol().
		Child(Text(fmt.Sprintf("Total %d items, visible range: %d..%d", len(t.quotes), t.from, t.to))).
		Child(Div().FlexCol().Flex1().OverflowHidden().Border(1).BorderColor(line).Rounded(2).
			Child(head).
			Child(Div().Relative().Flex1().MinH(Px(0)).Child(rows).Child(ui.Scrollbar("scrollbar", t.scroll))))
}

var size = scene.Size{W: 1280, H: 1000}

func main() { demo.Run("Data table", size, newDataTable) }
