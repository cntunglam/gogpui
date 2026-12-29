//go:build darwin

package appkit

import (
	"slices"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// PopUpButton lets the user choose one of several items from a menu.
type PopUpButton struct {
	*control
	items *[]string
}

// NewPopUpButton returns a button that shows the first of the items.
func NewPopUpButton(items []string, w *gpui.Window, cx *gpui.App) gpui.Entity[PopUpButton] {
	return gpui.NewEntity(cx, func(cx *gpui.Context[PopUpButton]) PopUpButton {
		view := alloc("NSPopUpButton").Send(objcrt.Sel("initWithFrame:pullsDown:"), objcrt.CGRect{W: 100, H: 24}, false)
		p := PopUpButton{attach(&control{part{margin: ring, radius: corner}}, view, w, cx), new([]string)}
		p.Items(items)
		return p
	})
}

// Items replaces the items and chooses the first one. The same items as before leave
// the choice as it is.
func (p *PopUpButton) Items(items []string) *PopUpButton {
	if slices.Equal(items, *p.items) {
		return p
	}
	*p.items = slices.Clone(items)
	p.change(func(v objc.ID) {
		v.Send(objcrt.Sel("removeAllItems"))
		menu := v.Send(objcrt.Sel("menu"))
		for _, s := range items { // the button itself would drop items with equal names
			menu.Send(objcrt.Sel("addItemWithTitle:action:keyEquivalent:"), objcrt.NSString(s), objc.SEL(0), objcrt.NSString(""))
		}
		if len(items) > 0 {
			v.Send(objcrt.Sel("selectItemAtIndex:"), 0)
		}
	})
	return p
}

// Selected returns the index of the chosen item, or -1 if there is none.
func (p *PopUpButton) Selected() int { return p.number("indexOfSelectedItem") }

// Select chooses an item, or with -1 none. It does not call the OnChange handler.
func (p *PopUpButton) Select(i int) *PopUpButton {
	if i == p.Selected() || i < -1 || i >= p.number("numberOfItems") {
		return p
	}
	p.change(func(v objc.ID) { v.Send(objcrt.Sel("selectItemAtIndex:"), i) })
	return p
}

// OnChange sets a function that is called with the index of the item that the user
// chose.
func (p *PopUpButton) OnChange(f func(i int, w *gpui.Window, cx *gpui.App)) *PopUpButton {
	c := p.control
	c.act = nil
	if f != nil {
		c.act = func() { f(c.number("indexOfSelectedItem"), c.window, c.cx) }
	}
	return p
}

// Disabled makes the button gray and ignores the user.
func (p *PopUpButton) Disabled(on bool) *PopUpButton { p.enable(!on); return p }

// On sets the color of the surface that the button stands on.
func (p *PopUpButton) On(c gpui.Color) *PopUpButton { p.on(c); return p }

// Render implements gpui.View.
func (p *PopUpButton) Render(*gpui.Window, *gpui.Context[PopUpButton]) gpui.Element {
	return p.element()
}
