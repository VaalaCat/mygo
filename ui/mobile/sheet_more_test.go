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
