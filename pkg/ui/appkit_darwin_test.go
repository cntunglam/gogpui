package ui

import (
	"bufio"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ebitengine/purego/objc"

	"github.com/cntunglam/gogpui/pkg/internal/objcrt"
	"github.com/cntunglam/gogpui/pkg/internal/objcrt/maintest"
)

var record = flag.Bool("record", false, "write what AppKit's text view does to "+appkitFile)

func TestMain(m *testing.M) { maintest.Main(m) }

// TestRecordAppKit lets an NSTextView without a window edit texts at random.
func TestRecordAppKit(t *testing.T) {
	if !*record {
		t.Skip("runs with -record")
	}
	texts := []string{
		"xin chào, việt‑nam! one two",
		"don't foo.bar foo_bar 3.14 a+b (x) \"hi\"  end",
		"one two\nthree four, five\n\n  six\n",
		"_id = self._x; café e\u0301\u0302t /usr/local",
	}
	commands := make([]string, 0, len(appkitCommands))
	for name := range appkitCommands {
		commands = append(commands, name)
	}
	slices.Sort(commands)
	r := rand.New(rand.NewPCG(3, 4))
	out, err := os.Create(appkitFile)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	w := bufio.NewWriter(out)
	maintest.Run(t, func() {
		objcrt.Load("AppKit")
		objcrt.Pool(func() {
			for i := range 80 {
				view := objcrt.Class("NSTextView").Send(objcrt.Sel("alloc"))
				view = objc.Send[objc.ID](view, objcrt.Sel("initWithFrame:"), objcrt.CGRect{W: 5000, H: 500})
				view.Send(objcrt.Sel("setSmartInsertDeleteEnabled:"), false)
				text := texts[i%len(texts)]
				view.Send(objcrt.Sel("setString:"), objcrt.NSString(text))
				run := appkitRun{Text: text, Caret: r.IntN(3)}
				view.Send(objcrt.Sel("setSelectedRange:"), objcrt.NSRange{Location: uint(run.Caret)})
				for range 40 {
					name := commands[r.IntN(len(commands))]
					if strings.HasPrefix(name, "delete") && r.IntN(3) > 0 {
						continue
					}
					view.Send(objcrt.Sel(name), 0)
					s := objc.Send[objcrt.NSRange](view, objcrt.Sel("selectedRange"))
					step := appkitStep{Command: name, Start: int(s.Location), End: int(s.Location + s.Length)}
					step.Text = objcrt.GoString(view.Send(objcrt.Sel("string")))
					run.Steps = append(run.Steps, step)
					if s.Location > uint(len(utf16.Encode([]rune(step.Text)))) {
						t.Error("the selection is outside of the text")
					}
				}
				view.Send(objcrt.Sel("release"))
				line, err := json.Marshal(run)
				if err != nil {
					t.Error(err)
				}
				w.Write(append(line, '\n'))
			}
		})
	})
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
}
