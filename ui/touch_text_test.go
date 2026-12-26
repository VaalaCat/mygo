package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/VaalaCat/mygo/internal/platform"
	"github.com/VaalaCat/mygo/style"
)

// textTester is a text input holding "hello world", 300 wide.
func textTester(t *testing.T) (*Tester, *Signal[string]) {
	t.Helper()
	v := NewSignal("hello world")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			TextInput(v).Label("Note").Style(style.Width(300))
		})
	}, 400, 200)
	return tt, v
}

// selected returns the selection of the focused input, in runes.
func selected(tt *Tester) (int, int) {
	in := tt.TextInputState()
	return in.Start, in.End
}

// TestTouchTextHandles: a finger held on a word chooses it, with the
// system's edit menu over it; a finger on a handle drags its end, with
// the magnifier, and the menu shows again as it lifts; keys typed take
// the menu away.
func TestTouchTextHandles(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	tt, _ := textTester(t)
	defer tt.Close()
	r := box(t, tt, "Note")
	// On "world", past the middle.
	at := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(at)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(at)
	tt.Frame()
	if a, b := selected(tt); a != 6 || b != 11 {
		t.Fatalf("held on world: selected %d to %d", a, b)
	}
	menu, _ := tt.EditMenu()
	if !slices.Contains(menu, "copy") || !slices.Contains(menu, "cut") {
		t.Fatalf("the edit menu shows %q", menu)
	}
	f := tt.e.touch.(*fingers)
	_, start, end, _, ok := f.handles()
	if !ok {
		t.Fatal("no handles show")
	}
	// iOS's knob at the end of the selection, below its line.
	knob := tt.Image().RGBAAt(int(end.X), int(end.Y+end.H+4))
	if accent := tt.e.theme.Resolve(tt.e.theme.Accent); knob.R != accent.R || knob.G != accent.G || knob.B != accent.B {
		t.Errorf("the end's knob shows %v, not the accent %v", knob, accent)
	}
	// The end handle, dragged back to before "world"'s second letter.
	from := Point{float32(end.X), float32(end.Y + end.H)}
	tt.FingerDown(from)
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("a finger landing leaves the edit menu")
	}
	to := Point{float32(start.X) + (float32(end.X-start.X))/5 + 1, from.Y}
	short := Point{from.X - 7, from.Y}
	tt.FingerMove(short)
	if a, b := selected(tt); a != 6 || b != 10 {
		t.Errorf("the end moved 7pt: selected %d to %d, want 6 to 10", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier during the 7pt adjustment")
	}
	tt.FingerMove(to)
	if a, b := selected(tt); a != 6 || b >= 11 || b <= 6 {
		t.Errorf("the end dragged: selected %d to %d", a, b)
	}
	if _, ok := tt.Magnifier(); !ok {
		t.Error("no magnifier as the handle moves")
	}
	tt.FingerUp(to)
	tt.Frame()
	if _, ok := tt.Magnifier(); ok {
		t.Error("the magnifier stays as the finger lifts")
	}
	if menu, _ := tt.EditMenu(); menu == nil {
		t.Error("no edit menu as the finger lifts off the handle")
	}
	tt.Type("X")
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Error("typing leaves the edit menu")
	}
}

// A tap at the end or in an empty editor only places the caret, even
// when there is something to paste.
func TestTouchTextTapCaret(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, text := range []string{"", "hello world"} {
		t.Run("text="+text, func(t *testing.T) {
			value := NewSignal(text)
			tt := NewTester(func() {
				TextArea(value).Label("Note").Style(style.Width(300), style.Height(80))
			}, 400, 200)
			defer tt.Close()
			tt.SetClipboard("paste me")
			r := box(t, tt, "Note")
			p := Point{r.X + r.W - 10, r.Y + 12}
			for range 2 {
				tt.FingerDown(p)
				tt.FingerUp(p)
				tt.Advance(20 * time.Millisecond)
				if a, b := selected(tt); a != len(text) || b != len(text) {
					t.Fatalf("tap selected %d..%d, want %d", a, b, len(text))
				}
				if menu, _ := tt.EditMenu(); len(menu) != 0 {
					t.Fatalf("tap showed %q", menu)
				}
			}
			f := tt.e.touch.(*fingers)
			if !f.caretHandle() {
				t.Fatal("tap did not show the caret handle")
			}
			tt.Advance(5 * time.Second)
			if f.caretHandle() {
				t.Error("the caret's handle stays")
			}
		})
	}
}

