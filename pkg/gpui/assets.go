package gpui

import (
	"errors"
	"io/fs"
	"log/slog"

	"github.com/cntunglam/gogpui/pkg/layout"
	"github.com/cntunglam/gogpui/pkg/scene"
	"github.com/cntunglam/gogpui/pkg/text"
)

// assets holds the files that elements show.
type assets struct {
	files fs.FS
	icons iconCache // by path
	data  iconCache // by content
}

// SetAssets sets the files that SVG and Img refer to by path, such as an
// embed.FS. Files are read from several goroutines at once. SetAssets forgets what
// was read before.
func (a *App) SetAssets(files fs.FS) {
	a.check()
	a.assets.files = files
	a.assets.icons = iconCache{}
	for _, w := range a.windows {
		w.dropPictures(false)
	}
	refreshAll(a)
}

var errNoAssets = errors.New("App.SetAssets was not called")

func (a *assets) read(path string) ([]byte, error) {
	if a.files == nil {
		return nil, errNoAssets
	}
	return fs.ReadFile(a.files, path)
}

const keepIcons = 60 // frames for which a drawing that is not shown is kept

// iconCache holds the drawings that were shown recently.
type iconCache struct {
	icons map[string]*icon
	limit int // the number of icons at which to forget unused ones
}

type icon struct {
	svg  *text.SVG // nil if it cannot be read
	used uint64    // the last frame that showed it
}

func (c *iconCache) add(key, name string, frame uint64, data []byte, err error) *icon {
	if len(c.icons) >= c.limit {
		for k, i := range c.icons {
			if i.used+keepIcons < frame {
				delete(c.icons, k)
			}
		}
		c.limit = 2*len(c.icons) + 64
	}
	if c.icons == nil {
		c.icons = map[string]*icon{}
	}
	i := &icon{}
	if err == nil {
		i.svg, err = text.ParseSVG(data)
	}
	if err != nil {
		slog.Warn("gpui: cannot show an SVG", "name", name, "error", err)
	}
	c.icons[key] = i
	return i
}

func (a *App) iconFile(path string) *text.SVG {
	i := a.assets.icons.icons[path]
	if i == nil {
		data, err := a.assets.read(path)
		i = a.assets.icons.add(path, path, a.lastFrame, data, err)
	}
	i.used = a.lastFrame
	return i.svg
}

func (a *App) iconData(data []byte) *text.SVG {
	i := a.assets.data.icons[string(data)]
	if i == nil {
		i = a.assets.data.add(string(data), "SVGBytes", a.lastFrame, data, nil)
	}
	i.used = a.lastFrame
	return i.svg
}

// contentBounds returns the part of an element's box inside borders and padding.
func (w *Window) contentBounds(id layout.LayoutID, b scene.Bounds) scene.Bounds {
	e := w.tree.Insets(id)
	return scene.Bounds{X: b.X + e[3], Y: b.Y + e[0], W: max(b.W-e[1]-e[3], 0), H: max(b.H-e[0]-e[2], 0)}
}
