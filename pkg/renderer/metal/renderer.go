//go:build darwin

// Package metal draws scenes with Apple's Metal API.
package metal

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/platform"
	"github.com/cntunglam/gogpui/pkg/scene"
)

const (
	framesInFlight = 3
	kindCount      = int(scene.KindNativeView) + 1
	minBufferSize  = 64 << 10
	maxGPUTimes    = 4096

	pixelFormatBGRA8     uint = 80
	blendOne             uint = 1
	blendOneMinusAlpha   uint = 5
	loadActionClear      uint = 2
	storeActionStore     uint = 1
	primitiveStrip            = 4
	commandBufferFailed       = 5
	storageModeSharedOpt      = 0
)

var errDestroyed = errors.New("metal: renderer is destroyed")

var (
	selNextDrawable       = objcrt.Sel("nextDrawable")
	selTexture            = objcrt.Sel("texture")
	selWidth              = objcrt.Sel("width")
	selHeight             = objcrt.Sel("height")
	selSetTexture         = objcrt.Sel("setTexture:")
	selCommandBuffer      = objcrt.Sel("commandBuffer")
	selRenderEncoder      = objcrt.Sel("renderCommandEncoderWithDescriptor:")
	selSetPipeline        = objcrt.Sel("setRenderPipelineState:")
	selSetVertexBuffer    = objcrt.Sel("setVertexBuffer:offset:atIndex:")
	selSetFragmentBuffer  = objcrt.Sel("setFragmentBuffer:offset:atIndex:")
	selSetFragmentTexture = objcrt.Sel("setFragmentTexture:atIndex:")
	selSetVertexBytes     = objcrt.Sel("setVertexBytes:length:atIndex:")
	selDraw               = objcrt.Sel("drawPrimitives:vertexStart:vertexCount:instanceCount:baseInstance:")
	selEndEncoding        = objcrt.Sel("endEncoding")
	selPresent            = objcrt.Sel("presentDrawable:")
	selPresentNow         = objcrt.Sel("present")
	selWaitScheduled      = objcrt.Sel("waitUntilScheduled")
	selAddCompleted       = objcrt.Sel("addCompletedHandler:")
	selCommit             = objcrt.Sel("commit")
	selStatus             = objcrt.Sel("status")
	selError              = objcrt.Sel("error")
	selGPUStart           = objcrt.Sel("GPUStartTime")
	selGPUEnd             = objcrt.Sel("GPUEndTime")
	selNewBuffer          = objcrt.Sel("newBufferWithLength:options:")
	selContents           = objcrt.Sel("contents")
	selRelease            = objcrt.Sel("release")
)

var (
	defaultDevice     func() objc.ID
	createColorSpace  func(name objc.ID) uintptr
	releaseColorSpace func(uintptr)
	createData        func(bytes *byte, size, queue, destructor uintptr) objc.ID
)

func init() {
	objcrt.Load("Metal", "QuartzCore", "CoreGraphics")
	purego.RegisterLibFunc(&createColorSpace, purego.RTLD_DEFAULT, "CGColorSpaceCreateWithName")
	purego.RegisterLibFunc(&releaseColorSpace, purego.RTLD_DEFAULT, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&defaultDevice, purego.RTLD_DEFAULT, "MTLCreateSystemDefaultDevice")
	purego.RegisterLibFunc(&createData, purego.RTLD_DEFAULT, "dispatch_data_create")
}

// Renderer draws scenes into a CAMetalLayer or an offscreen texture. Its
// methods must be called from one goroutine at a time.
type Renderer struct {
	device, queue, library objc.ID
	pass, passColor        objc.ID // reused for every frame
	pipelines              [kindCount]objc.ID
	layer                  objc.ID // zero when offscreen
	target                 objc.ID // offscreen texture

	atlases [scene.AtlasKinds]atlasTexture
	images  map[uint32]objc.ID // textures by the ID of the image

	call    *objcrt.Caller
	batches []scene.Batch
	frames  [framesInFlight]frame
	free    chan int // indexes of frames the GPU has finished with
	closed  bool

	transaction bool // present together with the window's layout changes

	mu       sync.Mutex // guards the fields below, which completion handlers write
	gpuTimes []float64
	gpuErr   error
	notify   func() // called after gpuErr is set
}