func TestTouchTextPasteAndSelect(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, tc := range []struct {
		name  string
		paste func(*Tester)
	}{
		{"IME", func(tt *Tester) { tt.TextInputState().Client.ReplaceText(nil, " pasted") }},
		{"system menu", func(tt *Tester) { tt.SetClipboard(" pasted"); tt.Command("paste") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt, value := textTester(t)
			defer tt.Close()
			r := box(t, tt, "Note")
			p := Point{r.X + r.W - 10, r.Y + r.H/2}
			tt.FingerDown(p)
			tt.FingerUp(p)
			tt.Frame()
			f := tt.e.touch.(*fingers)
			if !f.caretHandle() {
				t.Fatal("no caret handle before paste")
			}
			tc.paste(tt)
			tt.Frame()
			if value.Peek() != "hello world pasted" {
				t.Fatalf("paste produced %q", value.Peek())
			}
			if f.caretHandle() {
				t.Error("paste left the caret handle showing")
			}
			c := tt.TextInputState().Client
			end, _, ok := c.BoundsForRange(platform.TextRange{Start: 18, End: 18})
			if !ok {
				t.Fatal("no geometry at end of pasted text")
			}
			p = Point{float32(end.X) - 4, float32(end.Y + end.H/2)}
			tt.FingerDown(p)
			tt.Advance(650 * time.Millisecond)
			tt.FingerUp(p)
			if a, b := selected(tt); a != 12 || b != 18 {
				t.Errorf("long press after paste selected %d..%d, want pasted", a, b)
			}
			if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
				t.Errorf("selected word has no copy menu: %q", menu)
			}
		})
	}
}

// TestTouchTextZoom: zoomed, the system's edit menu and magnifier show
// where the text is in the window, and the input method's client tells
// the window's places, as the window's DIPs are the zoom's times the
// content's.
func TestTouchTextZoom(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	type told struct {
		menu, magnifier, finger Point
		bounds                  Rect
		index                   int
	}
	at := func(z float32) told {
		t.Helper()
		tt, _ := textTester(t)
		tt.SetZoom(z)
		r := box(t, tt, "Note") // in the window's DIPs
		win := func(p Point) Point { return Point{p.X * z, p.Y * z} }
		// Held on "world".
		p := Point{r.X + r.W*0.75 - 100*z, r.Y + r.H/2}
		tt.FingerDown(p)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(p)
		tt.Frame()
		if a, b := selected(tt); a != 6 || b != 11 {
			t.Fatalf("zoomed %v, held on world: selected %d to %d", z, a, b)
		}
		var w told
		_, w.menu = tt.EditMenu()
		c := tt.TextInputState().Client
		b, _, ok := c.BoundsForRange(platform.TextRange{Start: 6, End: 6})
		if !ok {
			t.Fatalf("zoomed %v: no bounds", z)
		}
		w.bounds = Rect{float32(b.X), float32(b.Y), float32(b.W), float32(b.H)}
		w.index, _ = c.IndexForPoint(b.X+1, b.Y+b.H/2)
		f := tt.e.touch.(*fingers)
		_, _, end, _, _ := f.handles()
		from := win(Point{float32(end.X), float32(end.Y + end.H)})
		tt.FingerDown(from)
		w.finger = Point{from.X - 10*z, from.Y}
		tt.FingerMove(Point{from.X - 5*z, from.Y})
		tt.FingerMove(w.finger)
		w.magnifier, _ = tt.Magnifier()
		tt.FingerUp(w.finger)
		return w
	}
	a, b := at(1), at(2)
	if a.menu == (Point{}) || b.menu != (Point{2 * a.menu.X, 2 * a.menu.Y}) {
		t.Errorf("edit menu at %v zoomed 2 times, %v unzoomed", b.menu, a.menu)
	}
	if a.magnifier != a.finger || b.magnifier != b.finger {
		t.Errorf("magnifier at %v under the finger at %v, %v under %v unzoomed", b.magnifier, b.finger, a.magnifier, a.finger)
	}
	if b.bounds != (Rect{2 * a.bounds.X, 2 * a.bounds.Y, 2 * a.bounds.W, 2 * a.bounds.H}) {
		t.Errorf("the client's bounds %v zoomed 2 times, %v unzoomed", b.bounds, a.bounds)
	}
	if a.index != 6 || b.index != 6 {
		t.Errorf("the client's index at the bounds: %d zoomed, %d unzoomed", b.index, a.index)
	}
}

