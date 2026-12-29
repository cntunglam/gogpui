//go:build darwin && gogpui_devshaders

package metal

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/renderer/metal/shaders"
	"github.com/cntunglam/gogpui/pkg/scene"
)

func snake(s string) string {
	if strings.HasPrefix(s, "_") {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && unicode.IsUpper(c) && unicode.IsLower(rune(s[i-1])) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

func layoutAsserts(vs ...any) string {
	var b strings.Builder
	for _, v := range vs {
		typ := reflect.TypeOf(v)
		fmt.Fprintf(&b, "static_assert(sizeof(%s) == %d, \"%[1]s size\");\n", typ.Name(), typ.Size())
		for i := range typ.NumField() {
			f := typ.Field(i)
			name := snake(f.Name)
			if tag, ok := f.Tag.Lookup("shader"); ok { // the shader has another name, or none
				name = tag
			}
			if name == "-" {
				if !strings.HasPrefix(f.Name, "_") {
					panic(typ.Name() + "." + f.Name + " has no place in the shader, but is not padding")
				}
				continue
			}
			fmt.Fprintf(&b, "static_assert(__builtin_offsetof(%s, %s) == %d, \"%[1]s.%[2]s\");\n", typ.Name(), name, f.Offset)
		}
	}
	return b.String()
}

func TestShaderLayoutMatchesGo(t *testing.T) {
	r := offscreen(t, 8, 8)
	asserts := layoutAsserts(scene.Background{}, scene.Quad{}, scene.Shadow{}, scene.Path{}, scene.Underline{}, scene.MonochromeSprite{}, scene.PolychromeSprite{}, scene.NativeView{}, scene.ViewportUniforms{})
	objcrt.Pool(func() {
		if _, err := compile(r.device, shaders.Source+asserts); err != nil {
			t.Errorf("layouts differ: %v", err)
		}
		wrong := "static_assert(__builtin_offsetof(Quad, bounds) == 8, \"wrong\");"
		if _, err := compile(r.device, shaders.Source+wrong); err == nil {
			t.Error("a wrong offset compiled, so the check proves nothing")
		}
	})
}