// frame holds what the GPU reads while it draws one frame.
type frame struct {
	buffers [kindCount]buffer
	staging buffer // uploads to atlases and images
	done    objc.Block
	call    *objcrt.Caller // used only by done
}

type buffer struct {
	id       objc.ID
	contents unsafe.Pointer
	size     uintptr
}

func (b *buffer) bytes() []byte { return unsafe.Slice((*byte)(b.contents), b.size) }

// New creates a renderer for a CAMetalLayer. Call it on the main thread.
func New(surface uintptr) (platform.SceneRenderer, error) {
	if surface == 0 {
		return nil, errors.New("metal: no layer")
	}
	r, err := newRenderer()
	if err != nil {
		return nil, err
	}
	r.layer = objc.ID(surface)
	r.layer.Send(objcrt.Sel("retain"))
	r.layer.Send(objcrt.Sel("setDevice:"), r.device)
	r.layer.Send(objcrt.Sel("setPixelFormat:"), pixelFormatBGRA8)
	r.layer.Send(objcrt.Sel("setMaximumDrawableCount:"), uint(framesInFlight))
	srgb := createColorSpace(objcrt.Constant("kCGColorSpaceSRGB"))
	r.layer.Send(objcrt.Sel("setColorspace:"), srgb)
	releaseColorSpace(srgb)
	r.SetOpaque(true)
	return r, nil
}

// SetOpaque implements platform.SurfaceOptions. It selects whether what lies behind the layer can show through it.
func (r *Renderer) SetOpaque(opaque bool) {
	if r.closed {
		return
	}
	clear := struct{ R, G, B, A float64 }{}
	if opaque {
		clear.A = 1
	}
	r.passColor.Send(objcrt.Sel("setClearColor:"), clear)
	r.layer.Send(objcrt.Sel("setOpaque:"), opaque)
}

// SetPresentsWithTransaction implements platform.SurfaceOptions.
func (r *Renderer) SetPresentsWithTransaction(on bool) {
	if r.closed || on == r.transaction {
		return
	}
	// The layer is never freed if this changes while frames are in flight.
	r.idle(func() {
		r.transaction = on
		r.layer.Send(objcrt.Sel("setPresentsWithTransaction:"), on)
	})
}

func newRenderer() (r *Renderer, err error) {
	device := defaultDevice()
	if device == 0 {
		return nil, errors.New("metal: this machine has no Metal device")
	}
	r = &Renderer{device: device, call: objcrt.NewCaller(), free: make(chan int, framesInFlight), images: map[uint32]objc.ID{}}
	for i := range r.frames {
		f := &r.frames[i]
		f.call = objcrt.NewCaller()
		f.done = objc.NewBlock(func(_ objc.Block, commands objc.ID) { r.finish(i, commands) })
		r.free <- i
	}
	objcrt.Pool(func() { err = r.setup() })
	if err != nil {
		r.Destroy()
		return nil, err
	}
	return r, nil
}

func (r *Renderer) setup() error {
	if r.queue = r.device.Send(objcrt.Sel("newCommandQueue")); r.queue == 0 {
		return errors.New("metal: cannot create a command queue")
	}
	var err error
	if r.library, err = shaderLibrary(r.device); err != nil {
		return err
	}
	for kind, name := range map[scene.Kind]string{
		scene.KindShadow:           "shadow",
		scene.KindQuad:             "quad",
		scene.KindPath:             "path",
		scene.KindUnderline:        "underline",
		scene.KindMonochromeSprite: "monochrome_sprite",
		scene.KindPolychromeSprite: "polychrome_sprite",
		scene.KindNativeView:       "native_view",
	} {
		if r.pipelines[kind], err = r.pipeline(name, kind != scene.KindNativeView); err != nil {
			return err
		}
	}
	r.pass = objcrt.Class("MTLRenderPassDescriptor").Send(objcrt.Sel("new"))
	r.passColor = r.pass.Send(objcrt.Sel("colorAttachments")).Send(objcrt.Sel("objectAtIndexedSubscript:"), uint(0))
	r.passColor.Send(objcrt.Sel("setLoadAction:"), loadActionClear)
	r.passColor.Send(objcrt.Sel("setStoreAction:"), storeActionStore)
	r.SetOpaque(false)
	return nil
}

