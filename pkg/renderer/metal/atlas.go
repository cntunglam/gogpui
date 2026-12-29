//go:build darwin

package metal

import (
	"errors"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	pixelFormatR8      uint = 10
	usageShaderRead    uint = 1
	usageRenderTarget  uint = 4
	storageModeShared  uint = 0
	storageModeManaged uint = 1
	storageModePrivate uint = 2

	uploadAlignment = 16
	maxStaging      = 4 << 20 // bytes that a frame keeps for uploads
)

var (
	atlasFormats    = [scene.AtlasKinds]uint{scene.AtlasMonochrome: pixelFormatR8, scene.AtlasPolychrome: pixelFormatBGRA8, scene.AtlasShapes: pixelFormatR8}
	atlasPixelBytes = [scene.AtlasKinds]uint32{scene.AtlasMonochrome: 1, scene.AtlasPolychrome: 4, scene.AtlasShapes: 1}
)

type atlasTexture struct {
	texture objc.ID
	state   scene.AtlasState
}

// updateTextures creates the textures that are new and copies the scene's uploads
// into them. Commands keep a replaced texture alive while the GPU reads it.
func (r *Renderer) updateTextures(f *frame, s *scene.Scene, commands objc.ID) error {
	for i, state := range s.Atlases {
		a := &r.atlases[i]
		if state == a.state {
			continue
		}
		var texture objc.ID
		if state.Size != 0 {
			var err error
			if texture, err = r.newTexture(state.Size, state.Size, atlasFormats[i], usageShaderRead, storageModePrivate); err != nil {
				return err
			}
		}
		a.texture.Send(selRelease)
		*a = atlasTexture{texture, state}
	}
	if err := r.createImages(s.ImageUploads); err != nil {
		return err
	}
	if len(s.Uploads)+len(s.ImageUploads) == 0 {
		return nil
	}

	var total uintptr
	for _, u := range s.Uploads {
		if u.W == 0 || u.H == 0 || uint32(len(u.Pixels)) != u.W*u.H*atlasPixelBytes[u.Kind] || r.atlases[u.Kind].texture == 0 {
			return errors.New("metal: an upload has the wrong size or no atlas")
		}
		total += align(uintptr(len(u.Pixels)))
	}
	for _, u := range s.ImageUploads {
		total += align(uintptr(len(u.Pixels)))
	}
	staging := &f.staging
	if total > maxStaging { // rare enough not to keep the memory
		staging = &buffer{}
		defer func() { staging.id.Send(selRelease) }()
	}
	if err := r.reserve(staging, total); err != nil {
		return err
	}
	blit := commands.Send(objcrt.Sel("blitCommandEncoder"))
	var offset uintptr
	for _, u := range s.Uploads {
		offset = staging.copyPixels(blit, offset, u.Pixels, r.atlases[u.Kind].texture, u.X, u.Y, u.W, u.H)
	}
	for _, u := range s.ImageUploads {
		offset = staging.copyPixels(blit, offset, u.Pixels, r.images[u.Texture], 0, 0, u.Width, u.Height)
	}
	blit.Send(selEndEncoding)
	return nil
}

func align(n uintptr) uintptr { return (n + uploadAlignment - 1) &^ (uploadAlignment - 1) }

func (r *Renderer) newTexture(width, height uint32, format, usage, storage uint) (objc.ID, error) {
	d := objcrt.Class("MTLTextureDescriptor").Send(objcrt.Sel("new"))
	defer d.Send(selRelease)
	d.Send(objcrt.Sel("setPixelFormat:"), format)
	d.Send(objcrt.Sel("setWidth:"), uint(width))
	d.Send(objcrt.Sel("setHeight:"), uint(height))
	d.Send(objcrt.Sel("setUsage:"), usage)
	d.Send(objcrt.Sel("setStorageMode:"), storage)
	t := r.device.Send(objcrt.Sel("newTextureWithDescriptor:"), d)
	if t == 0 {
		return 0, errors.New("metal: cannot create a texture")
	}
	return t, nil
}
