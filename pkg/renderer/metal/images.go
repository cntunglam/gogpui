//go:build darwin

package metal

import (
	"fmt"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const maxTextureSize = 16384

var selCopyPixels = objcrt.Sel("copyFromBuffer:sourceOffset:sourceBytesPerRow:sourceBytesPerImage:sourceSize:toTexture:destinationSlice:destinationLevel:destinationOrigin:")

// createImages makes a texture for each new image. Commands keep textures alive
// while the GPU reads them, so images can be replaced and released at any time.
func (r *Renderer) createImages(uploads []scene.ImageUpload) error {
	for _, u := range uploads {
		if u.Texture == 0 || u.Width == 0 || u.Height == 0 || max(u.Width, u.Height) > maxTextureSize || uint64(len(u.Pixels)) != 4*uint64(u.Width)*uint64(u.Height) {
			return fmt.Errorf("metal: image %d of %d by %d pixels has %d bytes", u.Texture, u.Width, u.Height, len(u.Pixels))
		}
		texture, err := r.newTexture(u.Width, u.Height, pixelFormatBGRA8, usageShaderRead, storageModePrivate)
		if err != nil {
			return err
		}
		r.images[u.Texture].Send(selRelease)
		r.images[u.Texture] = texture
	}
	return nil
}

func (r *Renderer) releaseImages(ids []uint32) {
	for _, id := range ids {
		r.images[id].Send(selRelease)
		delete(r.images, id)
	}
}

// copyPixels appends pixels to a staging buffer and copies them from there
// into a texture. It returns the next free offset.
func (b *buffer) copyPixels(blit objc.ID, offset uintptr, pixels []byte, texture objc.ID, x, y, w, h uint32) uintptr {
	copy(b.bytes()[offset:], pixels)
	blit.Send(selCopyPixels, b.id, uint(offset), uint(len(pixels))/uint(h), uint(len(pixels)),
		struct{ W, H, D uint }{uint(w), uint(h), 1},
		texture, uint(0), uint(0),
		struct{ X, Y, Z uint }{uint(x), uint(y), 0})
	return offset + align(uintptr(len(pixels)))
}