// load creates a library from the bytes of a .metallib file.
func load(device objc.ID, library string) (objc.ID, error) {
	data := createData(unsafe.StringData(library), uintptr(len(library)), 0, 0) // copies the bytes
	defer data.Send(selRelease)
	var failure objc.ID
	lib := device.Send(objcrt.Sel("newLibraryWithData:error:"), data, &failure)
	if lib == 0 {
		return 0, fmt.Errorf("metal: cannot load shaders: %s", description(failure))
	}
	return lib, nil
}

func description(e objc.ID) string {
	return objcrt.GoString(e.Send(objcrt.Sel("localizedDescription")))
}

func (r *Renderer) pipeline(name string, blend bool) (objc.ID, error) {
	d := objcrt.Class("MTLRenderPipelineDescriptor").Send(objcrt.Sel("new"))
	defer d.Send(selRelease)
	for stage, set := range map[string]string{"vertex": "setVertexFunction:", "fragment": "setFragmentFunction:"} {
		f := r.library.Send(objcrt.Sel("newFunctionWithName:"), objcrt.NSString(name+"_"+stage))
		if f == 0 {
			return 0, fmt.Errorf("metal: no shader function %s_%s", name, stage)
		}
		d.Send(objcrt.Sel(set), f)
		f.Send(selRelease)
	}
	color := d.Send(objcrt.Sel("colorAttachments")).Send(objcrt.Sel("objectAtIndexedSubscript:"), uint(0))
	color.Send(objcrt.Sel("setPixelFormat:"), pixelFormatBGRA8)
	color.Send(objcrt.Sel("setBlendingEnabled:"), blend)
	color.Send(objcrt.Sel("setSourceRGBBlendFactor:"), blendOne)
	color.Send(objcrt.Sel("setSourceAlphaBlendFactor:"), blendOne)
	color.Send(objcrt.Sel("setDestinationRGBBlendFactor:"), blendOneMinusAlpha)
	color.Send(objcrt.Sel("setDestinationAlphaBlendFactor:"), blendOneMinusAlpha)
	var failure objc.ID
	p := r.device.Send(objcrt.Sel("newRenderPipelineStateWithDescriptor:error:"), d, &failure)
	if p == 0 {
		return 0, fmt.Errorf("metal: cannot create the %s pipeline: %s", name, description(failure))
	}
	return p, nil
}

// Resize sets the size of the next frames in physical pixels.
func (r *Renderer) Resize(width, height uint32, scaleFactor float32) error {
	if r.closed {
		return errDestroyed
	}
	if width == 0 || height == 0 {
		return nil
	}
	if r.layer == 0 {
		return r.resizeTarget(width, height)
	}
	r.layer.Send(objcrt.Sel("setContentsScale:"), float64(scaleFactor))
	r.layer.Send(objcrt.Sel("setDrawableSize:"), objcrt.CGSize{W: float64(width), H: float64(height)})
	return nil
}

// Draw renders s. It waits while three earlier frames are still being drawn. It
// also returns the failure of an earlier frame on the GPU. After an error that
// may have lost glyphs it sets s.AtlasLost. It adds images that are missing, or
// whose upload may have failed, to s.MissingImages.
func (r *Renderer) Draw(s *scene.Scene) error {
	if r.closed {
		return errDestroyed
	}
	i := <-r.free
	r.mu.Lock()
	earlier := r.gpuErr
	r.gpuErr = nil
	r.mu.Unlock()
	var committed bool
	var err error
	objcrt.Pool(func() { committed, err = r.draw(&r.frames[i], s) })
	if !committed {
		r.free <- i
	}
	s.Drawn = err == nil
	if earlier != nil || err != nil && len(s.Uploads) > 0 {
		s.AtlasLost = true
	}
	if earlier != nil {
		for id := range r.images {
			s.MissImage(id)
		}
	}
	return errors.Join(earlier, err)
}

