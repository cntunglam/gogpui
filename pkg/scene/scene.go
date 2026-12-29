// Package scene holds the drawing data that every platform's renderer reads.
//
// All coordinates and sizes are physical pixels with the origin at the top left.
// Every ContentMask must be finite; what lies outside it is not drawn.
// Primitive structs match the layouts in the renderer's shaders.
package scene

import "slices"

// Quad is a filled rectangle with rounded corners and borders.
type Quad struct {
	Order        uint32
	BorderStyle  uint32 // 0 solid, 1 dashed
	_pad0        [2]uint32
	Bounds       [4]float32
	ContentMask  [4]float32
	Background   Background
	BorderColor  [4]float32 // premultiplied RGBA
	CornerRadii  [4]float32 // top left, top right, bottom right, bottom left; at most half the shorter side
	BorderWidths [4]float32 // top, right, bottom, left
}

// Shadow is a blurred rounded rectangle.
type Shadow struct {
	Order            uint32
	BlurRadius       float32 // Gaussian sigma; the blur is drawn out to 3 times this distance
	Inset            uint32  // 1 draws inside the shape, 0 outside
	_pad0            uint32
	Bounds           [4]float32 // the blurred rectangle, offset and spread applied
	ContentMask      [4]float32
	CornerRadii      [4]float32
	ShapeBounds      [4]float32 // the element casting the shadow
	ShapeCornerRadii [4]float32
	Color            [4]float32 // premultiplied RGBA
}

// Path is one coverage tile of a vector shape.
type Path struct {
	Order       uint32
	_pad0       [3]uint32
	Bounds      [4]float32
	ContentMask [4]float32
	AtlasBounds [4]float32 // coverage tile in AtlasShapes
	Background  Background // evaluated over FillBounds
	FillBounds  [4]float32 // bounds of the whole path, shared by its tiles
}

// Underline is a straight or wavy line beneath text.
type Underline struct {
	Order       uint32
	Thickness   float32
	Wavy        uint32
	_pad0       uint32
	Bounds      [4]float32
	ContentMask [4]float32
	Color       [4]float32 // premultiplied RGBA
}

// MonochromeSprite is a tinted glyph or icon.
type MonochromeSprite struct {
	Order       uint32
	_pad0       [3]uint32
	Bounds      [4]float32
	ContentMask [4]float32
	AtlasBounds [4]float32 // atlas pixels
	Color       [4]float32 // premultiplied RGBA
	Transform   [4]float32 // 2×2 matrix, column-major, about the center of Bounds
	Translation [2]float32
	ID          uint32 `shader:"_pad1"` // for whoever changes a scene that was drawn; renderers ignore it
	_pad1       uint32 `shader:"-"`
}

// PolychromeSprite is a color glyph or image.
type PolychromeSprite struct {
	Order       uint32
	Opacity     float32
	Texture     uint32 // 0 is the polychrome atlas, otherwise an image texture ID
	_pad0       uint32
	Bounds      [4]float32
	ContentMask [4]float32
	AtlasBounds [4]float32 // texture pixels
	CornerRadii [4]float32
}

// NativeView erases earlier content so an embedded platform view shows through.
type NativeView struct {
	Order       uint32
	_pad0       uint32
	ID          uint64
	Bounds      [4]float32
	ContentMask [4]float32
	Background  [4]float32 // premultiplied RGBA of the view's container
}

// ViewportUniforms are shared by every primitive in a frame.
type ViewportUniforms struct {
	ViewportSize        [2]float32
	MonochromeAtlasSize [2]float32
	PolychromeAtlasSize [2]float32
	_pad0               [2]float32
}

// AtlasKind identifies one of a window's atlases.
type AtlasKind uint8

const (
	AtlasMonochrome AtlasKind = iota // one byte of coverage per pixel
	AtlasPolychrome                  // premultiplied BGRA
	AtlasShapes                      // coverage of paths

	AtlasKinds = 3
)

// AtlasUpload copies pixels into an atlas before the frame is drawn.
type AtlasUpload struct {
	Kind       AtlasKind
	X, Y, W, H uint32
	Pixels     []byte // tightly packed rows, valid until Draw returns
}

// ImageUpload creates the texture for one image. IDs are never reused.
type ImageUpload struct {
	Texture, Width, Height uint32
	Pixels                 []byte // premultiplied BGRA, valid until Draw returns
}

// AtlasState describes an atlas texture. A new Generation means the texture
// must be created again at Size, the side length in pixels.
type AtlasState struct{ Size, Generation uint32 }

// Scene is everything drawn in one frame. The zero value is ready to use.
type Scene struct {
	Quads             []Quad
	Shadows           []Shadow
	Paths             []Path
	Underlines        []Underline
	MonochromeSprites []MonochromeSprite
	PolychromeSprites []PolychromeSprite
	NativeViews       []NativeView
	Uploads           []AtlasUpload
	ImageUploads      []ImageUpload
	ImageReleases     []uint32               // texture IDs no longer used
	Atlases           [AtlasKinds]AtlasState // indexed by AtlasKind
	AtlasLost         bool                   // set by a renderer when uploads were lost; text.Atlas repeats them
	MissingImages     []uint32               // texture IDs to upload again; whoever does so empties it
	Drawn             bool                   // set by a renderer when Draw succeeds

	grid overlapGrid
}

// MissImage adds a texture to MissingImages.
func (s *Scene) MissImage(texture uint32) {
	if !slices.Contains(s.MissingImages, texture) {
		s.MissingImages = append(s.MissingImages, texture)
	}
}

// Repeat prepares a scene that was drawn for being drawn again.
func (s *Scene) Repeat() {
	s.Drawn = false
	clear(s.Uploads)
	clear(s.ImageUploads)
	s.Uploads, s.ImageUploads, s.ImageReleases = s.Uploads[:0], s.ImageUploads[:0], s.ImageReleases[:0]
}

// Clear empties the scene for the next frame. It keeps slice capacity and the
// state of the atlases. Uploads that were not drawn count as lost, and images that
// were not released yet stay listed.
func (s *Scene) Clear() {
	if !s.Drawn {
		s.AtlasLost = s.AtlasLost || len(s.Uploads) > 0
		for _, u := range s.ImageUploads {
			s.MissImage(u.Texture)
		}
	}
	if s.Drawn {
		s.ImageReleases = s.ImageReleases[:0]
	}
	s.Drawn = false
	s.Quads = s.Quads[:0]
	s.Shadows = s.Shadows[:0]
	s.Paths = s.Paths[:0]
	s.Underlines = s.Underlines[:0]
	s.MonochromeSprites = s.MonochromeSprites[:0]
	s.PolychromeSprites = s.PolychromeSprites[:0]
	s.NativeViews = s.NativeViews[:0]
	clear(s.Uploads)
	s.Uploads = s.Uploads[:0]
	clear(s.ImageUploads)
	s.ImageUploads = s.ImageUploads[:0]
	s.grid.reset()
}