// TestTouchPansSelectableText: a finger dragging over a text that can be
// selected, alone or in a Selectable container, pans what scrolls around
// it rather than selecting, also once it rested past the press delay, as
// before 1.0 (#3450); what the app gave OnPointer still follows it.
func TestTouchPansSelectableText(t *testing.T) {
	long := strings.Repeat("A line of text to drag a finger over. ", 200)
	cases := []struct {
		name  string
		body  func()
		still bool
	}{
		{"text", func() { Text(long).Selectable() }, false},
		{"column", func() { Column().Children(func() { Text(long) }).Selectable() }, false},
		{"rich text", func() {
			RichText(func() { Text(long); Link("a link", "https://example.com") }).Selectable()
		}, false},
		{"rich text in a column", func() {
			Column().Children(func() { RichText(func() { Text(long) }) }).Selectable()
		}, false},
		{"OnPointer", func() { Text(long).Selectable().OnPointer(func(PointerEvent) {}) }, true},
	}
	for _, c := range cases {
		for _, rest := range []time.Duration{0, 150 * time.Millisecond} {
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(c.body)
			}, 390, 760)
			tt.Frame()
			tt.FingerDown(Point{200, 500})
			tt.Advance(rest)
			for i := 1; i <= 20; i++ {
				tt.FingerMove(Point{200, 500 - float32(i)*15})
				tt.Advance(16 * time.Millisecond)
			}
			tt.FingerUp(Point{200, 200})
			tt.Advance(16 * time.Millisecond)
			y, _ := scrollOf(tt, sv)
			if c.still && y != 0 {
				t.Errorf("%s, rested %v: scrolled %v, not following the finger", c.name, rest, y)
			} else if !c.still && y < 250 {
				t.Errorf("%s, rested %v: scrolled %v", c.name, rest, y)
			}
			tt.Close()
		}
	}
}

// TestTouchHoldSelectsWord: a finger held on a text that can be selected
// chooses the word under it, with the system's edit menu, as before 1.0.
func TestTouchHoldSelectsWord(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, name := range []string{"text", "column"} {
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start)).Children(func() {
				if name == "text" {
					Text("alpha beta gamma").Selectable()
				} else {
					Column().Children(func() { Text("alpha beta gamma") }).Selectable()
				}
				Box().Style(style.Height(2000), style.NoShrink(true))
			})
		}, 390, 760)
		tt.Frame()
		r := box(t, tt, "alpha beta gamma")
		at := Point{r.X + r.W/2, r.Y + r.H/2} // on "beta"
		tt.FingerDown(at)
		tt.Advance(600 * time.Millisecond)
		tt.FingerUp(at)
		tt.Frame()
		if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") {
			t.Errorf("%s: the edit menu shows %q", name, menu)
		}
		if !tt.Command("copy") || tt.Clipboard() != "beta" {
			t.Errorf("%s: held on beta, copied %q", name, tt.Clipboard())
		}
		tt.Close()
	}
}