func (r *Renderer) draw(f *frame, s *scene.Scene) (committed bool, err error) {
	c := r.call
	var drawable uintptr
	texture := uintptr(r.target)
	if r.layer != 0 {
		if drawable = c.Send(r.layer, selNextDrawable); drawable != 0 {
			texture = c.Send(objc.ID(drawable), selTexture)
		}
	}
	if texture == 0 && len(s.Uploads)+len(s.ImageUploads)+len(s.ImageReleases) == 0 {
		return false, nil
	}
	commands := objc.ID(c.Send(r.queue, selCommandBuffer))
	if commands == 0 {
		return false, errors.New("metal: cannot start a frame")
	}
	if err := r.updateTextures(f, s, commands); err != nil {
		return false, err
	}
	if texture != 0 {
		if err := r.encode(f, s, commands, texture); err != nil {
			return false, err
		}
	}
	if drawable != 0 && !r.transaction {
		c.Send(commands, selPresent, drawable)
	}
	r.releaseImages(s.ImageReleases)
	c.Send(commands, selAddCompleted, uintptr(f.done))
	c.Send(commands, selCommit)
	if drawable != 0 && r.transaction {
		c.Send(commands, selWaitScheduled)
		c.Send(objc.ID(drawable), selPresentNow)
	}
	return true, nil
}

func (r *Renderer) encode(f *frame, s *scene.Scene, commands objc.ID, texture uintptr) error {
	c := r.call
	// Batches sorts the scene, so instances are copied after it has run.
	r.batches = r.batches[:0]
	for b := range s.Batches() {
		r.batches = append(r.batches, b)
	}
	if err := errors.Join(
		write(r, f, scene.KindShadow, s.Shadows),
		write(r, f, scene.KindQuad, s.Quads),
		write(r, f, scene.KindPath, s.Paths),
		write(r, f, scene.KindUnderline, s.Underlines),
		write(r, f, scene.KindMonochromeSprite, s.MonochromeSprites),
		write(r, f, scene.KindPolychromeSprite, s.PolychromeSprites),
		write(r, f, scene.KindNativeView, s.NativeViews),
	); err != nil {
		return err
	}
	glyphs, emoji := r.atlases[scene.AtlasMonochrome], r.atlases[scene.AtlasPolychrome]
	textures := [...]objc.ID{ // of the kinds that have one
		scene.KindMonochromeSprite: glyphs.texture,
		scene.KindPolychromeSprite: emoji.texture,
		scene.KindPath:             r.atlases[scene.AtlasShapes].texture,
	}
	textured := func(k scene.Kind) bool {
		return k == scene.KindMonochromeSprite || k == scene.KindPolychromeSprite || k == scene.KindPath
	}
	for _, b := range r.batches {
		if textured(b.Kind) && b.Texture == 0 && textures[b.Kind] == 0 {
			return errors.New("metal: the scene has sprites but no atlas")
		}
	}

	c.Send(r.passColor, selSetTexture, texture)
	encoder := objc.ID(c.Send(commands, selRenderEncoder, uintptr(r.pass)))
	if encoder == 0 {
		return errors.New("metal: cannot draw a frame")
	}
	// A layer can hand out a drawable that is older than its latest resize.
	view := scene.ViewportUniforms{
		ViewportSize: [2]float32{
			float32(c.Send(objc.ID(texture), selWidth)), float32(c.Send(objc.ID(texture), selHeight)),
		},
		MonochromeAtlasSize: [2]float32{float32(glyphs.state.Size), float32(glyphs.state.Size)},
		PolychromeAtlasSize: [2]float32{float32(emoji.state.Size), float32(emoji.state.Size)},
	}
	c.Send(encoder, selSetVertexBytes, uintptr(unsafe.Pointer(&view)), unsafe.Sizeof(view), 1)
	bound, last := -1, objc.ID(0)
	for _, b := range r.batches {
		if textured(b.Kind) {
			texture := textures[b.Kind]
			if b.Texture != 0 {
				texture = r.images[b.Texture]
			}
			if texture == 0 {
				s.MissImage(b.Texture)
				continue
			}
			if texture != last {
				last = texture
				c.Send(encoder, selSetFragmentTexture, uintptr(texture), 0)
			}
		}
		if bound != int(b.Kind) {
			bound = int(b.Kind)
			c.Send(encoder, selSetPipeline, uintptr(r.pipelines[b.Kind]))
			c.Send(encoder, selSetVertexBuffer, uintptr(f.buffers[b.Kind].id), 0, 0)
			c.Send(encoder, selSetFragmentBuffer, uintptr(f.buffers[b.Kind].id), 0, 0)
		}
		c.Send(encoder, selDraw, primitiveStrip, 0, 4, uintptr(b.End-b.Start), uintptr(b.Start))
	}
	c.Send(encoder, selEndEncoding)
	return nil
}

