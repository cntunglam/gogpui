package gpui

import (
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	maxPictureBytes = 128 << 20 // of the textures of all windows
	maxPictureSide  = 8192      // of a texture
	maxDecoding     = 4
	keepPictures    = 1000 // whose size a window remembers
	loadingDelay    = 200 * time.Millisecond
)

// pictures shares the texture memory and the decoding among all windows.
type pictures struct {
	budget      int // in bytes, or 0 for maxPictureBytes
	bytes       int // of all textures
	lastTexture uint32
	running     int
	queue       []*picture
	waiting     []*picture // decoded, but without room for a texture
	loaded      []*picture // with a texture
	areas       []int      // reused by planPictures
}

type pictureKey struct {
	name  string
	bytes bool // from ImgBytes
}

// picture is what a window knows about a file. All windows have their own.
type picture struct {
	window  *Window
	key     pictureKey
	data    []byte      // for ImgBytes, while the newest frame contains it
	used    uint64      // the last frame that contained it
	since   time.Time   // when it began to load, or zero
	patient bool        // an element shows something else meanwhile
	info    pictureInfo // without a size until the file was read
	err     error
	busy    bool
	wantW   int // the size at which the last frame drew it, in pixels
	wantH   int
	loadW   int // the size to decode
	loadH   int
	texture uint32            // 0 if there is none
	w, h    int               // of the texture
	pixels  scene.ImageUpload // decoded, until there is room for a texture
}

// windowPictures is the part of a window.
type windowPictures struct {
	known    map[pictureKey]*picture
	used     []*picture // by the newest frame
	frame    uint64
	uploads  []scene.ImageUpload // for the next frame
	releases []uint32
}

func (p *picture) known() bool { return p.info.w > 0 }

// current reports whether the window's newest frame contains the picture.
func (p *picture) current() bool { return p.used == p.window.pictures.frame }

// shown reports whether a part of it is visible there.
func (p *picture) shown() bool { return p.current() && p.wantW > 0 && p.wantH > 0 }

func (p *picture) gone() bool { return p.window.closed || p.window.pictures.known[p.key] != p }

// picture returns a file for the frame that is being built.
func (w *Window) picture(key pictureKey, data []byte) *picture {
	ps := &w.pictures
	p := ps.known[key]
	if p == nil {
		if ps.known == nil {
			ps.known = map[pictureKey]*picture{}
		}
		p = &picture{window: w, key: key}
		ps.known[key] = p
	}
	if !p.current() {
		p.used, p.data = ps.frame, data
		p.wantW, p.wantH, p.patient = 0, 0, false
		ps.used = append(ps.used, p)
	}
	return p
}

// late reports whether it takes noticeably long to load.
func (p *picture) late() bool {
	return p.err == nil && p.texture == 0 && !p.since.IsZero() && p.window.app.clock.Now().Sub(p.since) >= loadingDelay
}

// want asks for a texture of a size in pixels.
func (p *picture) want(w, h int) {
	p.wantW, p.wantH = max(p.wantW, w), max(p.wantH, h)
}

// target is the size that a texture needs, regardless of the budget.
func (p *picture) target() (w, h int) {
	w, h = min(p.wantW, maxPictureSide), min(p.wantH, maxPictureSide)
	if p.info.svg == nil {
		w, h = min(w, p.info.w), min(h, p.info.h)
	}
	return w, h
}

// beginPictures passes textures on to the frame that is being built.
func (w *Window) beginPictures() {
	ps := &w.pictures
	for _, id := range w.scene.MissingImages {
		if i := slices.IndexFunc(w.app.pictures.loaded, func(p *picture) bool { return p.texture == id }); i >= 0 {
			w.app.pictures.unload(w.app.pictures.loaded[i])
		}
	}
	w.scene.MissingImages = w.scene.MissingImages[:0]
	w.scene.ImageUploads = append(w.scene.ImageUploads, ps.uploads...)
	w.scene.ImageReleases = append(w.scene.ImageReleases, ps.releases...)
	clear(ps.uploads)
	ps.uploads, ps.releases = ps.uploads[:0], ps.releases[:0]
	for _, p := range ps.used {
		p.data = nil
	}
	clear(ps.used)
	ps.used, ps.frame = ps.used[:0], w.next.id
}

// endPictures loads what the frame lacks, and forgets old files.
func (w *Window) endPictures() {
	w.app.placePictures()
	ps := &w.pictures
	if len(ps.known) == 0 {
		return
	}
	if len(ps.known) > 2*keepPictures {
		w.forgetPictures()
	}
	w.app.planPictures()
}

func (w *Window) forgetPictures() {
	var old []*picture
	for _, p := range w.pictures.known {
		if !p.current() && p.texture == 0 {
			old = append(old, p)
		}
	}
	slices.SortFunc(old, func(a, b *picture) int { return int(int64(b.used - a.used)) })
	for _, p := range old[min(keepPictures, len(old)):] {
		delete(w.pictures.known, p.key)
	}
}

// dropPictures forgets files, or everything once the window is closed.
func (w *Window) dropPictures(all bool) {
	for key, p := range w.pictures.known {
		if all || !key.bytes {
			w.app.pictures.unload(p)
			delete(w.pictures.known, key)
		}
	}
	if all {
		w.pictures = windowPictures{}
	}
}

func (a *pictures) limit() int {
	if a.budget > 0 {
		return a.budget
	}
	return maxPictureBytes
}

