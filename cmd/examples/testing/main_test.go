package main

import (
	"math/rand/v2"
	"sync"
	"testing"

	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/gpui/gpuitest"
	"github.com/cntunglam/gogpui/pkg/platform"
)

func expect(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %d, want %d", what, got, want)
	}
}

// Events reach their subscribers when the update ends.
func TestEvents(t *testing.T) {
	x := gpuitest.New(t, size, newCounter)
	x.Update(func(c *counter, cx *Context[counter]) {
		c.count = 42
		Emit(cx, overflow{})
		expect(t, "in the update", c.count, 42)
	})
	expect(t, "after the update", x.Root().count, 999)
}

// Actions, keys, and clicks work as in a real window.
func TestInput(t *testing.T) {
	x := gpuitest.New(t, size, newCounter)
	c := x.Root()
	x.Window().DispatchAction(Increment{})
	expect(t, "an action", c.count, 1)
	x.Key("up")
	expect(t, "up", c.count, 2)
	x.Key("down")
	expect(t, "down", c.count, 1)
	x.Click("increment")
	expect(t, "a click on +", c.count, 2)
	x.Click("decrement")
	expect(t, "a click on −", c.count, 1)
}

// RunUntilParked waits for functions started with Spawn and for their results.
func TestBackgroundWork(t *testing.T) {
	x := gpuitest.New(t, size, newCounter)
	x.Click("load")
	x.RunUntilParked()
	expect(t, "Load", x.Root().count, 100)
	x.Click("reload")
	x.Click("reload")
	x.RunUntilParked()
	expect(t, "Reload twice", x.Root().count, 200)
}

func TestRandomInput(t *testing.T) {
	seed := rand.Uint64()
	r := rand.New(rand.NewPCG(seed, 0))
	x, want := gpuitest.New(t, size, newCounter), 0
	for range 100 {
		if r.IntN(2) == 0 {
			x.Key("up")
			want++
		} else {
			x.Click("decrement")
			want--
		}
	}
	if got := x.Root().count; got != want {
		t.Errorf("seed %d: %d, want %d", seed, got, want)
	}
}

// network carries numbers between two apps.
type network struct {
	mu    sync.Mutex
	inbox [2][]int
}

func (n *network) send(to, delta int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.inbox[to] = append(n.inbox[to], delta)
}

func (n *network) receive(at int) (sum int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, delta := range n.inbox[at] {
		sum += delta
	}
	n.inbox[at] = nil
	return sum
}

// Several apps run side by side in one test.
func TestTwoApps(t *testing.T) {
	var n network
	var apps [2]*App
	var counts [2]Entity[int]
	for i := range apps {
		apps[i] = NewApp(platform.NewTestPlatform())
		counts[i] = NewEntity(apps[i], func(*Context[int]) int { return 0 })
	}
	var sent sync.WaitGroup
	want := 0
	for i := range 20 {
		from := rand.IntN(2)
		counts[from].Update(apps[from], func(count *int, cx *Context[int]) {
			*count += i
			sent.Add(1)
			cx.Spawn(func() {
				defer sent.Done()
				n.send(1-from, i)
			})
		})
		want += i
	}
	sent.Wait()
	for i, c := range counts {
		c.Update(apps[i], func(count *int, _ *Context[int]) { *count += n.receive(i) })
		expect(t, "both apps", *c.Read(apps[i]), want)
	}
}
