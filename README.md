# GoGPUI

GPUI for Go: a GPU-accelerated UI library for native Mac apps. It follows the concepts of [GPUI](https://github.com/zed-industries/gpui), the Rust library behind the Zed editor, and needs no CGO and no WebView. GoGPUI is an independent project, not affiliated with Zed Industries.

> [!WARNING]
> GoGPUI is experimental and not stable yet. Any `v0` version can change the API without keeping old code working.

## Install

GoGPUI needs macOS 14 or later and Go 1.27 or later. Xcode is not required.

```sh
go get github.com/cntunglam/gogpui@latest
```

## A first window

```go
package main

import (
	"fmt"
	"log"

	"github.com/cntunglam/gogpui/pkg/desktop"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/ui"
)

// counter is the state of the window.
type counter struct{ clicks int }

// Render describes the whole window. It runs again when the state changes.
func (c *counter) Render(_ *Window, cx *Context[counter]) Element {
	self := cx.Entity()
	return ui.Page(cx.App).P(Px(24)).Gap(Px(12)).ItemsStart().
		Child(Text(fmt.Sprintf("Clicked %d times", c.clicks))).
		Child(ui.Button("add", "Add one").Primary().OnClick(func(_ *Window, cx *App) {
			self.Update(cx, func(c *counter, cx *Context[counter]) {
				c.clicks++
				cx.Notify() // draws the window again
			})
		}))
}

func newCounter(*Window, *Context[counter]) counter { return counter{} }

func main() {
	err := NewApp(desktop.NewPlatform()).Run(func(cx *App) {
		cx.OnWindowClosed(func(cx *App) {
			if len(cx.Windows()) == 0 {
				cx.Quit()
			}
		})
		o := WindowOptions{Title: "Counter", Size: scene.Size{W: 360, H: 160}}
		if _, err := cx.OpenWindow(o, newCounter); err != nil {
			log.Fatal(err)
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
```

Build it without CGO:

```sh
CGO_ENABLED=0 go build -ldflags="-s -w" .
```

## Packages

| Package | Content |
| :--- | :--- |
| `pkg/gpui` | Windows, views, state, elements, events, shortcuts, lists |
| `pkg/ui` | Components: buttons, text boxes, tabs, menus, tooltips, split views |
| `pkg/ui/appkit` | Controls of macOS: toolbar, sidebar glass, switches, search fields |
| `pkg/markdown` | Markdown with highlighted code |
| `pkg/desktop` | Starts an app on the computer it runs on |
| `pkg/gpui/gpuitest` | Tests a UI without opening a window |

## Limits

- macOS only. The shared packages compile for Windows and Linux, which have no window or renderer yet.
- Tried by hand only on an Apple M4 with macOS 27. macOS 14, displays with 120 Hz, a second display, and Full Keyboard Access are untested.
- The tests do not pass on Intel Macs yet: some run out of time, and some find code without colors.
- VoiceOver cannot read the content that GoGPUI draws.
- Animated GIFs and pictures from the network are not supported.

## Demos

Clone the repository to run them.

```sh
make demo-shell     # an app window: sidebar, tabs, card grid, menu, shortcuts
make demo-cards     # 600 cards that change on every frame
make demo-quads     # 10,000 moving quads and 1,000 shadows
make demo-text      # text boxes and text to select, with input methods such as Telex
make demo-languages # many scripts, emoji, weights, and styles
make demo-clock     # a clock that uses almost no processor time
make demo-native    # an AppKit button beneath GoGPUI content
make demo-list      # 100,000 rows, and a chat with messages of any height
make demo-mac       # a glass sidebar, a toolbar, and controls of macOS around GoGPUI content
make demo-components # the components of pkg/ui
make agent-demo     # the chat and diff screens of an app for AI agents, which is simulated
```

[`cmd/examples`](cmd/examples/) holds examples, most of them ported from GPUI; run one with `make example-popover`.

Pass flags with `ARGS`: `-seconds 10` exits by itself, and `-inactive` leaves the keyboard focus where it is.

## Development

- `make test cross size cover` runs the checks that CI runs, except for rebuilding the shaders.
- `make soak` scrolls long lists for 20,000 frames and fails when memory grows.
- `make shaders` compiles `shaders.metal` into the committed `shaders.metallib`. It needs Xcode; the Shaders workflow on GitHub does the same. While editing shaders, add `TAGS=gogpui_devshaders` to any target, and macOS compiles them when the program starts.
- `make bench` measures CPU, GPU, and memory. It compares against Rust GPUI when [`bench/gpui-rust`](bench/gpui-rust/) has been built.

GoGPUI is licensed under the [Apache License 2.0](LICENSE). Parts are translated from GPUI. Programs built with it embed the Inter font and Unicode data, which have licenses of their own; see [NOTICE](NOTICE).
