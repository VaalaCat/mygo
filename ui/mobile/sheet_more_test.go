package mobile

import (
	"testing"
	"time"

	"github.com/VaalaCat/mygo/style"
	"github.com/VaalaCat/mygo/ui"
)

// sheetTester shows a sheet resting at detents, with a box labeled
// "content" filling it, and returns where the content's top is.
func sheetTester(open *ui.Signal[bool], detents []float32) (*ui.Tester, func() float32) {
	tt := ui.NewTester(func() {
		Sheet(open, SheetOptions{Detents: detents}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 400, 800)
	return tt, func() float32 {
		r, ok := tt.Find("content")
		if !ok {
			return -1
		}
		return r.Y
	}
}

// The window turned, a sheet stays open at its detent of the new height.
func TestSheetTurns(t *testing.T) {
	open := ui.NewSignal(true)
	tt, top := sheetTester(open, []float32{0.5, 1})
	advance(tt, 2*time.Second)
	tt.Resize(800, 300)
	tt.Frame()
	advance(tt, 2*time.Second)
	if !open.Peek() {
		t.Fatal("turned: it closed")
	}
	if y := top(); y < 130 || y > 170 {
		t.Errorf("turned: its content shows at %v of 300", y)
	}
}

// Opened again as it closes, it opens.
func TestSheetReopens(t *testing.T) {
	open := ui.NewSignal(true)
	tt, top := sheetTester(open, []float32{0.5})
	advance(tt, 2*time.Second)
	open.Set(false)
	tt.Frame()
	advance(tt, 50*time.Millisecond)
	open.Set(true)
	tt.Frame()
	advance(tt, 2*time.Second)
	if y := top(); !open.Peek() || y < 0 || y > 420 {
		t.Errorf("reopened: open %v, its content shows at %v", open.Peek(), y)
	}
}

// TestSheetEntrance checks the first layout and the slide that follows it.
func TestSheetEntrance(t *testing.T) {
	ui.TakeTurn(t)
	for _, tc := range []struct {
		name    string
		reduced bool
	}{
		{"spring", false},
		{"reduced motion", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := ui.NewSignal(false)
			var c *ui.Context
			tt := ui.NewTester(func() {
				c = ui.Current()
				Sheet(open, SheetOptions{Label: "panel"}, func() {})
			}, 400, 800)
			defer tt.Close()
			tt.SetReduceMotion(tc.reduced)
			var first [3]float32
			for attempt := range 2 {
				// 1. Open on either side of the frame's timer dispatch.
				if attempt == 1 {
					c.After(16*time.Millisecond, func() { open.Set(true) })
				} else {
					open.Set(true)
				}
				var y [3]float32
				for frame := range 11 {
					tt.Frame()
					if frame%5 == 0 {
						panel, ok := tt.Find("panel")
						if !ok {
							t.Fatal("missing sheet")
						}
						y[frame/5] = panel.Y
					}
				}
				if tc.reduced {
					if y[1] != 400 || y[2] != 400 {
						t.Fatalf("reduced motion: %v", y)
					}
				} else if y[0] != 800 || y[1] >= y[0] || y[2] >= y[1] || y[2] <= 400 {
					t.Fatalf("expected a slide from below: %v", y)
				}
				if attempt == 0 {
					first = y
				} else if y != first {
					t.Fatalf("first %v, reopened %v", first, y)
				}
				// 2. Reopen in mid-dismissal, then close and let it leave the window.
				open.Set(false)
				tt.Advance(80 * time.Millisecond)
				open.Set(true)
				tt.Advance(time.Second)
				if panel, ok := tt.Find("panel"); !ok || panel.Y < 399 || panel.Y > 401 {
					t.Fatalf("reopened: %v", panel)
				}
				open.Set(false)
				tt.Advance(time.Second)
				if _, ok := tt.Find("panel"); ok {
					t.Fatal("still mounted")
				}
			}
		})
	}
}

// TestSheetFitContent checks that one layout keeps the footer at the bottom
// as the content grows, shrinks, and exceeds the tallest detent.
func TestSheetFitContent(t *testing.T) {
	height := ui.NewSignal[float32](100)
	tt := ui.NewTester(func() {
		Sheet(ui.NewSignal(true), SheetOptions{FitContent: true, Detents: []float32{.25, .75}, Label: "panel"}, func() {
			ui.ScrollView().Style(style.Shrink(1), style.MinHeight(0)).Children(func() {
				ui.Box().Style(style.Height(height), style.NoShrink(true))
			})
			ui.Box().Style(style.Height(40), style.NoShrink(true)).Label("footer")
		})
	}, 400, 800)
	defer tt.Close()
	tt.SetInsets(0, 0, 24, 0)
	tt.Advance(time.Second)
	for _, tc := range []struct{ body, panel float32 }{{100, 181}, {240, 321}, {700, 600}, {60, 141}} {
		height.Set(tc.body)
		tt.Frame()
		panel, hasPanel := tt.Find("panel")
		footer, hasFooter := tt.Find("footer")
		if !hasPanel || !hasFooter || abs(panel.H-tc.panel) > 1 || abs(panel.Y+panel.H-800) > 1 || abs(footer.Y+footer.H-776) > 1 {
			t.Fatalf("height %v: panel %v (want height %v), footer %v (want bottom 776)", tc.body, panel, tc.panel, footer)
		}
	}
}

// TestSheetFitContentDismiss drags a short sheet by distances that would not
// reach the dismiss threshold of its maximum height.
func TestSheetFitContentDismiss(t *testing.T) {
	for _, tc := range []struct {
		name      string
		drag      float32
		stillOpen bool
	}{
		{"short drag returns to rest", 39, true},
		{"long drag dismisses", 95, false},
		{"outside tap dismisses", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := ui.NewSignal(true)
			tt := ui.NewTester(func() {
				Sheet(open, SheetOptions{FitContent: true, Detents: []float32{.75}, Label: "panel"}, func() {
					ui.Box().Style(style.Height(120))
				})
			}, 400, 800)
			defer tt.Close()
			tt.Advance(time.Second)
			panel, ok := tt.Find("panel")
			if !ok || abs(panel.H-137) > 1 {
				t.Fatalf("short panel height: %v", panel)
			}
			if tc.drag > 0 {
				from := ui.Point{X: 200, Y: panel.Y + 10}
				swipe(tt, from, ui.Point{X: from.X, Y: from.Y + tc.drag})
			} else {
				outside := ui.Point{X: 200, Y: 100}
				tt.FingerDown(outside)
				tt.FingerUp(outside)
				tt.Advance(time.Second)
			}
			at, mounted := tt.Find("panel")
			if open.Peek() != tc.stillOpen || mounted != tc.stillOpen || mounted && abs(at.Y-panel.Y) > 1 {
				t.Fatalf("open=%v panel=%v, originally %v", open.Peek(), at, panel)
			}
		})
	}
}
