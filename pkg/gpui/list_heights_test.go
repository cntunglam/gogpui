package gpui

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHeights(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for round := range 60 {
		var h heights
		var model []float32 // -1 is unknown
		splice := func(from, to, count int) {
			h.splice(from, to, count)
			model = slices.Replace(model, from, to, slices.Repeat([]float32{-1}, count)...)
		}
		splice(0, 0, r.IntN(3000))
		for step := range 400 {
			if len(model) == 0 || r.IntN(4) == 0 {
				from := r.IntN(len(model) + 1)
				to := from + r.IntN(min(len(model)-from, []int{2, 40, 2000}[r.IntN(3)])+1)
				splice(from, to, r.IntN([]int{2, 40, 2000}[r.IntN(3)]))
			} else {
				i := r.IntN(len(model))
				model[i] = float32(r.IntN(200)) / 2
				h.set(i, model[i])
			}
			known, sum := 0, 0.0
			for _, v := range model {
				if v >= 0 {
					known++
					sum += float64(v)
				}
			}
			if h.count != len(model) || h.known != known || h.sum != sum {
				t.Fatalf("round %d, step %d: %d rows, %d known, sum %v; want %d, %d, %v", round, step, h.count, h.known, h.sum, len(model), known, sum)
			}
			average := h.average()
			goal := r.IntN(len(model) + 1)
			y := 0.0
			for _, v := range model[:goal] {
				y += orAverage(map[bool]float32{true: v, false: unknownHeight}[v >= 0], average)
			}
			if got := h.top(goal); max(got-y, y-got) > 1e-6*(1+y) {
				t.Fatalf("row %d is at %v, want %v", goal, got, y)
			}
			if row, rest := h.at(y + 0.01); row < len(model) {
				if back := h.top(row) + rest; rest < 0 || max(back-y-0.01, y+0.01-back) > 1e-6*(1+y) {
					t.Fatalf("%v is %v below row %d, which is %v", y, rest, row, back)
				}
			}
		}
	}
}

func TestHeightsStaySmall(t *testing.T) {
	var h heights
	h.splice(0, 0, 1_000_000)
	for i := range 1000 {
		h.set(i*1000, 20)
	}
	if n := len(h.blocks); n > 2100 {
		t.Errorf("%d blocks", n)
	}
	h = heights{}
	for i := range 20_000 { // a chat grows row by row
		h.splice(i, i, 1)
		h.set(i, 20)
	}
	if n := len(h.blocks); n > 200 {
		t.Errorf("%d blocks for rows that were added one by one", n)
	}
}

func TestUnknownHeights(t *testing.T) {
	var h heights
	h.splice(0, 0, 1000)
	missing := map[int]bool{}
	for i := range 1000 {
		if i%97 == 3 || i > 700 && i < 990 {
			missing[i] = true
		} else {
			h.set(i, 5)
		}
	}
	h.splice(20, 30, 4)
	n := 0
	for i := h.unknown(0); i < h.count; i = h.unknown(i + 1) {
		old := i
		if i >= 24 {
			old += 6
		}
		if n++; !(i >= 20 && i < 24) && !missing[old] {
			t.Errorf("row %d counts as unknown", i)
		}
	}
	if n != h.count-h.known {
		t.Errorf("%d unknown rows, want %d", n, h.count-h.known)
	}
}