// TestTouchSelectableHandles drags both ends of a word, including across texts.
func TestTouchSelectableHandles(t *testing.T) {
	for _, tc := range []struct {
		name  string
		multi bool
		want  string
	}{{"single", false, "alpha i gamma"}, {"scope", true, "alpha\ni\ngamma"}} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			tt := NewTester(func() {
				Column().Style(style.Padding(40), style.Align(style.Start)).Children(func() {
					if tc.multi {
						Column().Style(style.Align(style.Start)).Children(func() { Text("alpha"); Text("i"); Text("gamma") }).Selectable()
					} else {
						Text("alpha i gamma").Selectable()
					}
				})
			}, 390, 760)
			defer tt.Close()
			tt.Frame()
			var first, last Rect
			var at Point
			if tc.multi {
				first, last = box(t, tt, "alpha"), box(t, tt, "gamma")
				mid := box(t, tt, "i")
				at = Point{mid.X + mid.W/2, mid.Y + mid.H/2}
			} else {
				first = box(t, tt, "alpha i gamma")
				last = first
				at = Point{first.X + first.W*0.42, first.Y + first.H/2}
			}
			tt.FingerDown(at)
			tt.Advance(600 * time.Millisecond)
			tt.FingerUp(at)
			tt.Frame()
			f := tt.e.touch.(*fingers)
			ends := func() (Point, Point) {
				t.Helper()
				_, a, b, _, ok := f.handles()
				if !ok {
					t.Fatal("no selection handles")
				}
				return Point{float32(a.X), float32(a.Y + a.H + 9)}, Point{float32(b.X), float32(b.Y + b.H + 9)}
			}
			a, b := ends()
			if f.handleAt(a.X, a.Y) != handleStart || f.handleAt(b.X, b.Y) != handleEnd {
				t.Fatalf("overlapping hit targets: %v %v", a, b)
			}
			drag := func(from, to Point) {
				t.Helper()
				tt.FingerDown(from)
				tt.FingerMove(to)
				tt.FingerUp(to)
				tt.Frame()
				if menu, _ := tt.EditMenu(); !slices.Contains(menu, "copy") || tt.TextInputState().Active {
					t.Fatalf("menu %v, input active %v", menu, tt.TextInputState().Active)
				}
			}
			// Cross the anchor in both directions without lifting the finger.
			tt.FingerDown(b)
			tt.FingerMove(Point{first.X - 1, first.Y + first.H/2 + 12})
			if f.tx.held != handleStart {
				t.Fatal("end did not cross the anchor")
			}
			tt.FingerMove(b)
			if f.tx.held != handleEnd {
				t.Fatal("start did not cross back")
			}
			tt.FingerUp(b)
			drag(b, Point{last.X + last.W + 1, last.Y + last.H/2 + 12})
			a, _ = ends()
			drag(a, Point{first.X - 1, first.Y + first.H/2 + 12})
			a, b = ends()
			if a.X != first.X || b.X < last.X+last.W-1 || !tt.Command("copy") || tt.Clipboard() != tc.want {
				t.Fatalf("selection %v to %v, text %q, want %q", a, b, tt.Clipboard(), tc.want)
			}
			tt.FingerDown(Point{300, 300})
			tt.FingerUp(Point{300, 300})
			tt.Frame()
			if _, _, _, _, ok := f.handles(); ok {
				t.Fatal("blank tap kept handles")
			}
		})
	}
}

func TestTouchRepeatCaretTarget(t *testing.T) {
	for _, tc := range []struct {
		name   string
		button bool
	}{{"caret", false}, {"keep-focus", true}} {
		t.Run(tc.name, func(t *testing.T) {
			var input Element
			clicked := false
			value := NewSignal("hello world")
			tt := NewTester(func() {
				Column().Style(style.Gap(60)).Children(func() {
					input = TextInput(value).Label("field").Style(style.Width(250))
					Box().Label("button").Style(style.Width(200), style.Height(50)).KeepFocus().OnClick(func() { clicked = true })
				})
			}, 300, 300)
			defer tt.Close()
			tap := func(p Point) { tt.FingerDown(p); tt.FingerUp(p); tt.Advance(20 * time.Millisecond) }
			r := box(t, tt, "field")
			p := Point{r.X + r.W - 12, r.Y + r.H/2}
			tap(p)
			if tc.button {
				r = box(t, tt, "button")
				p = Point{r.X + 10, r.Y + 10}
			}
			tap(p)
			menu, _ := tt.EditMenu()
			if !input.Focused() || clicked != tc.button || len(menu) != 0 {
				t.Fatalf("focus=%v clicked=%v menu=%v", input.Focused(), clicked, menu)
			}
		})
	}
}

func TestTouchCancelHandleMenu(t *testing.T) {
	tt, _ := textTester(t)
	defer tt.Close()
	r := box(t, tt, "Note")
	p := Point{r.X + r.W*0.75 - 100, r.Y + r.H/2}
	tt.FingerDown(p)
	tt.Advance(600 * time.Millisecond)
	tt.FingerUp(p)
	_, _, b, _, ok := tt.e.touch.(*fingers).handles()
	if !ok {
		t.Fatal("no selection handles")
	}
	tt.FingerDown(Point{float32(b.X), float32(b.Y + b.H)})
	tt.FingerCancel()
	if menu, _ := tt.EditMenu(); menu != nil {
		t.Fatalf("cancel showed %v", menu)
	}
}

type keyboardOnlyClient struct{ commandClient }

