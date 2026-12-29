// Command languages shows text in many scripts, weights, and styles.
package main

import (
	"github.com/cntunglam/gogpui/cmd/internal/demo"
	. "github.com/cntunglam/gogpui/pkg/gpui"
	"github.com/cntunglam/gogpui/pkg/scene"
)

var samples = [][2]string{
	{"Vietnamese", "Tiếng Việt: Người dùng gõ được đường, trường, nghiêng"},
	{"Chinese", "中文：快速的棕色狐狸跳过懒狗"},
	{"Japanese", "日本語：いろはにほへと ちりぬるを カタカナ"},
	{"Korean", "한국어: 다람쥐 헌 쳇바퀴에 타고파"},
	{"Thai", "ภาษาไทย: เป็นมนุษย์สุดประเสริฐเลิศคุณค่า"},
	{"Arabic", "العربية: نص حكيم له سر قاطع 123 GoGPUI"},
	{"Hindi", "हिन्दी: ऋषियों को सताने वाले दुष्ट राक्षसों"},
	{"Emoji", "😀 👍🏽 👨‍👩‍👧‍👦 🇻🇳 ❤️ 1️⃣ in a line of text"},
}

type languages struct{}

func (*languages) Render(*Window, *Context[languages]) Element {
	list := Div().SizeFull().Bg(White).P(24).FlexCol().Gap(10).TextLg()
	for _, s := range samples {
		list.Child(Div().Flex().ItemsCenter().Gap(16).
			Child(Div().W(110).ShrinkNone().TextSm().TextColor(RGB(0x77777f)).Child(Text(s[0]))).
			Child(Div().Flex1().Truncate().Child(Text(s[1]))))
	}
	const styled = "Bold, italic, marked, mistaken, and deleted text"
	return list.Child(StyledText(styled,
		TextRun{Len: 6, Weight: WeightBold},
		TextRun{Len: 8, Italic: true},
		TextRun{Len: 8, Background: RGB(0xfff0a0)},
		TextRun{Len: 8, Underline: TextLine{Thickness: 1, Color: RGB(0xe02020), Wavy: true}},
		TextRun{Len: 6},
		TextRun{Len: 7, LineThrough: TextLine{Thickness: 1}},
	))
}

func newLanguages(*Window, *Context[languages]) languages { return languages{} }

var size = scene.Size{W: 720, H: 480}

func main() { demo.Run("GoGPUI languages", size, newLanguages) }
