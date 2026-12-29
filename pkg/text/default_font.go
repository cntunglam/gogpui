package text

import (
	_ "embed"
	"sync"
)

// Inter is the family of the bundled font, which has every weight and an italic.
const Inter = "Inter"

// interBoost makes Inter a little heavier than asked, because text that is drawn
// with plain coverage looks thin.
const interBoost = 1.1

var (
	//go:embed assets/InterVariable.ttf
	interData []byte
	//go:embed assets/InterVariable-Italic.ttf
	interItalicData []byte
)

var (
	inter       = sync.OnceValue(func() *Font { return bundled(interData) })
	interItalic = sync.OnceValue(func() *Font { return bundled(interItalicData) })
)

func bundled(data []byte) *Font {
	f, err := ParseFont(data)
	if err != nil {
		panic(err)
	}
	f.boost = interBoost
	return f
}

// DefaultFont returns the upright Inter.
func DefaultFont() *Font { return inter() }