func (*keyboardOnlyClient) KeyboardOnly() bool { return true }
func TestTouchKeyboardOnly(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	c := &keyboardOnlyClient{}
	tt := primitiveTester(c)
	defer tt.Close()
	p := Point{120, 40}
	for _, delay := range []time.Duration{0, 0, 600 * time.Millisecond} {
		tt.FingerDown(p)
		tt.Advance(delay)
		tt.FingerUp(p)
		tt.Advance(20 * time.Millisecond)
		f := tt.e.touch.(*fingers)
		_, _, _, _, ok := f.handles()
		if menu, _ := tt.EditMenu(); ok || menu != nil || f.caretHandle() {
			t.Errorf("handles=%v menu=%v", ok, menu)
		}
	}
	tt.Compose("ni", 2)
	if c.mark == nil {
		t.Fatal("composition missing")
	}
	tt.Type("你")
	if c.text != "你" || !tt.TextInputState().Active {
		t.Fatalf("keyboard: %q", c.text)
	}
}
func TestTouchCaretOutside(t *testing.T) {
	for _, kind := range []string{"modal", "covered", "button", "blank", "caret"} {
		t.Run(kind, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			open := NewSignal(false)
			value := NewSignal("hello")
			var field Element
			tt := NewTester(func() {
				Column().Style(style.Gap(55)).Children(func() {
					field = TextInput(value).Label("field").Style(style.Width(250))
					Box().Label("keep").Style(style.Width(200), style.Height(45)).KeepFocus().OnClick(func() {})
				})
				DialogBase(open, func(_, panel Element) { panel.Style(style.Width(100), style.Height(100)); Text("dialog") })
			}, 350, 400)
			defer tt.Close()
			tap := func(p Point) { tt.FingerDown(p); tt.FingerUp(p); tt.Advance(20 * time.Millisecond) }
			r := box(t, tt, "field")
			p := Point{r.X + r.W - 12, r.Y + r.H/2}
			tap(p)
			f := tt.e.touch.(*fingers)
			if !f.caretHandle() {
				t.Fatal("no initial caret")
			}
			switch kind {
			case "modal", "covered":
				open.Set(true)
				tt.Frame()
				if kind == "covered" {
					field.Focus()
				}
				tt.Frame()
				if _, _, _, _, ok := f.handles(); ok {
					t.Error("handle above modal")
				}
				tap(Point{320, 30})
				if open.Peek() || tt.TextInputState().Active {
					t.Errorf("open=%v keyboard=%v", open.Peek(), tt.TextInputState().Active)
				}
			case "button":
				r = box(t, tt, "keep")
				tap(Point{r.X + 5, r.Y + 10})
				if !field.Focused() {
					t.Error("lost focus")
				}
			case "blank":
				tap(Point{320, 360})
			case "caret":
				tap(p)
			}
			menu, _ := tt.EditMenu()
			if (kind == "caret") != f.caretHandle() || len(menu) != 0 {
				t.Fatalf("caret=%v menu=%v", f.caretHandle(), menu)
			}
		})
	}
}