// write copies primitives into the frame's buffer for their kind.
func write[T any](r *Renderer, f *frame, kind scene.Kind, src []T) error {
	if len(src) == 0 {
		return nil
	}
	b := &f.buffers[kind]
	if err := r.reserve(b, uintptr(len(src))*unsafe.Sizeof(src[0])); err != nil {
		return err
	}
	copy(unsafe.Slice((*T)(b.contents), len(src)), src)
	return nil
}

// reserve makes b hold at least need bytes. Its contents are lost if it grows.
func (r *Renderer) reserve(b *buffer, need uintptr) error {
	if need <= b.size {
		return nil
	}
	size := max(b.size, minBufferSize)
	for size < need {
		size *= 2
	}
	id := objc.ID(r.call.Send(r.device, selNewBuffer, size, storageModeSharedOpt))
	if id == 0 {
		return fmt.Errorf("metal: cannot allocate %d bytes", size)
	}
	b.id.Send(selRelease)
	*b = buffer{id, objc.Send[unsafe.Pointer](id, selContents), size}
	return nil
}

// finish runs on a Metal thread when the GPU has completed frame i.
func (r *Renderer) finish(i int, commands objc.ID) {
	var err error
	if r.frames[i].call.Send(commands, selStatus) == commandBufferFailed {
		objcrt.Pool(func() { err = fmt.Errorf("metal: frame failed: %s", description(commands.Send(selError))) })
	}
	ms := (objc.Send[float64](commands, selGPUEnd) - objc.Send[float64](commands, selGPUStart)) * 1000
	r.mu.Lock()
	if len(r.gpuTimes) == maxGPUTimes {
		r.gpuTimes = r.gpuTimes[:copy(r.gpuTimes, r.gpuTimes[maxGPUTimes/2:])]
	}
	r.gpuTimes = append(r.gpuTimes, ms)
	r.mu.Unlock()
	r.free <- i
	if err != nil {
		r.fail(err)
	}
}

// fail keeps an error for the next Draw and reports it.
func (r *Renderer) fail(err error) {
	r.mu.Lock()
	r.gpuErr = err
	notify := r.notify
	r.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// OnFailure implements platform.FailureNotifier.
func (r *Renderer) OnFailure(f func()) {
	r.mu.Lock()
	r.notify = f
	r.mu.Unlock()
}

// GPUTimes appends the GPU milliseconds of frames completed since the last call.
// Old values are dropped when it is not called for thousands of frames.
func (r *Renderer) GPUTimes(dst []float64) []float64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	dst = append(dst, r.gpuTimes...)
	r.gpuTimes = r.gpuTimes[:0]
	return dst
}

// idle runs f while the GPU is drawing nothing.
func (r *Renderer) idle(f func()) {
	var held [framesInFlight]int
	for i := range held {
		held[i] = <-r.free
	}
	f()
	for _, i := range held {
		r.free <- i
	}
}

// Destroy waits for unfinished frames and frees the renderer's resources.
func (r *Renderer) Destroy() {
	if r.closed {
		return
	}
	r.closed = true
	r.idle(func() {
		for i := range r.frames {
			for _, b := range r.frames[i].buffers {
				b.id.Send(selRelease)
			}
			r.frames[i].staging.id.Send(selRelease)
			r.frames[i].done.Release()
		}
		for _, p := range r.pipelines {
			p.Send(selRelease)
		}
		for _, a := range r.atlases {
			a.texture.Send(selRelease)
		}
		for _, image := range r.images {
			image.Send(selRelease)
		}
		for _, id := range []objc.ID{r.target, r.layer, r.pass, r.library, r.queue, r.device} {
			id.Send(selRelease)
		}
	})
}
