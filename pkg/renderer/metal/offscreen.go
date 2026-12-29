//go:build darwin

package metal

import (
	"errors"
	"image"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
)

// NewOffscreen creates a renderer that draws into a texture read with Pixels.
func NewOffscreen(width, height uint32) (*Renderer, error) {
	if width == 0 || height == 0 {
		return nil, errors.New("metal: offscreen size is zero")
	}
	r, err := newRenderer()
	if err != nil {
		return nil, err
	}
	if err := r.resizeTarget(width, height); err != nil {
		r.Destroy()
		return nil, err
	}
	return r, nil
}

func (r *Renderer) unifiedMemory() bool {
	return objc.Send[bool](r.device, objcrt.Sel("hasUnifiedMemory"))
}

func (r *Renderer) resizeTarget(width, height uint32) error {
	target, err := r.newTarget(width, height)
	if err != nil {
		return err
	}
	r.idle(func() {
		r.target.Send(selRelease)
		r.target = target
	})
	return nil
}

func (r *Renderer) newTarget(width, height uint32) (objc.ID, error) {
	storage := storageModeManaged
	if r.unifiedMemory() {
		storage = storageModeShared
	}
	return r.newTexture(width, height, pixelFormatBGRA8, usageRenderTarget, storage)
}

// Pixels waits for the last frame and returns a copy of it. It returns nil for
// a renderer that draws into a layer.
func (r *Renderer) Pixels() *image.NRGBA {
	if r.target == 0 || r.closed {
		return nil
	}
	w, h := int(objc.Send[uint](r.target, selWidth)), int(objc.Send[uint](r.target, selHeight))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r.idle(func() {
		if !r.unifiedMemory() {
			objcrt.Pool(func() {
				commands := r.queue.Send(selCommandBuffer)
				blit := commands.Send(objcrt.Sel("blitCommandEncoder"))
				blit.Send(objcrt.Sel("synchronizeResource:"), r.target)
				blit.Send(selEndEncoding)
				commands.Send(selCommit)
				commands.Send(objcrt.Sel("waitUntilCompleted"))
			})
		}
		region := struct{ X, Y, Z, W, H, D uint }{W: uint(w), H: uint(h), D: 1}
		r.target.Send(objcrt.Sel("getBytes:bytesPerRow:fromRegion:mipmapLevel:"), &img.Pix[0], uint(img.Stride), region, uint(0))
	})
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4 : i+4]
		p[0], p[2] = p[2], p[0]
		if a := uint32(p[3]); a != 0 && a != 255 {
			for c := range 3 {
				p[c] = uint8(min((uint32(p[c])*255+a/2)/a, 255))
			}
		}
	}
	return img
}