// A second tap on the focused input asks the host to show the keyboard
// again. Pans, a tap stopping a fling and a long press are not taps.
func TestTouchReshowsKeyboard(t *testing.T) {
	for _, tc := range []struct {
		name      string
		makeInput func() Element
	}{
		{"TextInput", func() Element { return TextInput(NewSignal("hello world")).Element }},
		{"TextArea", func() Element { return TextArea(NewSignal("hello world")).Element }},
		{"KeyboardOnly", func() Element { return Box().TextInputClient(&keyboardOnlyClient{}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var view, input Element
			tt := NewTester(func() {
				view = ScrollView().Style(style.Height(style.Fill)).Children(func() {
					input = tc.makeInput().Label("input").Style(style.Width(240), style.Height(180), style.NoShrink(true))
					Box().Style(style.Height(600), style.NoShrink(true))
				})
			}, 300, 260)
			defer tt.Close()
			p := Point{120, 50}
			tap := func(p Point) { tt.FingerDown(p); tt.FingerUp(p) }
			show := func() uint32 { return tt.TextInputState().ShowKeyboard }
			tap(p)
			if !input.Focused() || !tt.TextInputState().Active || show() != 0 {
				t.Fatalf("first tap: focus=%v, state=%+v", input.Focused(), tt.TextInputState())
			}
			// The keyboard covers part of the phone and is dismissed without changing focus.
			tt.SetInsets(0, 0, 90, 0)
			tt.SetInsets(0, 0, 0, 0)
			before, calls := show(), tt.h.inputCalls
			tap(p)
			if !input.Focused() || !tt.TextInputState().Active || show() != before+1 || tt.h.inputCalls <= calls {
				t.Errorf("retap: request %d→%d, notifications %d→%d, focus=%v", before, show(), calls, tt.h.inputCalls, input.Focused())
			}
			before = show()
			tt.FingerDown(p)
			tt.Advance(600 * time.Millisecond)
			tt.FingerUp(p)
			if show() != before {
				t.Errorf("long press asked for keyboard: %d→%d", before, show())
			}
			tt.FingerDown(Point{120, 146})
			tt.FingerMove(Point{120, 122})
			tt.FingerMove(Point{120, 98})
			tt.FingerUp(Point{120, 74})
			y, _ := scrollOf(tt, view)
			if show() != before || y <= 0 || !tt.FingersMoving() {
				t.Fatalf("pan: keyboard %d→%d scroll=%g fling=%v", before, show(), y, tt.FingersMoving())
			}
			tap(p)
			stopped, _ := scrollOf(tt, view)
			tt.Advance(time.Second)
			if after, _ := scrollOf(tt, view); show() != before || after != stopped {
				t.Errorf("stop fling: keyboard %d→%d, scroll %g→%g", before, show(), stopped, after)
			}
		})
	}
}

// The Android caret handle's touch target overlaps the text of short fields.
func TestTouchCaretHandleReshowsKeyboard(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, input := range []struct {
		name string
		make func() Element
	}{
		{"TextInput", func() Element { return TextInput(NewSignal("hello world")).Element }},
		{"TextArea", func() Element { return TextArea(NewSignal("hello world")).Element }},
	} {
		for _, gesture := range []struct {
			name string
			want uint32
		}{
			{"tap", 1}, {"jitter", 1}, {"drag", 0}, {"long press", 0}, {"cancel", 0}, {"outside", 0},
		} {
			t.Run(input.name+"/"+gesture.name, func(t *testing.T) {
				var field Element
				tt := NewTester(func() {
					Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
						field = input.make().Style(style.Width(240), style.Height(44), style.MinHeight(44))
					})
				}, 300, 240)
				defer tt.Close()
				r := field.Bounds()
				p := Point{r.X + 31, r.Y + r.H/2}
				tt.FingerDown(p)
				tt.FingerUp(p)
				tt.SetInsets(0, 0, 90, 0)
				tt.SetInsets(0, 0, 0, 0)
				tt.Advance(450 * time.Millisecond)
				f := tt.e.touch.(*fingers)
				if gesture.name == "outside" {
					_, _, caret, _, _ := f.handles()
					p = Point{float32(caret.X), r.Y + r.H + 1}
				}
				if !field.Focused() || f.handleAt(p.X, p.Y) != handleCaret {
					t.Fatalf("test did not hit caret handle at %v in %v", p, r)
				}
				before := tt.TextInputState()
				calls := tt.h.inputCalls
				tt.FingerDown(p)
				switch gesture.name {
				case "jitter":
					p.X++
					tt.FingerMove(p)
				case "drag":
					// Coming back to the landing point still isn't a tap.
					tt.FingerMove(Point{p.X + 24, p.Y})
					if tt.TextInputState().Start == before.Start {
						t.Fatal("drag did not move the caret")
					}
					tt.FingerMove(p)
				case "long press":
					tt.Advance(650 * time.Millisecond)
				}
				if gesture.name == "cancel" {
					tt.FingerCancel()
				} else {
					tt.FingerUp(p)
				}
				if got := tt.TextInputState().ShowKeyboard - before.ShowKeyboard; got != gesture.want {
					t.Errorf("keyboard show requests = %d, want %d", got, gesture.want)
				}
				if gesture.want > 0 && tt.h.inputCalls <= calls {
					t.Error("host was not notified of the request")
				}
				menu, _ := tt.EditMenu()
				if gesture.name == "long press" {
					if a, b := selected(tt); a != 0 || b != 5 || !slices.Contains(menu, "copy") {
						t.Errorf("long press on the caret selected %d..%d and showed %q", a, b, menu)
					}
				} else if len(menu) != 0 {
					t.Errorf("%s on the caret showed %q", gesture.name, menu)
				}
			})
		}
	}
}
