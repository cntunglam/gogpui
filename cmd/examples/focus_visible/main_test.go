package main

import (
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
)

func TestFocusVisible(t *testing.T) {
	yellow, green := RGB(0xfbbf24), RGB(0x10b981)
	x := gpuitest.New(t, size, newExample)
	expect := func(when string, want Color) {
		t.Helper()
		var got Color
		for _, q := range x.Scene().Quads {
			if q.BorderWidths != [4]float32{} {
				got = q.BorderColor
			}
		}
		if got != want {
			t.Errorf("%s: border %v, want %v", when, got, want)
		}
	}
	for i, want := range []Color{yellow, green, green} {
		x.Key("tab")
		expect("tab "+string(rune('1'+i)), want)
	}
	for button, want := range map[string]Color{"button/1": yellow, "button/2": {}, "button/3": yellow} {
		x.Click(button)
		expect("a click on "+button, want)
	}
}