// unload releases a picture's texture.
func (a *pictures) unload(p *picture) {
	if p.texture == 0 {
		return
	}
	ps := &p.window.pictures
	uploads := len(ps.uploads)
	ps.uploads = slices.DeleteFunc(ps.uploads, func(u scene.ImageUpload) bool { return u.Texture == p.texture })
	if len(ps.uploads) == uploads {
		ps.releases = append(ps.releases, p.texture)
	}
	a.bytes -= 4 * p.w * p.h
	a.loaded = slices.DeleteFunc(a.loaded, func(o *picture) bool { return o == p })
	p.texture, p.w, p.h = 0, 0, 0
}

// planPictures starts to load the textures that the newest frames of all windows
// need. If they exceed the budget together, the largest ones get smaller.
func (a *App) planPictures() {
	areas := a.pictures.areas[:0]
	total := 0
	for _, w := range a.windows {
		for _, p := range w.pictures.used {
			if p.known() {
				tw, th := p.target()
				areas = append(areas, tw*th)
				total += 4 * tw * th
			}
		}
	}
	a.pictures.areas = areas
	most := math.MaxInt
	tight := 2*total > a.pictures.limit() // otherwise textures up to twice as large as needed fit
	if total > a.pictures.limit() {
		most = fairShare(areas, a.pictures.limit()/4)
	}
	for _, w := range a.windows {
		for _, p := range w.pictures.used {
			if p.busy || p.err != nil {
				continue
			}
			if !p.known() {
				a.loadPicture(p, 0, 0)
				continue
			}
			tw, th := p.target()
			if tw == 0 || th == 0 {
				continue
			}
			limited := tw*th > most
			if limited {
				f := math.Sqrt(float64(most) / float64(tw*th))
				tw, th = max(int(float64(tw)*f), 1), max(int(float64(th)*f), 1)
			}
			hasW, hasH := p.w, p.h
			if p.pixels.Pixels != nil {
				hasW, hasH = int(p.pixels.Width), int(p.pixels.Height)
			}
			area := hasW * hasH
			switch {
			case area == 0, area > 2*tw*th, tight && area > tw*th:
			case limited && 2*tw*th > 3*area: // the share of a picture varies a little
			case !limited && (hasW < tw || hasH < th):
			default:
				continue
			}
			a.loadPicture(p, tw, th)
		}
	}
}

// fairShare returns the largest area so that all areas together, each cut to it,
// fit into room.
func fairShare(areas []int, room int) int {
	slices.Sort(areas)
	for i, area := range areas {
		share := room / (len(areas) - i)
		if area > share {
			return max(share, 1)
		}
		room -= area
	}
	return math.MaxInt
}

// loadPicture reads a picture's size, or decodes it if w and h are not 0.
func (a *App) loadPicture(p *picture, w, h int) {
	p.busy, p.loadW, p.loadH = true, w, h
	if p.patient && p.texture == 0 && p.since.IsZero() {
		p.since = a.clock.Now()
		p.window.After(loadingDelay, func(w *Window, _ *App) {
			if p.late() {
				w.Refresh()
			}
		})
	}
	a.pictures.queue = append(a.pictures.queue, p)
	a.decodeNext()
}

func (a *App) decodeNext() {
	ps := &a.pictures
	for ps.running < maxDecoding && len(ps.queue) > 0 {
		p := ps.queue[0]
		ps.queue = slices.Delete(ps.queue, 0, 1)
		if p.gone() || !p.current() || p.loadW > 0 && !p.shown() { // it was scrolled away
			p.busy, p.since = false, time.Time{}
			continue
		}
		ps.running++
		key, data, info, w, h, files := p.key, p.data, p.info, p.loadW, p.loadH, assets{files: a.assets.files}
		a.Spawn(func() {
			var err error
			var pixels []byte
			if !key.bytes {
				data, err = files.read(key.name)
			}
			if err == nil && w == 0 {
				info, err = inspectPicture(data)
			} else if err == nil {
				pixels, err = decodePicture(data, info, w, h)
			}
			a.Dispatch(func(a *App) {
				ps.running--
				p.busy = false
				a.decodeNext()
				if p.gone() {
					return
				}
				if err != nil {
					slog.Warn("gpui: cannot show a picture", "name", key.name, "error", err)
				}
				if p.err, p.info = err, info; pixels != nil {
					if p.pixels.Pixels == nil {
						ps.waiting = append(ps.waiting, p)
					}
					p.pixels = scene.ImageUpload{Width: uint32(w), Height: uint32(h), Pixels: pixels}
					a.placePictures()
				}
				p.window.Refresh()
			})
		})
	}
}

// placePictures makes textures of decoded pictures. If the budget is used up, it
// takes the place of those that no window shows, the oldest first.
func (a *App) placePictures() {
	ps := &a.pictures
	ps.waiting = slices.DeleteFunc(ps.waiting, func(p *picture) bool {
		if p.gone() || !p.shown() {
			p.pixels, p.since = scene.ImageUpload{}, time.Time{}
			return true
		}
		size := len(p.pixels.Pixels) - 4*p.w*p.h
		for ps.bytes+size > ps.limit() {
			var oldest *picture
			for _, o := range ps.loaded {
				if !o.shown() && (oldest == nil || o.used < oldest.used) {
					oldest = o
				}
			}
			if oldest == nil {
				return false // others get smaller first
			}
			ps.unload(oldest)
			oldest.window.Refresh()
		}
		ps.unload(p)
		ps.lastTexture++
		p.pixels.Texture = ps.lastTexture
		p.texture, p.w, p.h, p.since = ps.lastTexture, int(p.pixels.Width), int(p.pixels.Height), time.Time{}
		ps.bytes += 4 * p.w * p.h
		ps.loaded = append(ps.loaded, p)
		uploads := &p.window.pictures.uploads
		*uploads = append(*uploads, p.pixels)
		p.pixels = scene.ImageUpload{}
		p.window.Refresh()
		return true
	})
}
