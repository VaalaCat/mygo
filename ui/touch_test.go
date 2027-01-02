package ui

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/VaalaCat/mygo/internal/platform"
	"github.com/VaalaCat/mygo/style"
)

var tall = style.Of(style.Height(1000), style.NoShrink(true))

// scrollOf returns how far el scrolled down and what shows past its ends.
func scrollOf(tt *Tester, el Element) (y, over float32) {
	x := tt.e.x(el.id)
	return x.scroll.scrollY, x.scroll.overY
}

func withOverscroll(t *testing.T, k overscroll) {
	old := overscrollKind
	overscrollKind = k
	t.Cleanup(func() { overscrollKind = old })
}

// A finger pans what scrolls under it once it moves, and the press ends
// without a click; lifted as it moves, the content flings on and slows
// down to a stop.
func TestTouchPans(t *testing.T) {
	var sv Element
	clicks := 0
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(tall).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	// A tap clicks.
	tt.FingerDown(Point{100, 150})
	tt.FingerUp(Point{100, 150})
	if y, _ := scrollOf(tt, sv); clicks != 1 || y != 0 {
		t.Fatalf("a tap: %d clicks, scrolled to %v", clicks, y)
	}
	// Moving less than the slop is still a press.
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 146})
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("within the slop: scrolled to %v", y)
	}
	// Past it, the finger drags the content, which follows it from there.
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if y, _ := scrollOf(tt, sv); y != 42 {
		t.Errorf("dragged 42 up: scrolled to %v", y)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60})
	at, _ := scrollOf(tt, sv)
	if at != 82 {
		t.Errorf("after the pan: at %v", at)
	}
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 20})
	if clicks != 1 {
		t.Errorf("a pan clicked: %d clicks", clicks)
	}
	// It flings on, slower and slower, until it stops.
	tt.Advance(50 * time.Millisecond)
	if y, _ := scrollOf(tt, sv); y <= at {
		t.Errorf("no fling: at %v, was %v", y, at)
	}
	for range 400 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); tt.FingersMoving() || y <= at || y > 800 {
		t.Errorf("after the fling: at %v, moving %v", y, tt.FingersMoving())
	}
	// Idle: no frames asked for, and a frame paints nothing.
	if tt.FrameRequested() {
		t.Errorf("idle after the fling: a frame requested")
	}
	before := tt.Stats().Painted
	tt.Advance(time.Second)
	if n := tt.Stats().Painted - before; n != 0 {
		t.Errorf("idle after the fling: %d nodes painted", n)
	}
	// A finger stops a fling and taps nothing.
	tt.FingerDown(Point{100, 150})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerUp(Point{100, 40})
	tt.Advance(16 * time.Millisecond)
	tt.FingerDown(Point{100, 100})
	tt.FingerUp(Point{100, 100})
	stopped, _ := scrollOf(tt, sv)
	tt.Advance(time.Second)
	if y, _ := scrollOf(tt, sv); y != stopped || clicks != 1 {
		t.Errorf("a tap on a fling: moved from %v to %v, %d clicks", stopped, y, clicks)
	}
}

// A pan paints the container and what moves into view, and runs no
// binding and lays out nothing.
func TestTouchPanBudget(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for i := range 50 {
				Textf("row %d", i).Style(style.Height(40), style.NoShrink(true))
			}
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 130})
	before := tt.Stats()
	tt.FingerMove(Point{100, 90})
	s := tt.Stats()
	if y, _ := scrollOf(tt, sv); y != 52 {
		t.Fatalf("scrolled to %v", y)
	}
	if d := s.Bindings - before.Bindings; d != 0 {
		t.Errorf("a pan ran %d bindings", d)
	}
	if d := s.Measured - before.Measured + s.Arranged - before.Arranged; d != 0 {
		t.Errorf("a pan laid out %d nodes", d)
	}
	if d := s.Shaped - before.Shaped; d > 1 {
		t.Errorf("a pan shaped %d texts", d)
	}
	tt.FingerUp(Point{100, 90})
}

// The view lays out inside what covers the window's edges.
func TestInsets(t *testing.T) {
	var top Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			top = Box().Style(style.Height(20), style.NoShrink(true))
		})
	}, 200, 400)
	tt.SetInsets(30, 0, 50, 10)
	if r := top.Bounds(); r.Y != 30 || r.X != 10 || r.W != 190 {
		t.Errorf("under the insets: %+v", r)
	}
}

// A finger on what scrolls presses only once pressDelay passed without it
// moving: a pan that starts sooner presses nothing.
func TestTouchPressDelay(t *testing.T) {
	var b Element
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			b = Box().Style(tall).OnClick(func() {})
		})
	}, 200, 200)
	pressed := func() bool { return tt.e.n(b.id).state&statePressed != 0 }
	tt.FingerDown(Point{100, 100})
	if pressed() {
		t.Error("pressed before the delay")
	}
	tt.Advance(pressDelay + 20*time.Millisecond)
	if !pressed() {
		t.Error("not pressed after the delay")
	}
	tt.FingerUp(Point{100, 100})
	tt.Advance(time.Second)
	tt.FingerDown(Point{100, 150})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 120})
	tt.Advance(pressDelay * 2)
	if pressed() {
		t.Error("a pan pressed")
	}
	tt.FingerUp(Point{100, 100})
}

// A finger keeps to the way it first went, and to the container that
// scrolls that way: a list across inside a list down takes only what goes
// across.
func TestTouchLocksAxis(t *testing.T) {
	var outer, inner Element
	tt := NewTester(func() {
		outer = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			inner = Box().Style(style.Overflow(style.ScrollX), style.Height(100), style.NoShrink(true), style.Direction(style.Horizontal)).Children(func() {
				Box().Style(style.Width(1000), style.Height(100), style.NoShrink(true))
			})
			Box().Style(tall)
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{70, 52}) // across
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{40, 90}) // then diagonally: it keeps going across
	if ix, oy := tt.e.x(inner.id).scroll.scrollX, tt.e.x(outer.id).scroll.scrollY; ix != 52 || oy != 0 {
		t.Errorf("across: inner %v, outer %v", ix, oy)
	}
	tt.FingerUp(Point{40, 90})
	tt.Advance(5 * time.Second)
	tt.FingerDown(Point{100, 150})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{102, 120}) // down the list, from outside the inner one
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{102, 100})
	if oy := tt.e.x(outer.id).scroll.scrollY; oy != 42 {
		t.Errorf("down: outer %v", oy)
	}
	tt.FingerUp(Point{102, 100})
}

// TestTouchPanStart 验证仅实际接收拖动的容器在首次位移前收到一次主轴通知。
func TestTouchPanStart(t *testing.T) {
	for _, tc := range []struct {
		name         string
		start, move  Point
		outer, inner style.Axis
	}{
		{name: "outer vertical", start: Point{180, 260}, move: Point{180, 220}, outer: style.Vertical},
		{name: "inner horizontal", start: Point{180, 100}, move: Point{140, 100}, inner: style.Horizontal},
		{name: "inner vertical", start: Point{180, 100}, move: Point{180, 60}, inner: style.Vertical},
		{name: "tap", start: Point{180, 100}, move: Point{180, 100}},
		{name: "below threshold", start: Point{180, 100}, move: Point{180, 98}},
		{name: "no target", start: Point{180, 260}, move: Point{140, 260}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 1. 外层只纵向滚动，内层支持双轴。
			var outer, inner *ListElement[int, int]
			outerScroll, innerScroll := NewScrollState(), NewScrollState()
			var gotOuter, gotInner style.Axis
			var calls, clicks int
			tt := NewTester(func() {
				outer = List(ints(10), self, func(i int, _ ListRow) {
					if i == 0 {
						inner = List(ints(20), self, textRow).Style(laFlat, style.Height(200), style.Width(style.Fill)).RowStyle(laFlat).RowHeight(40).RowWidth(650)
						inner.TrackScroll(innerScroll)
						inner.OnClick(func() { clicks++ })
						inner.OnPanStart(func(axis style.Axis) {
							calls++
							gotInner = axis
							if inner.ScrollX() != 0 {
								t.Fatal("notified after horizontal scroll")
							}
						})
					}
				}).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat).RowHeight(240)
				outer.TrackScroll(outerScroll)
				outer.OnPanStart(func(axis style.Axis) { calls++; gotOuter = axis })
			}, 390, 400)
			defer tt.Close()
			// 2. 程序滚动不通知；拖动超过阈值时只通知命中的容器。
			outer.ScrollBy(20)
			tt.Frame()
			if calls != 0 {
				t.Fatal("programmatic scroll started a pan")
			}
			tt.FingerDown(tc.start)
			tt.FingerMove(tc.move)
			if gotOuter != tc.outer || gotInner != tc.inner || calls > 1 {
				t.Fatalf("outer=%v inner=%v calls=%d", gotOuter, gotInner, calls)
			}
			// 3. 后续移动和松手惯性不重复通知。
			before := calls
			end := Point{2*tc.move.X - tc.start.X, 2*tc.move.Y - tc.start.Y}
			tt.FingerMove(end)
			var offset func() float32
			switch {
			case tc.outer == style.Vertical:
				offset = outerScroll.Y
			case tc.inner == style.Horizontal:
				offset = inner.ScrollX
			case tc.inner == style.Vertical:
				offset = innerScroll.Y
			}
			var beforeRelease float32
			if offset != nil {
				beforeRelease = offset()
			}
			tt.FingerUp(end)
			tt.Advance(50 * time.Millisecond)
			if offset != nil && offset() <= beforeRelease {
				t.Fatalf("no fling after release: scroll=%g, was %g", offset(), beforeRelease)
			}
			if tc.start == tc.move && clicks != 1 {
				t.Fatalf("tap delivered %d clicks, want 1", clicks)
			}
			if calls != before {
				t.Fatalf("calls=%d, want %d", calls, before)
			}
		})
	}
}

// TestTouchListRowWidth 验证嵌套列表的横向手势和纵向边缘交接。
func TestTouchListRowWidth(t *testing.T) {
	for _, tc := range []struct {
		name            string
		rows            int
		width           float32
		vertical, fling bool
	}{
		{name: "single line", rows: 1, width: 650},
		{name: "multiple lines", rows: 10, width: 650},
		{name: "short line passes drag", rows: 1, width: 200},
		{name: "vertical edge", rows: 10, width: 650, vertical: true},
		{name: "fling", rows: 10, width: 650, fling: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 1. 在纵向列表中嵌入可横向拖动的面板和输出列表。
			var outer, inner *ListElement[int, int]
			var dragged bool
			outerScroll, innerScroll := NewScrollState(), NewScrollState()
			tt := NewTester(func() {
				outer = List(ints(12), self, func(i int, _ ListRow) {
					if i != 2 {
						return
					}
					Box().Style(style.Width(style.Fill), style.Height(200)).DragAxis(style.Horizontal).OnPointer(func(ev PointerEvent) {
						if ev.Kind == PointerMove {
							dragged = true
						}
					}).Children(func() {
						inner = List(ints(tc.rows), self, textRow).Style(laFlat, style.Width(style.Fill), style.Height(200)).RowStyle(laFlat).RowHeight(40).RowWidth(tc.width)
						inner.TrackScroll(innerScroll)
					})
				}).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat).RowHeight(240)
				outer.TrackScroll(outerScroll)
			}, 390, 400)
			defer tt.Close()
			outer.ScrollBy(480)
			tt.Frame()
			start, end := Point{190, 100}, Point{150, 100}
			if tc.vertical {
				inner.ScrollToEnd()
				tt.Frame()
				end = Point{190, 60}
			}
			// 2. 短行交给面板，纵向到底交给外层，横滑只移动超宽行。
			tt.FingerDown(start)
			tt.FingerMove(end)
			if tc.vertical {
				if outerScroll.Y() != 512 || innerScroll.Y() != 200 || inner.ScrollX() != 0 {
					t.Fatalf("outer=%g inner=%g x=%g", outerScroll.Y(), innerScroll.Y(), inner.ScrollX())
				}
				return
			}
			if tc.width == 200 {
				if !dragged || inner.ScrollX() != 0 {
					t.Fatalf("dragged=%v x=%g", dragged, inner.ScrollX())
				}
				return
			}
			if inner.ScrollX() != 32 || dragged || outerScroll.Y() != 480 || innerScroll.Y() != 0 {
				t.Fatalf("x=%g dragged=%v outer=%g inner=%g", inner.ScrollX(), dragged, outerScroll.Y(), innerScroll.Y())
			}
			// 3. 快速松手继续横滑，停稳后反向拖动则回到行首。
			if tc.fling {
				tt.FingerUp(end)
				tt.Advance(50 * time.Millisecond)
				if inner.ScrollX() <= 32 || outerScroll.Y() != 480 {
					t.Fatalf("fling x=%g outer=%g", inner.ScrollX(), outerScroll.Y())
				}
				return
			}
			tt.Advance(200 * time.Millisecond)
			tt.FingerUp(end)
			tt.FingerDown(end)
			tt.FingerMove(start)
			if inner.ScrollX() != 0 || dragged || outerScroll.Y() != 480 {
				t.Fatalf("reverse x=%g dragged=%v outer=%g", inner.ScrollX(), dragged, outerScroll.Y())
			}
		})
	}
}

// TestTouchNestedScrollAtEdge checks which scroll container follows the finger.
func TestTouchNestedScrollAtEdge(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		kind                 string
		innerY, dragX, dragY float32
		wantOuter, wantInner float32
		wantX                float32
		outerAtTop, refresh  bool
		wantStretch          bool
	}{
		{name: "list at top", kind: "list", dragY: 40, wantOuter: -32},
		{name: "list at bottom", kind: "list", innerY: 200, dragY: -40, wantOuter: 32},
		{name: "list can move", kind: "list", innerY: 100, dragY: 40, wantInner: -32},
		{name: "view at top", kind: "view", dragY: 40, wantOuter: -32},
		{name: "view at bottom", kind: "view", innerY: 200, dragY: -40, wantOuter: 32},
		{name: "view can move", kind: "view", innerY: 100, dragY: -40, wantInner: 32},
		{name: "short list", kind: "short", dragY: 40, wantOuter: -32},
		{name: "horizontal wrapper", kind: "list", dragX: -40, dragY: 15, wantX: 32},
		{name: "both at top", kind: "view", dragY: 40, outerAtTop: true, wantStretch: true},
		{name: "pull to refresh", kind: "list", dragY: 250, refresh: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			refreshing := NewSignal(false)
			var calls int
			var outer, innerList *ListElement[int, int]
			var sideways, inner Element
			targetRow := 2
			if tc.outerAtTop {
				targetRow = 0
			}
			tt := NewTester(func() {
				outer = List(ints(12), self, func(i int, _ ListRow) {
					if i != targetRow {
						return
					}
					sideways = ScrollView().Style(laFlat, style.Overflow(style.ScrollX), style.Height(200)).Children(func() {
						stripe := func(i int) {
							row := Box().Style(style.Width(style.Fill), style.Height(40), style.NoShrink(true))
							if i == 1 {
								row.Style(style.Background(style.RGB(255, 0, 0)))
							}
						}
						if tc.kind == "view" {
							inner = ScrollView().Style(laFlat, style.Overflow(style.Scroll), style.Width(650), style.Height(200), style.AlignSelf(style.Start)).Children(func() {
								for i := range 10 {
									stripe(i)
								}
							})
						} else {
							n := 10
							if tc.kind == "short" {
								n = 2
							}
							innerList = List(ints(n), self, func(i int, _ ListRow) { stripe(i) }).Style(laFlat, style.Overflow(style.Scroll), style.Width(650), style.Height(200), style.AlignSelf(style.Start)).RowStyle(laFlat).RowHeight(40)
							inner = innerList.Element
						}
						if tc.refresh {
							inner.PullToRefresh(refreshing, func() { calls++ })
						}
					})
				}).Style(laFlat, style.Overflow(style.Scroll), style.Height(style.Fill)).RowStyle(laFlat).RowHeight(240)
			}, 390, 400)
			defer tt.Close()
			if !tc.outerAtTop {
				outer.ScrollBy(480)
				tt.Frame()
			}
			if tc.innerY != 0 {
				if innerList != nil {
					innerList.ScrollBy(tc.innerY)
				} else {
					inner.ScrollTo(0, tc.innerY)
				}
				tt.Frame()
			}
			_, outerY, _, _, _ := tt.e.scrollLimits(outer.id)
			_, innerY, _, _, _ := tt.e.scrollLimits(inner.id)
			start, end := Point{190, 100}, Point{190 + tc.dragX, 100 + tc.dragY}
			tt.FingerDown(start)
			tt.FingerMove(end)
			_, gotOuter, _, _, _ := tt.e.scrollLimits(outer.id)
			_, gotInner, _, _, _ := tt.e.scrollLimits(inner.id)
			gotX, _, _, _, _ := tt.e.scrollLimits(sideways.id)
			if gotOuter-outerY != tc.wantOuter || gotInner-innerY != tc.wantInner || gotX != tc.wantX {
				t.Fatalf("scroll delta (outer Y, inner Y, X) = (%v, %v, %v), want (%v, %v, %v)", gotOuter-outerY, gotInner-innerY, gotX, tc.wantOuter, tc.wantInner, tc.wantX)
			}
			if tc.wantStretch {
				f := tt.e.touch.(*fingers)
				if o := f.overOf(inner.id); o != nil && o.over[1] != 0 {
					t.Errorf("inner view stretched by %g at the common edge", o.over[1])
				}
				if o := f.overOf(outer.id); o == nil || o.over[1] >= 0 || stripePixelY(t, tt) <= 40 {
					t.Error("outer list did not stretch at the common edge")
				}
			}
			tt.Advance(200 * time.Millisecond)
			tt.FingerUp(end)
			if tc.refresh && (!refreshing.Peek() || calls != 1) {
				t.Fatalf("pull to refresh: refreshing=%v, calls=%d", refreshing.Peek(), calls)
			}
			if tc.wantStretch {
				tt.Advance(time.Second)
				if got := stripePixelY(t, tt); got != 40 {
					t.Fatalf("stripe after bounce at %d, want 40", got)
				}
			}
		})
	}
}

// TestTouchNestedScrollHandoff checks the unused drag and fling distance at an inner edge.
func TestTouchNestedScrollHandoff(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		list, grow, growRow, fling, shrink bool
		start, dx, dy, inner, outer        float32
	}{
		{name: "view bottom", start: 168, dy: -76, inner: 200, outer: 96},
		{name: "list bottom", list: true, start: 168, dy: -76, inner: 200, outer: 96},
		{name: "view top", start: 23, dy: 76, inner: 0, outer: 15},
		{name: "list top", list: true, start: 23, dy: 76, inner: 0, outer: 15},
		{name: "diagonal", start: 80, dx: -35, dy: -76, inner: 148, outer: 60},
		{name: "view grows before layout", grow: true, start: 185, dy: -50, inner: 250, outer: 60},
		{name: "list appends before layout", list: true, grow: true, start: 185, dy: -50, inner: 250, outer: 60},
		{name: "list row grows before layout", list: true, growRow: true, start: 185, dy: -50, inner: 250, outer: 60},
		{name: "view shrinks to fit", shrink: true, start: 185, dy: -50, inner: 0, outer: 110},
		{name: "list shrinks to fit", list: true, shrink: true, start: 185, dy: -50, inner: 0, outer: 110},
		{name: "view fling", fling: true, start: 165, dy: -28, inner: 200, outer: 61},
		{name: "list fling", list: true, fling: true, start: 165, dy: -28, inner: 200, outer: 61},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			var outer, inner Element
			var list *ListElement[int, int]
			rows, lastRowHeight := NewSignal(10), NewSignal(float32(40))
			tt := NewTester(func() {
				outer = ScrollView().Style(laFlat, style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					Box().Style(style.Height(100), style.NoShrink(true))
					if tc.list {
						list = List(func() []int { return ints(rows.Get()) }, self, func(i int, _ ListRow) {
							row := Box().Style(style.Height(40), style.NoShrink(true))
							if tc.growRow && i == 9 {
								row.Style(style.Height(lastRowHeight))
							}
						}).Style(laFlat, style.Width(style.Fill), style.Height(200), style.NoShrink(true)).RowStyle(laFlat)
						if !tc.growRow {
							list.RowHeight(40)
						}
						inner = list.Element
					} else {
						inner = ScrollView().Style(laFlat, style.Overflow(style.ScrollBoth), style.Width(style.Fill), style.Height(200), style.NoShrink(true)).Children(func() {
							Box().Style(style.AlignSelf(style.Start), style.Width(590), style.Height(func() float32 { return float32(rows.Get() * 40) }), style.NoShrink(true))
						})
					}
					Box().Style(style.Height(600), style.NoShrink(true))
				})
			}, 390, 400)
			defer tt.Close()
			outer.ScrollTo(0, 60)
			if list != nil {
				list.ScrollBy(tc.start)
			} else if tc.dx != 0 {
				inner.ScrollTo(195, tc.start)
			} else {
				inner.ScrollTo(0, tc.start)
			}
			tt.Frame()
			start := Point{180, 170}
			tt.FingerDown(start)
			if tc.grow || tc.growRow || tc.shrink {
				start.Y -= 23
				tt.FingerMove(start)
				switch {
				case tc.grow:
					rows.Set(14)
				case tc.growRow:
					lastRowHeight.Set(170)
				default:
					rows.Set(3)
				}
			}
			if tc.fling {
				tt.Advance(16 * time.Millisecond)
			}
			end := Point{start.X + tc.dx, start.Y + tc.dy}
			tt.FingerMove(end)
			if tc.fling {
				tt.Advance(time.Millisecond)
				tt.FingerUp(Point{end.X, end.Y - 65})
				tt.Advance(32 * time.Millisecond)
			}
			x, y, _, _, _ := tt.e.scrollLimits(inner.id)
			_, out, _, _, _ := tt.e.scrollLimits(outer.id)
			f := tt.e.touch.(*fingers)
			amount := func(id nodeID) (over [2]float32) {
				if o := f.overOf(id); o != nil {
					return o.over
				}
				return
			}
			iOver, oOver := amount(inner.id), amount(outer.id)
			t.Logf("finger (%g,%g): inner (%g,%g), outer %g, stretch inner %v outer %v", tc.dx, tc.dy, x, y, out, iOver, oOver)
			if y != tc.inner || (!tc.fling && out != tc.outer) || (tc.fling && out < tc.outer) || iOver != ([2]float32{}) || oOver != ([2]float32{}) || tc.dx != 0 && x != 195 {
				t.Fatalf("want inner Y %g, outer Y %g (minimum for a fling), and no stretch or cross-axis movement", tc.inner, tc.outer)
			}
		})
	}
}

// TestTouchHorizontalDragAtEdge checks that only a new swipe can take a surrounding drag.
func TestTouchHorizontalDragAtEdge(t *testing.T) {
	for _, tc := range []struct {
		name         string
		x, dx, wantX float32
		drag         bool
		list, hold   bool
	}{
		{name: "left at end", x: 200, dx: -76, wantX: 200, drag: true},
		{name: "right at start", dx: 76, drag: true},
		{name: "left reaches end", x: 190, dx: -76, wantX: 200},
		{name: "right reaches start", x: 10, dx: 76},
		{name: "left after hold scrolls code", dx: -76, wantX: 68, hold: true},
		{name: "left after hold scrolls list", dx: -76, wantX: 68, list: true, hold: true},
		{name: "left at end after hold drags sidebar", x: 200, dx: -76, wantX: 200, drag: true, hold: true},
		{name: "right at start after hold drags sidebar", dx: 76, drag: true, hold: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			var scroller Element
			var dragged bool
			tt := NewTester(func() {
				Box().Style(style.Width(style.Fill), style.Height(style.Fill)).DragAxis(style.Horizontal).OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerMove {
						dragged = true
					}
				}).Children(func() {
					if tc.list {
						scroller = List(ints(12), self, func(int, ListRow) {
							Box().Style(style.Width(590), style.Height(40))
						}).Style(laFlat, style.Width(style.Fill), style.Height(style.Fill)).RowStyle(laFlat).RowHeight(40).RowWidth(590).Element
						return
					}
					scroller = ScrollView().Style(laFlat, style.Overflow(style.ScrollX), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						Box().Style(style.AlignSelf(style.Start), style.Width(590), style.Height(250), style.NoShrink(true))
					})
				})
			}, 390, 300)
			defer tt.Close()
			scroller.ScrollTo(tc.x, 0)
			tt.Frame()
			tt.FingerDown(Point{190, 150})
			if tc.hold {
				tt.Advance(140 * time.Millisecond)
			}
			tt.FingerMove(Point{190 + tc.dx/2, 150})
			tt.FingerMove(Point{190 + tc.dx, 150})
			x, _, _, _, _ := tt.e.scrollLimits(scroller.id)
			if tc.list {
				offset, _, _ := tt.e.ext[scroller.id].scroll.virt.(sideBar).barX()
				x = float32(offset)
			}
			if x != tc.wantX || dragged != tc.drag {
				t.Fatalf("finger %g: inner X %g, dragged ancestor %v; want %g, %v", tc.dx, x, dragged, tc.wantX, tc.drag)
			}
		})
	}
}

// Past the end the content follows the finger less and less far, and
// springs back as it lifts.
func TestTouchOverscrolls(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	var sv, row Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			row = Box().Style(tall).OnClick(func() {})
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 110}) // 50 past the top
	y, over := scrollOf(tt, sv)
	if y != 0 {
		t.Fatalf("scrolled to %v", y)
	}
	if over >= 0 || over <= -50 {
		t.Fatalf("pulled 50 past the top: shows %v", over)
	}
	if r := row.Bounds(); r.Y != -over {
		t.Errorf("the content shows at %v, overscrolled %v", r.Y, over)
	}
	// What the finger pulls hits where it shows.
	if id := tt.e.hit(Point{100, 5}); id == row.id {
		t.Errorf("above the pulled content: hit the row")
	}
	pulled := over
	tt.Advance(200 * time.Millisecond) // a finger at rest throws nothing
	tt.FingerUp(Point{100, 110})
	tt.Advance(100 * time.Millisecond)
	if _, o := scrollOf(tt, sv); o <= pulled {
		t.Errorf("as it lifts, it should spring back: %v from %v", o, pulled)
	}
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, o := scrollOf(tt, sv); o != 0 || tt.FingersMoving() {
		t.Errorf("after the spring, it shows at %v, moving %v", o, tt.FingersMoving())
	}
	// Without overscroll it stops at the end.
	overscrollKind = overscrollNone
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.FingerMove(Point{100, 110})
	if _, o := scrollOf(tt, sv); o != 0 {
		t.Errorf("without overscroll it shows at %v", o)
	}
	tt.FingerUp(Point{100, 110})
}

// A short inner view leaves the drag to its parent unless it can bounce.
func TestAlwaysBounce(t *testing.T) {
	for _, tc := range []struct {
		name         string
		kind         overscroll
		list, always bool
	}{
		{"default", overscrollBounce, false, false},
		{"scroll view", overscrollBounce, false, true},
		{"virtual list", overscrollStretch, true, true},
		{"no overscroll", overscrollNone, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, tc.kind)
			var child Element
			parent := NewScrollState()
			tt := NewTester(func() {
				ScrollView().TrackScroll(parent).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					if tc.list {
						child = List([]int{1}, func(i int) int { return i }, func(i int, _ ListRow) { Textf("item %d", i) }).Element
					} else {
						child = ScrollView().Children(func() { Box().Style(style.Height(50)) })
					}
					child.Style(style.Width(style.Fill), style.Height(160), style.NoShrink(true))
					if tc.always {
						child.AlwaysBounce()
					}
					Box().Style(tall)
				})
			}, 200, 200)
			defer tt.Close()
			tt.FingerDown(Point{100, 120})
			tt.FingerMove(Point{100, 100})
			tt.FingerMove(Point{100, 20})
			over := func() float32 {
				if o := tt.e.touch.(*fingers).overOf(child.id); o != nil {
					return o.over[1]
				}
				return 0
			}
			want := tc.always && tc.kind != overscrollNone
			if (over() > 0) != want || (parent.Y() > 0) == want {
				t.Errorf("child overscroll %v, parent scrolled %v, want child to bounce %v", over(), parent.Y(), want)
			}
			tt.FingerUp(Point{100, 20})
			tt.Advance(2 * time.Second)
			if got := over(); got != 0 {
				t.Errorf("after release, child still overscrolled by %v", got)
			}
			// Pulling past the top bounces in the opposite direction too,
			// while a downward drag at rest still yields to an enclosing sheet.
			if want {
				if tt.SurfaceScrollsAt(Point{100, 80}, 20) {
					t.Errorf("downward drag at top should yield to an enclosing sheet")
				}
				if !tt.SurfaceScrollsAt(Point{100, 80}, -20) {
					t.Errorf("upward drag should claim vertical drag to bounce")
				}
				tt.FingerDown(Point{100, 40})
				tt.FingerMove(Point{100, 60})
				tt.FingerMove(Point{100, 140})
				if got := over(); got >= 0 {
					t.Errorf("pulled past top: child overscroll %v, want < 0", got)
				}
				tt.FingerUp(Point{100, 140})
				tt.Advance(2 * time.Second)
				if got := over(); got != 0 {
					t.Errorf("after top release, child still overscrolled by %v", got)
				}
			}
		})
	}
}

type stubPlacer struct{}

func (stubPlacer) ContentSize() (float32, float32) { return 50, 50 }
func (stubPlacer) Place(w, h float32)              {}

// AlwaysBounce applies to horizontal scroll containers and ignores non-scroll
// Placer boxes without panicking.
func TestAlwaysBounceHorizontalAndPlacer(t *testing.T) {
	t.Run("horizontal", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		var child Element
		parent := NewScrollState()
		tt := NewTester(func() {
			Box().TrackScroll(parent).Style(style.Overflow(style.ScrollX), style.Direction(style.Horizontal), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				child = Box().Style(style.Overflow(style.ScrollX), style.Direction(style.Horizontal), style.Width(160), style.Height(style.Fill), style.NoShrink(true)).AlwaysBounce().Children(func() {
					Box().Style(style.Width(50), style.Height(style.Fill), style.NoShrink(true))
				})
				Box().Style(style.Width(1000), style.Height(style.Fill), style.NoShrink(true))
			})
		}, 200, 200)
		defer tt.Close()
		overX := func() float32 {
			if o := tt.e.touch.(*fingers).overOf(child.id); o != nil {
				return o.over[0]
			}
			return 0
		}
		tt.FingerDown(Point{120, 100})
		tt.FingerMove(Point{100, 100})
		tt.FingerMove(Point{20, 100})
		if overX() <= 0 || parent.X() != 0 {
			t.Errorf("horizontal bounce: child overX %v, parent X %v", overX(), parent.X())
		}
		tt.FingerUp(Point{20, 100})
		tt.Advance(2 * time.Second)
		if got := overX(); got != 0 {
			t.Errorf("after release, horizontal child still overscrolled by %v", got)
		}
	})
	t.Run("placer", func(t *testing.T) {
		withOverscroll(t, overscrollBounce)
		parent := NewScrollState()
		tt := NewTester(func() {
			ScrollView().TrackScroll(parent).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Placer(stubPlacer{}).Style(style.Width(style.Fill), style.Height(160), style.NoShrink(true)).AlwaysBounce()
				Box().Style(tall)
			})
		}, 200, 200)
		defer tt.Close()
		tt.FingerDown(Point{100, 120})
		tt.FingerMove(Point{100, 100})
		tt.FingerMove(Point{100, 20})
		tt.FingerUp(Point{100, 20})
		if parent.Y() <= 0 {
			t.Errorf("non-scroll Placer with AlwaysBounce should leave drag to parent, parent Y=%v", parent.Y())
		}
	})
}

// A virtual list pans, flings and overscrolls as a scroll view does.
func TestTouchPansList(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	items := make([]int, 200)
	for i := range items {
		items[i] = i
	}
	var l Element
	tt := NewTester(func() {
		l = List(items, func(i int) int { return i }, func(i int, _ ListRow) {
			Textf("item %d", i)
		}).Element.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	off := func() float64 { o, _, _ := tt.e.x(l.id).scroll.virt.bar(); return o }
	// Past the top.
	tt.FingerDown(Point{100, 10})
	tt.FingerMove(Point{100, 20})
	tt.FingerMove(Point{100, 190})
	if o, over := off(), tt.e.x(l.id).scroll.overY; o != 0 || over >= 0 {
		t.Errorf("pulled past the top: at %v, over %v", o, over)
	}
	tt.FingerUp(Point{100, 190})
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if over := tt.e.x(l.id).scroll.overY; over != 0 {
		t.Errorf("after the spring: over %v", over)
	}
	// Down, and on.
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if o := off(); o != 42 {
		t.Errorf("dragged 42 up: at %v", o)
	}
	tt.FingerUp(Point{100, 100})
	for range 400 {
		tt.Advance(16 * time.Millisecond)
	}
	if o := off(); o <= 40 || tt.FingersMoving() {
		t.Errorf("after the fling: at %v, moving %v", o, tt.FingersMoving())
	}
}

// A finger held still inside a disabled ancestor long-presses
// nothing: not inside it, and not through it to one around it.
func TestTouchLongPressDisabledAncestor(t *testing.T) {
	long := 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnLongPress(func() { long++ }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).OnLongPress(func() { long++ })
			})
		})
	}, 300, 300)
	tt.FingerDown(Point{50, 50})
	tt.Advance(time.Second)
	if long != 0 {
		t.Errorf("long presses inside a disabled ancestor: %d", long)
	}
	tt.FingerUp(Point{50, 50})
}

// A finger held still long-presses, which clicks nothing; moved first, it
// does not.
func TestTouchLongPress(t *testing.T) {
	long, clicks := 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { clicks++ }).OnLongPress(func() { long++ })
	}, 200, 200)
	tt.FingerDown(Point{50, 50})
	tt.Advance(400 * time.Millisecond)
	if long != 0 {
		t.Fatal("too soon")
	}
	tt.Advance(200 * time.Millisecond)
	if long != 1 {
		t.Fatalf("long presses: %d", long)
	}
	tt.FingerUp(Point{50, 50})
	if clicks != 0 {
		t.Errorf("a long press clicked %d times", clicks)
	}
	// A tap clicks, and long-presses nothing.
	tt.Advance(time.Second)
	tt.FingerDown(Point{50, 50})
	tt.Advance(50 * time.Millisecond)
	tt.FingerUp(Point{50, 50})
	tt.Advance(time.Second)
	if long != 1 || clicks != 1 {
		t.Errorf("a tap: %d long, %d clicks", long, clicks)
	}
	// A finger that moves long-presses nothing.
	tt.FingerDown(Point{50, 50})
	tt.FingerMove(Point{50, 90})
	tt.Advance(time.Second)
	tt.FingerUp(Point{50, 90})
	if long != 1 {
		t.Errorf("a moving finger long-pressed: %d", long)
	}
}

// What follows the pointer across, as a slider, in a list takes what goes
// across, and leaves what goes down to the list.
func TestTouchDragAcrossInScroll(t *testing.T) {
	var sv Element
	var moves []float32
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true)).OnPointer(func(ev PointerEvent) {
				if ev.Kind == PointerMove {
					moves = append(moves, ev.X)
				}
			})
			Box().Style(tall)
		})
	}, 200, 200)
	// Down: the list.
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{101, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{101, 20})
	if y, _ := scrollOf(tt, sv); len(moves) != 0 || y != 22 {
		t.Errorf("down: moves %v, scrolled %v", moves, y)
	}
	tt.FingerUp(Point{101, 20})
	tt.Advance(5 * time.Second)
	tt.e.x(sv.id).scrollOf().scrollY = 0
	tt.e.mark(sv.id, dirtyPaint)
	tt.Frame()
	// Across: the row.
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{70, 51})
	tt.FingerMove(Point{40, 51})
	if y, _ := scrollOf(tt, sv); len(moves) == 0 || moves[len(moves)-1] != 40 || y != 0 {
		t.Errorf("across: moves %v, scrolled %v", moves, y)
	}
	tt.FingerUp(Point{40, 51})
}

// A pressed slider still follows an across drag, even after a pause.
func TestTouchSliderAfterHold(t *testing.T) {
	for _, hold := range []time.Duration{0, 140 * time.Millisecond} {
		t.Run(hold.String(), func(t *testing.T) {
			value := NewSignal(0.0)
			tt := NewTester(func() {
				ScrollView().Style(style.Height(200)).Children(func() {
					SliderBase(value, 0, 100).Style(style.Width(200), style.Height(80))
					Box().Style(tall)
				})
			}, 200, 200)
			defer tt.Close()
			tt.FingerDown(Point{50, 40})
			if hold != 0 {
				tt.Advance(hold)
			}
			tt.FingerMove(Point{150, 40})
			tt.FingerUp(Point{150, 40})
			if value.Peek() != 75 {
				t.Fatalf("slider value %v, want 75", value.Peek())
			}
		})
	}
}

// Pulling a container past its top by enough refreshes it.
func TestPullToRefresh(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	refreshing := NewSignal(false)
	fired := 0
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(func() {
			Box().Style(style.Height(50), style.NoShrink(true))
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60}) // not far enough
	tt.FingerUp(Point{100, 60})
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if fired != 0 || refreshing.Peek() {
		t.Fatalf("a short pull fired %d times", fired)
	}
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 190})
	tt.FingerUp(Point{100, 190})
	if fired != 1 || !refreshing.Peek() {
		t.Fatalf("a long pull: fired %d, refreshing %v", fired, refreshing.Peek())
	}
	// It rests with the indicator showing until the app is done.
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, over := scrollOf(tt, sv); over != -refreshPull {
		t.Fatalf("while refreshing: over %v", over)
	}
	refreshing.Set(false)
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if _, over := scrollOf(tt, sv); over != 0 || tt.FingersMoving() {
		t.Errorf("after refreshing: over %v, moving %v", over, tt.FingersMoving())
	}
}

// TestPullToRefreshIndicator checks that a custom indicator receives the
// native positions and progress, and can be replaced by the default.
func TestPullToRefreshIndicator(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind overscroll
	}{{"Android", overscrollStretch}, {"iOS", overscrollBounce}} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, tc.kind)
			refreshing := NewSignal(false)
			var list *ListElement[int, int]
			var center Point
			var progress float32
			var held bool
			var paints, loads int
			ink := style.RGB(255, 30, 90)
			tt := NewTester(func() {
				list = List(ints(10), self, func(int, ListRow) { Box().Style(style.Height(40)) }).Style(style.Height(style.Fill), style.PaddingTop(16)).RowHeight(40)
				list.PullToRefresh(refreshing, func() { loads++ }).PullToRefreshIndicator(func(p *Painter, at Point, amount float32, running bool) {
					center, progress, held = at, amount, running
					paints++
					p.Fill(Rect{at.X - 3, at.Y - 3, 6, 6}, ink, 0)
				})
			}, 200, 200)
			defer tt.Close()
			from, to := Point{100, 20}, Point{100, 192}
			tt.FingerDown(from)
			tt.FingerMove(to)
			if progress <= 0 || held || loads != 0 {
				t.Fatalf("during pull: progress=%g held=%t loads=%d", progress, held, loads)
			}
			tt.FingerUp(to)
			for range 75 {
				tt.Frame()
			}
			if !held || progress != 1 || loads != 1 || center != (Point{100, 46}) {
				t.Fatalf("refresh: progress=%g held=%t loads=%d center=%v", progress, held, loads, center)
			}
			pixel := func() color.RGBA { return tt.Image().RGBAAt(int(center.X), int(center.Y)) }
			if pixel() != (color.RGBA{255, 30, 90, 255}) {
				t.Fatal("custom indicator did not paint at its center", pixel())
			}
			list.PullToRefreshIndicator(nil)
			before := paints
			tt.Frame()
			if paints != before || pixel() == (color.RGBA{255, 30, 90, 255}) || !refreshing.Peek() {
				t.Fatal("default indicator was not restored in place")
			}
			refreshing.Set(false)
			for range 75 {
				tt.Frame()
			}
			if tt.FingersMoving() || loads != 1 {
				t.Fatal("refresh did not finish", loads)
			}
		})
	}
}

// 虚拟列表跨过页首后跟手拉开刷新指示器；每次拉动至多在松手时触发一次。
func TestTouchListPullToRefresh(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind overscroll
	}{
		{"Android", overscrollStretch},
		{"iOS", overscrollBounce},
		{"Linux", overscrollNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, tc.kind)
			enabled, refreshing := NewSignal(true), NewSignal(false)
			fired := 0
			var list *ListElement[int, int]
			const padding = 16
			tt := NewTester(func() {
				list = List(ints(40), self, func(i int, _ ListRow) {
					if i == 0 {
						Box().Style(style.Width(style.Fill), style.Height(40), style.Background(style.RGB(255, 0, 0)))
					}
				}).Style(laFlat, style.Height(style.Fill), style.Padding(padding, 0, 0)).RowStyle(laFlat).RowHeight(40)
				list.Element.PullToRefresh(refreshing, func() { fired++ }, enabled.Get).PullToRefreshIndicator(func(p *Painter, at Point, _ float32, _ bool) {
					p.Line(at.X-6, at.Y, at.X+6, at.Y, 2, style.RGB(0, 0, 255))
				})
			}, 200, 400)
			defer tt.Close()
			checkRefresh := func(wantCalls int, wantLoading bool) {
				t.Helper()
				if fired != wantCalls || refreshing.Peek() != wantLoading {
					t.Fatalf("refresh called %d times, loading %v; want %d, %v", fired, refreshing.Peek(), wantCalls, wantLoading)
				}
			}
			indicator := func(inGap bool) {
				t.Helper()
				img := tt.Image()
				top := stripePixelY(t, tt)
				for y := padding; y < top; y++ {
					for x := 89; x <= 111; x++ {
						if img.RGBAAt(x, y) != img.RGBAAt(60, y) {
							if !inGap {
								t.Fatal("refresh indicator showed while disabled")
							}
							return
						}
					}
				}
				if inGap {
					t.Fatalf("no refresh indicator between padding and the first row at %d", top)
				}
			}
			settled := func(wantTop int) {
				t.Helper()
				tt.Advance(2 * time.Second)
				if y := stripePixelY(t, tt); y != wantTop {
					t.Fatalf("first row settled at %d, want %d", y, wantTop)
				}
			}
			begin, end := Point{100, 20}, Point{100, 320}
			pull := func() {
				tt.FingerDown(begin)
				tt.FingerMove(end)
			}

			list.ScrollBy(40)
			tt.Frame()
			tt.FingerDown(begin)
			tt.FingerMove(Point{100, 100}) // 跨过顶部的同一步已有可见位移。
			first := stripePixelY(t, tt)
			tt.FingerMove(Point{100, 170})
			second := stripePixelY(t, tt)
			tt.FingerMove(Point{100, 240})
			third := stripePixelY(t, tt)
			if first <= padding || third <= second || second <= first || third-second >= second-first || second-first >= 70 {
				t.Fatalf("first row did not follow with increasing resistance: %d, %d, %d", first, second, third)
			}
			indicator(true)
			checkRefresh(0, false)
			tt.FingerUp(Point{100, 240})
			checkRefresh(1, true)
			settled(padding + 60)
			indicator(true)

			// 加载在第二次下拉中完成，松手只收起留白，不发起刷新。
			pull()
			refreshing.Set(false)
			tt.Frame()
			if y := stripePixelY(t, tt); y <= padding+60 {
				t.Fatalf("the refresh gap collapsed while the finger was down: %d", y)
			}
			tt.FingerUp(end)
			settled(padding)
			checkRefresh(1, false)

			pull()
			indicator(true)
			tt.FingerCancel()
			settled(padding)
			checkRefresh(1, false)

			enabled.Set(false)
			tt.Frame()
			pull()
			indicator(false)
			tt.FingerUp(end)
			settled(padding)
			checkRefresh(1, false)

			enabled.Set(true)
			tt.Frame()
			pull()
			checkRefresh(1, false)
			tt.FingerUp(end)
			tt.FingerUp(end)
			checkRefresh(2, true)
			refreshing.Set(false)
			settled(padding)
		})
	}
}

// TestTouchListRefreshGap checks the first row as a finger pulls or takes back the gap.
func TestTouchListRefreshGap(t *testing.T) {
	for _, scenario := range []string{"disabled while pulling", "pull while loading", "reverse while loading"} {
		t.Run(scenario, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			enabled, refreshing := NewSignal(true), NewSignal(false)
			calls := 0
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(ints(40), self, func(i int, _ ListRow) {
					if i == 0 {
						Box().Style(style.Width(style.Fill), style.Height(40), style.Background(style.RGB(255, 0, 0)))
					}
				}).Style(laFlat, style.Height(style.Fill), style.Padding(16, 0, 0)).RowStyle(laFlat).RowHeight(40)
				list.Element.PullToRefresh(refreshing, func() { calls++ }, enabled.Get).PullToRefreshIndicator(func(*Painter, Point, float32, bool) {})
			}, 200, 400)
			defer tt.Close()
			start, pulled := Point{100, 20}, Point{100, 280}
			tt.FingerDown(start)
			tt.FingerMove(pulled)
			if scenario == "disabled while pulling" {
				before := stripePixelY(t, tt)
				enabled.Set(false)
				tt.Frame()
				more := Point{100, 324}
				tt.FingerMove(more)
				if after := stripePixelY(t, tt); after <= before || after >= before+44 {
					t.Fatalf("disabling the refresh changed the drag: %d → %d", before, after)
				}
				tt.Advance(200 * time.Millisecond)
				tt.FingerUp(more)
				tt.Advance(time.Second)
				if y := stripePixelY(t, tt); y != 16 || calls != 0 {
					t.Fatalf("after release: first row %d, calls %d", y, calls)
				}
				return
			}

			tt.FingerUp(pulled)
			tt.Advance(time.Second)
			before := stripePixelY(t, tt)
			if before != 76 || calls != 1 || !refreshing.Peek() {
				t.Fatalf("loading: first row %d, calls %d, refreshing %v", before, calls, refreshing.Peek())
			}
			tt.FingerDown(Point{100, 160})
			more := Point{100, 180}
			tt.FingerMove(more)
			if after := stripePixelY(t, tt); after <= before || after >= before+20 {
				t.Fatalf("the second pull jumped: %d → %d", before, after)
			}
			if scenario == "pull while loading" {
				tt.FingerUp(more)
				tt.Advance(time.Second)
				if y := stripePixelY(t, tt); y != before || calls != 1 {
					t.Fatalf("second release: first row %d, calls %d", y, calls)
				}
				return
			}

			up := Point{100, 10}
			tt.FingerMove(up)
			off, _, _ := list.v.bar()
			if off <= 0 {
				t.Fatalf("upward drag did not leave the top: offset %v", off)
			}
			before = stripePixelY(t, tt)
			tt.Advance(200 * time.Millisecond)
			tt.FingerUp(up)
			tt.Advance(time.Second)
			if y := stripePixelY(t, tt); y != before || calls != 1 {
				t.Fatalf("release reopened the refresh gap away from the top: %d → %d, calls %d", before, y, calls)
			}
		})
	}
}

// A finger the system takes away clicks nothing and throws nothing, and
// what it pulled springs back.
func TestTouchCancel(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	clicks := 0
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(tall).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 100})
	tt.Advance(pressDelay * 2)
	tt.FingerCancel()
	if clicks != 0 {
		t.Errorf("a canceled press clicked")
	}
	tt.FingerDown(Point{100, 50})
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 150})
	tt.FingerCancel()
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, over := scrollOf(tt, sv); y != 0 || over != 0 || clicks != 0 {
		t.Errorf("after a canceled pull: at %v, over %v, %d clicks", y, over, clicks)
	}
}

// A finger lifting leaves nothing hovered.
func TestTouchLeavesNoHover(t *testing.T) {
	var b Element
	tt := NewTester(func() {
		b = Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Hover(style.Background(style.Palette.Accent))).OnClick(func() {})
	}, 200, 200)
	tt.FingerDown(Point{50, 50})
	tt.FingerUp(Point{50, 50})
	if tt.e.n(b.id).state&stateHover != 0 {
		t.Errorf("hovered after the finger lifted")
	}
}

// A finger that scrolls hovers nothing: not what it went down on, nor the
// rows that come there. It may have pressed nothing, quicker than the
// press delay or on what takes no press.
func TestScrollingFingerHoversNothing(t *testing.T) {
	for _, held := range []time.Duration{0, time.Second} {
		hovered := map[int]bool{}
		tt := NewTester(func() {
			ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				for i := range 40 {
					Box().Style(style.Height(60), style.NoShrink(true)).OnHover(func(on bool) {
						if on {
							hovered[i] = true
						} else {
							delete(hovered, i)
						}
					})
				}
			})
		}, 300, 600)
		tt.FingerDown(Point{150, 330})
		tt.Advance(held)
		if len(hovered) != 0 {
			t.Fatalf("held for %v: hovers %v", held, hovered)
		}
		for y := float32(300); y >= 40; y -= 10 {
			tt.FingerMove(Point{150, y})
			tt.Frame()
			if len(hovered) > 0 {
				t.Fatalf("held for %v, then scrolled by %v: hovers %v", held, 330-y, hovered)
			}
		}
		tt.FingerUp(Point{150, 40})
		if len(hovered) != 0 {
			t.Errorf("hovered after scrolling: %v", hovered)
		}
	}
}

// Nor does a finger that goes back from the edge, where the app does so
// itself, without a Router moving the page.
func TestEdgeSwipeHoversNothing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	hovered := false
	tt := NewTester(func() {
		Shortcut(0, KeyBack, func() {})
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(1000), style.NoShrink(true)).OnHover(func(on bool) { hovered = on })
		})
	}, 300, 600)
	tt.FingerDown(Point{5, 300})
	if hovered {
		t.Fatal("a finger down hovered the page")
	}
	tt.FingerMove(Point{60, 300})
	tt.Frame()
	if hovered {
		t.Error("swiping back, the page is hovered")
	}
	tt.FingerUp(Point{60, 300})
	if hovered {
		t.Error("after swiping back, the page is hovered")
	}
}

// A finger near a small button, on nothing, takes it.
func TestTouchReach(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(50)).Children(func() {
			Box().Style(style.Width(20), style.Height(20)).OnClick(func() { clicks++ })
		})
	}, 200, 200)
	tt.FingerDown(Point{45, 60})
	tt.FingerUp(Point{45, 60})
	if clicks != 1 {
		t.Errorf("a finger 5 DIPs off: %d clicks", clicks)
	}
	tt.FingerDown(Point{20, 20})
	tt.FingerUp(Point{20, 20})
	if clicks != 1 {
		t.Errorf("a finger far off: %d clicks", clicks)
	}
}

// iOS's swipe from the left edge goes back, as its status bar's tap
// scrolls to the top.
func TestTouchEdgeSwipeBack(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	r := NewRouter("/")
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/") {
				Text("home")
			} else {
				Text("next")
			}
		})
	}, 200, 200)
	r.Push("/next")
	tt.Frame()
	tt.FingerDown(Point{5, 100})
	tt.FingerMove(Point{20, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{60, 100})
	tt.Advance(200 * time.Millisecond)
	tt.FingerUp(Point{60, 100})
	if r.Path() != "/next" {
		t.Errorf("a short, slow swipe went back to %v", r.Path())
	}
	tt.FingerDown(Point{5, 100})
	tt.FingerMove(Point{20, 100})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{150, 100})
	tt.FingerUp(Point{150, 100})
	if r.Path() != "/" {
		t.Errorf("a long swipe: at %v", r.Path())
	}
}

func TestScrollToTop(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { Box().Style(tall) })
	}, 200, 200)
	tt.e.enableTouch()
	tt.Scroll(Point{100, 100}, 0, 500)
	if y, _ := scrollOf(tt, sv); y != 500 {
		t.Fatalf("scrolled to %v", y)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.SurfaceScrollToTop})
	for range 200 {
		tt.Advance(16 * time.Millisecond)
	}
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("after a tap on the status bar: at %v", y)
	}
}

// stripeApp is a scroll view of a red stripe 100 down its content, 10
// tall, over more.
func stripeApp(refreshing *Signal[bool]) (func(), *Element, *Element) {
	sv, stripe := new(Element), new(Element)
	return func() {
		*sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Height(100), style.NoShrink(true))
			*stripe = Box().Style(style.Height(10), style.NoShrink(true), style.Background(style.RGB(255, 0, 0)))
			Box().Style(style.Height(400), style.NoShrink(true))
		})
		if refreshing != nil {
			sv.PullToRefresh(refreshing, func() {})
		}
	}, sv, stripe
}

func red(c color.RGBA) bool { return c.R > 200 && c.G < 60 && c.B < 60 }

// On Android, content pulled past its end stretches where it is, from
// its other end, rather than moving: it lays out and takes the pointer
// where it was.
func TestTouchStretches(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	app, sv, stripe := stripeApp(nil)
	tt := NewTester(app, 200, 200)
	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 160})
	tt.Frame()
	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || o.over[1] >= 0 {
		t.Fatalf("pulled past the top, it shows %+v", o)
	}
	if _, over := scrollOf(tt, *sv); over != 0 {
		t.Errorf("the content moved by %v", over)
	}
	if r := stripe.Bounds(); r.Y != 100 {
		t.Errorf("the stripe lays out at %v", r.Y)
	}
	sy := 1 - o.over[1]/200*stretchShare
	img := tt.Image()
	if top := 100 * sy; !red(img.RGBAAt(100, int(top+5))) || red(img.RGBAAt(100, int(top-3))) {
		t.Errorf("stretched by %v, the stripe does not start at %v", sy, top)
	}
	tt.FingerUp(Point{100, 160})
	for range 100 {
		tt.Advance(16 * time.Millisecond)
	}
	if !red(tt.Image().RGBAAt(100, 101)) {
		t.Error("back at rest, the stripe does not show at 100")
	}
}

// On Android, a pull to refresh's indicator comes down over the content,
// which does not move.
func TestPullToRefreshOverContent(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	refreshing := NewSignal(false)
	app, sv, _ := stripeApp(refreshing)
	tt := NewTester(app, 200, 200)
	tt.FingerDown(Point{100, 20})
	tt.FingerMove(Point{100, 30})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 190})
	tt.Frame()
	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || -o.over[1] < swipeRefreshPull {
		t.Fatalf("pulled, it shows %+v", o)
	}
	img := tt.Image()
	if !red(img.RGBAAt(100, 105)) || !red(img.RGBAAt(5, 105)) {
		t.Error("the content moved as the finger pulled")
	}
	cy := int(swipeTop(-o.over[1]) + swipeDisc/2)
	if img.RGBAAt(100, cy) == img.RGBAAt(5, cy) {
		t.Errorf("no indicator at %v", cy)
	}
	tt.FingerUp(Point{100, 190})
	if !refreshing.Peek() {
		t.Error("the pull did not refresh")
	}
}

func BenchmarkNearestPressable(b *testing.B) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Width(30), style.Height(30)).OnClick(func() {})
		})
	}, 200, 200)
	tt.FingerDown(Point{150, 150})
	tt.FingerUp(Point{150, 150})
	f := tt.e.touch.(*fingers)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = f.nearestPressable(150, 150)
	}
}

// A virtual list hears finger distances, not the previous wheel gesture.
func TestTouchListOnScroll(t *testing.T) {
	for _, tc := range []struct {
		name  string
		wheel bool
	}{{"touch", false}, {"wheel-then-touch", true}} {
		t.Run(tc.name, func(t *testing.T) {
			items := make([]int, 200)
			for i := range items {
				items[i] = i
			}
			var got []ScrollEvent
			tt := NewTester(func() {
				l := List(items, func(i int) int { return i }, func(i int, _ ListRow) { Textf("item %d", i) })
				l.Element.Style(style.Width(style.Fill), style.Height(style.Fill)).OnScroll(func(ev ScrollEvent) bool { got = append(got, ev); return l.ScrollBy(ev.DY) })
			}, 200, 200)
			if tc.wheel {
				wheel := ScrollEvent{X: 80, Y: 60, DX: 3, DY: 12, Precise: true, Momentum: true, Phase: ScrollBegan, Mods: Ctrl}
				tt.SendScroll(Point{wheel.X, wheel.Y}, wheel)
				if len(got) != 1 || got[0] != wheel {
					t.Fatalf("wheel: %+v, want %+v", got, wheel)
				}
				got = nil
			}
			tt.FingerDown(Point{100, 150})
			move := func(y float64) {
				tt.send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 100, Y: y, Touch: true, Pointer: platform.PointerTouch, Mods: platform.Modifiers(Shift)})
			}
			move(140)
			tt.Advance(16 * time.Millisecond)
			move(100)
			// Windows reports the held modifier on lift but omits it on leave.
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: 100, Y: 100, Touch: true, Pointer: platform.PointerTouch, Mods: platform.ModShift})
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerLeave, Touch: true})
			tt.Advance(16 * time.Millisecond)
			if len(got) < 2 || got[0] != (ScrollEvent{X: 100, Y: 150, DY: 2, Precise: true, Mods: Shift}) || got[1] != (ScrollEvent{X: 100, Y: 150, DY: 40, Precise: true, Mods: Shift}) {
				t.Fatalf("drag: %+v, want DY=2 then DY=40", got)
			}
			if len(got) < 3 || !got[2].Momentum || got[2].Mods != Shift {
				t.Fatalf("inertia after pointer leave lost Shift: %+v", got)
			}
		})
	}
}

func TestTouchDoesNotHover(t *testing.T) {
	for _, tc := range []struct {
		name                string
		mouse, drag, cancel bool
	}{{"tap", false, false, false}, {"drag", false, true, false}, {"cancel", false, true, true}, {"mouse-then-touch", true, false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			var b Element
			var entered int
			tt := NewTester(func() {
				b = Box().Style(style.Width(100), style.Height(100), style.Hover(style.Background(style.Palette.Accent))).OnHover(func(in bool) {
					if in {
						entered++
					}
				}).OnClick(func() {})
			}, 200, 200)
			defer tt.Close()
			p := Point{40, 40}
			hover := func(want bool, n int) {
				t.Helper()
				if got := tt.e.n(b.id).state&stateHover != 0; got != want || entered != n {
					t.Fatalf("hover %v, enters %d; want %v, %d", got, entered, want, n)
				}
			}
			if tc.mouse {
				tt.MoveTo(p)
				hover(true, 1)
				entered = 0
			}
			tt.FingerDown(p)
			hover(false, 0)
			if tc.drag {
				p = Point{70, 60}
				tt.FingerMove(p)
				hover(false, 0)
			}
			if tc.cancel {
				tt.FingerCancel()
			} else {
				tt.FingerUp(p)
			}
			tt.Advance(time.Second)
			hover(false, 0)
			tt.MoveTo(Point{55, 55})
			hover(true, 1)
			tt.MoveTo(Point{150, 150})
			hover(false, 1)
		})
	}
}

func TestTouchPanThreshold(t *testing.T) {
	for _, kind := range []string{"scroll", "list"} {
		t.Run(kind, func(t *testing.T) {
			var el Element
			var l *ListElement[int, int]
			tt := NewTester(func() {
				if kind == "list" {
					l = List(ints(50), self, func(int, ListRow) { Box().Style(style.Height(40)) }).Style(laFlat, style.Height(400)).RowStyle(laFlat)
					el = l.Element
				} else {
					el = ScrollView().Style(style.Width(style.Fill), style.Height(400)).Children(func() { Box().Style(style.Height(2000), style.NoShrink(true)) })
				}
			}, 300, 400)
			defer tt.Close()
			if l != nil {
				l.ScrollBy(200)
			} else {
				el.ScrollTo(0, 200)
			}
			tt.Frame()
			tt.FingerDown(Point{120, 100})
			for _, step := range []struct{ y, want float32 }{{104, 200}, {125, 183}, {146, 162}, {167, 141}} {
				tt.FingerMove(Point{120, step.y})
				got, _ := scrollOf(tt, el)
				if l != nil {
					off, _, _ := tt.e.x(el.id).scroll.virt.bar()
					got = float32(off)
				}
				if got != step.want {
					t.Fatalf("y=%v: got %v want %v", step.y, got, step.want)
				}
			}
			tt.FingerCancel()
		})
	}
}

// 红色条带实际显示的位置包含 Android 边缘拉伸，不等同于布局坐标。
func stripePixelY(t *testing.T, tt *Tester) int {
	t.Helper()
	im := tt.Image()
	for y := 0; y < im.Bounds().Dy(); y++ {
		if red(im.RGBAAt(60, y)) {
			return y
		}
	}
	t.Fatal("stripe not visible")
	return -1
}

func TestFlingBottomPixels(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, kind := range []string{"scroll", "list"} {
		t.Run(kind, func(t *testing.T) {
			var el Element
			var list *ListElement[int, int]
			row := func(i int) {
				b := Box().Style(style.Height(40), style.Width(style.Fill), style.NoShrink(true))
				if i == 42 {
					b.Style(style.Background(style.RGB(255, 0, 0)))
				}
			}
			tt := NewTester(func() {
				if kind == "scroll" {
					el = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						for i := range 50 {
							row(i)
						}
					})
				} else {
					list = List(ints(50), self, func(i int, _ ListRow) { row(i) }).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat).RowHeight(40)
					el = list.Element
				}
			}, 200, 400)
			defer tt.Close()
			if list != nil {
				list.ScrollBy(1550)
			} else {
				el.ScrollTo(0, 1550)
			}
			tt.Frame()
			tt.e.enableTouch()
			f := tt.e.touch.(*fingers)
			f.fl = fling{on: true, target: el.id, x: 100, y: 200, vy: 2000, at: f.now(), spline: [2]splineAxis{{}, androidSpline(2000, 1)}}
			f.stepAt = f.now()
			tt.e.fingersMove = true
			ys := []int{stripePixelY(t, tt)}
			for range 5 {
				tt.frameAt(tt.now.Add(time.Second / 60))
				ys = append(ys, stripePixelY(t, tt))
			}
			t.Logf("60Hz stripe: %v", ys)
			for i := 1; i < len(ys); i++ {
				if ys[i] >= ys[i-1] || i > 1 && ys[i-1]-ys[i] > ys[i-2]-ys[i-1]+1 {
					t.Fatalf("noncontinuous impact: %v", ys)
				}
			}
		})
	}
}

// TestTouchListFractionalTextScroll 检查越过小数行高的锚点时文字不会反向跳动。
func TestTouchListFractionalTextScroll(t *testing.T) {
	for _, tc := range []struct{ height, step float32 }{{24, .25}, {24.75, .25}, {24.6875, 1.0 / 16}} {
		t.Run(fmt.Sprint(tc.height), func(t *testing.T) {
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(ints(50), self, func(i int, _ ListRow) {
					Box().Style(style.Height(tc.height), style.Width(style.Fill)).Children(func() {
						Text("I").Style(style.Left(float32(i%12*14)), style.FontSize(14), style.TextColor(style.RGB(255, 0, 0)))
					})
				}).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat)
			}, 200, 200)
			defer tt.Close()
			list.ScrollBy(20)
			tt.Frame()
			topInk := func() [12]int {
				var tops [12]int
				im := tt.Image()
				for y := range im.Bounds().Dy() {
					for x := range 168 {
						p := im.RGBAAt(x, y)
						if tops[x/14] == 0 && int(p.R)-int(p.G) > 30 && int(p.R)-int(p.B) > 30 {
							tops[x/14] = y + 1
						}
					}
				}
				return tops
			}
			last := topInk()
			for _, direction := range []float32{1, -1} {
				for frame := range int(65 / tc.step) {
					list.ScrollBy(direction * tc.step)
					tt.Frame()
					next := topInk()
					for row, y := range next {
						if before := last[row]; before > 1 && y > 1 && (float32(before-y)*direction < 0 || abs32(float32(before-y)) > 1) {
							t.Errorf("方向 %g 第 %d 帧第 %d 行文字从 %d 跳至 %d", direction, frame, row, before-1, y-1)
						}
					}
					last = next
				}
			}
		})
	}
}

func TestListPrependHalfPixel(t *testing.T) {
	for _, offset := range []float64{1.0 / 3, 1, 5.0 / 3, 3, 5, 25, 27, 29} {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			items := NewSignalFunc(ints(30), nil)
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(items, self, func(i int, _ ListRow) {
					Textf("Row %d", i).Style(style.Height(24+float32(i%3)/3), style.TextColor(style.RGB(255, 0, 0)))
				}).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat)
			}, 200, 160)
			defer tt.Close()
			tt.SetScale(1.5)
			list.v.scrollBy(offset)
			tt.Frame()
			before := tt.Image()
			items.Set(append([]int{-7, -6, -5, -4, -3, -2, -1}, ints(30)...))
			tt.Frame()
			after := tt.Image()
			for y := 8; y < before.Bounds().Dy()-8; y++ {
				for x := 0; x < 100; x++ {
					if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
						t.Fatalf("offset %g: prepending shifted the visible text at (%d, %d)", offset, x, y)
					}
				}
			}
		})
	}
}

func TestListSafeBottomPixels(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bottom float32
	}{{"gesture", 24}, {"bar", 40}, {"ime", 300}} {
		t.Run(tc.name, func(t *testing.T) {
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(ints(50), self, func(i int, _ ListRow) {
					b := Box().Style(style.Width(style.Fill), style.Height(40))
					if i == 47 {
						b.Style(style.Background(style.RGB(255, 0, 0)))
					}
				}).Style(laFlat, style.Height(style.Fill)).RowStyle(laFlat).RowHeight(40).FollowEnd()
			}, 390, 844)
			defer tt.Close()
			tt.SetInsets(24, 0, tc.bottom, 0)
			list.ScrollToEnd()
			tt.Frame()
			want := float64(2000 - 844 + 24 + tc.bottom)
			check := func(delta int) {
				t.Helper()
				_, content, h := list.v.bar()
				if content-h != want {
					t.Fatalf("maxScroll=%v, want %v", content-h, want)
				}
				if y := stripePixelY(t, tt); y != 844-int(tc.bottom)-120+delta {
					t.Fatalf("stripe=%v, bottom=%v delta=%d", y, tc.bottom, delta)
				}
			}
			check(0)
			if r := list.Bounds(); r.Y+r.H != 844 {
				t.Fatalf("list paint bounds stop before window bottom: %v", r)
			}
			if r, ok := rowBox(list, 49); !ok || r.Y+r.H > 844-tc.bottom {
				t.Fatalf("last row under inset: %v", r)
			}
			tt.FingerDown(Point{100, 200})
			tt.FingerMove(Point{100, 205})
			check(0)
			tt.FingerMove(Point{100, 210})
			check(2)
			tt.FingerMove(Point{100, 215})
			check(7)
			tt.FingerCancel()
			tt.Resize(391, 844)
			check(7)
			tt.FingerDown(Point{100, 210})
			tt.FingerMove(Point{100, 200})
			check(5)
			tt.FingerMove(Point{100, 195})
			check(0)
			tt.FingerCancel()
			list.ScrollToEnd()
			tt.Frame()
			check(0)
		})
	}
}

func TestStretchReleaseVelocity(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(tallScroller(&sv, 2000), 390, 844)
	defer tt.Close()
	tt.e.enableTouch()
	f := tt.e.touch.(*fingers)
	for i := 0; i <= 8; i++ {
		kind := platform.PointerMove
		if i == 0 {
			kind = platform.PointerDown
		}
		tt.e.event(platform.SurfaceEvent{Kind: kind, Touch: true, TouchTime: 10 + float64(i)/60, X: 100, Y: 100 + float64(i)*26})
		tt.frameAt(tt.now.Add(time.Second / 60))
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, Touch: true, TouchTime: 10 + 8.0/60, X: 100, Y: 308})
	o := f.overOf(sv.id)
	k := 1 + 200*0.55/(844.0/4)
	want := float32(-1560 * 0.55 / (k * k))
	if o == nil || abs32(o.v[1]-want) > 0.1 {
		t.Fatalf("release: %+v want velocity %.3f", o, want)
	}
}

// TestTouchListPrepend checks that a page arriving under a finger keeps the
// visible row in place and opens the new scroll range to that same drag.
func TestTouchListPrepend(t *testing.T) {
	for _, tc := range []struct {
		name                                                                               string
		rowH, newH                                                                         float32
		refresh, reduced, sameFrame, reverse, lift, fling, catch, repeat, small, unchanged bool
	}{
		{name: "plain"},
		{name: "refresh", refresh: true},
		{name: "reverse", refresh: true, reverse: true},
		{name: "lift", refresh: true, lift: true},
		{name: "same frame lift", refresh: true, lift: true, sameFrame: true},
		{name: "catch", refresh: true, catch: true},
		{name: "repeated catches after reply", refresh: true, repeat: true},
		{name: "reduced motion", refresh: true, reduced: true},
		{name: "same frame drag", sameFrame: true},
		{name: "same frame fling", sameFrame: true, fling: true},
		{name: "tall preceding row", refresh: true, rowH: 30, newH: 300},
		{name: "short preceding row", refresh: true, rowH: 300, newH: 30},
		{name: "small page", refresh: true, small: true},
		{name: "true edge still bounces", unchanged: true},
		{name: "refresh still holds", refresh: true, unchanged: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			old := ints(30)
			for i := range old {
				old[i] += 20
			}
			source := NewSignal(&old)
			refreshing := NewSignal(false)
			var list *ListElement[int, int]
			requests := 0
			tt := NewTester(func() {
				list = List(func() []int { return *source.Get() }, self, func(i int, _ ListRow) {
					text := Textf("entry %d", i)
					if tc.rowH != 0 {
						h := tc.rowH
						if i < 20 {
							h = tc.newH
						}
						text.Style(style.Height(h), style.NoShrink(true))
					}
				}).RowStyle(laFlat).Style(laFlat, style.Height(style.Fill))
				if tc.rowH == 0 {
					list.RowHeight(50)
				}
				if tc.refresh {
					list.PullToRefresh(refreshing, func() { requests++ }).PullToRefreshIndicator(func(*Painter, Point, float32, bool) {})
				}
			}, 360, 720)
			defer tt.Close()
			tt.SetPreferences(Preferences{ReduceMotion: tc.reduced})
			tt.e.enableTouch()
			f := tt.e.touch.(*fingers)
			if tc.rowH == 0 {
				list.ScrollTo(2, style.Start)
			}
			tt.Frame()
			eventTime := float64(1)
			send := func(kind platform.SurfaceEventKind, y float64) {
				eventTime += .012
				tt.e.event(platform.SurfaceEvent{Kind: kind, X: 186, Y: y, Touch: true, TouchTime: eventTime})
			}
			step := func(kind platform.SurfaceEventKind, y float64) { send(kind, y); tt.Advance(12 * time.Millisecond) }
			offset := func() float64 { y, _, _ := list.v.bar(); return y }
			topRow := func() float32 {
				r, ok := tt.Find("entry 20")
				if !ok {
					t.Fatal("missing original row")
				}
				return r.Y
			}
			over := func() *overState { return f.state(list.id) }
			step(platform.PointerDown, 200)
			step(platform.PointerMove, 230)
			step(platform.PointerMove, 270)
			if tc.fling {
				step(platform.PointerUp, 280)
				if !f.fl.on || offset() <= 0 {
					t.Fatalf("setup: fling=%v y=%v", f.fl.on, offset())
				}
			} else if tc.sameFrame && !tc.lift {
				step(platform.PointerMove, 282)
			} else {
				step(platform.PointerMove, 315)
				step(platform.PointerMove, 420)
				if offset() != 0 || over().over[1] >= 0 {
					t.Fatal("did not overscroll true top")
				}
			}
			if tc.refresh {
				refreshing.Set(true)
				tt.Frame()
			}
			if tc.unchanged {
				step(platform.PointerMove, 450)
				if offset() != 0 || over().raw[1] >= 0 {
					t.Fatal("real top stopped resisting")
				}
				eventTime += .25
				step(platform.PointerUp, 450)
				tt.Advance(time.Second)
				if over().over[1] != f.refreshHold(list.id) {
					t.Fatalf("did not settle to the true edge/refresh hold: %v", over().over[1])
				}
				return
			}
			if tc.catch || tc.repeat {
				eventTime += .25
				step(platform.PointerUp, 420)
				tt.Advance(80 * time.Millisecond)
				if tc.catch {
					step(platform.PointerDown, 200)
				}
			}
			beforeY := topRow()
			before := offset()
			page := ints(10)
			if tc.repeat {
				page = ints(20)
			}
			if tc.small || tc.rowH != 0 {
				page = []int{19}
			}
			added := float64(len(page) * 50)
			next := append(page, old...)
			source.Set(&next)
			if tc.refresh {
				refreshing.Set(false)
			}
			if tc.sameFrame {
				if tc.lift {
					eventTime += .25
					step(platform.PointerUp, 420)
					tt.Advance(time.Second)
					if got := topRow(); abs32(got-beforeY) > .5 || requests != 0 {
						t.Fatalf("same-frame lift: row %v → %v, requests %d", beforeY, got, requests)
					}
					return
				}
				if tc.fling {
					tt.Advance(12 * time.Millisecond)
					if !f.fl.on || offset() >= before+added || over().over[1] != 0 {
						t.Fatalf("prepend interrupted fling: offset %.1f→%.1f, fling=%v over=%v", before, offset(), f.fl.on, over().over[1])
					}
					return
				}
				step(platform.PointerMove, 307)
				if got := offset(); got != before+added-25 || over().raw[1] != 0 {
					t.Fatalf("25 DIP drag on prepend frame: position %v, raw %v", got, over().raw[1])
				}
				return
			}
			tt.Advance(12 * time.Millisecond)
			if tc.repeat {
				// 拿住后直接松手，以及紧接着反复接住上一根手指的惯性。
				step(platform.PointerDown, 200)
				step(platform.PointerUp, 200)
				for i := range 3 {
					step(platform.PointerDown, 200)
					start, visible := offset(), float64(-tt.e.x(list.id).scroll.overY)
					for j := range 4 {
						step(platform.PointerMove, float64(220+20*j))
					}
					if got := offset(); abs32(float32(start-got-visible)-72) > .1 || over().raw[1] != 0 {
						t.Fatalf("drag %d: offset %.1f → %.1f, raw %.1f", i, start, got, over().raw[1])
					}
					step(platform.PointerUp, 280)
					tt.Advance(82 * time.Millisecond)
				}
				if requests != 0 {
					t.Fatalf("interior drags refreshed %d times", requests)
				}
				return
			}
			if got := topRow(); abs32(got-beforeY) > .5 {
				t.Fatalf("prepend jumped the visible row %v → %v", beforeY, got)
			}
			after := offset()
			if tc.small || tc.newH == 30 {
				if after != 0 || over().over[1] >= 0 {
					t.Fatalf("small page should absorb its height only: offset %v, over %v", after, over().over[1])
				}
				step(platform.PointerMove, 445)
				if offset() != 0 || over().raw[1] >= 0 {
					t.Fatal("did not pull at the new true edge")
				}
				return
			}
			if tc.lift {
				eventTime += .25
				step(platform.PointerUp, 420)
				tt.Advance(time.Second)
				if got := topRow(); abs32(got-beforeY) > .5 {
					t.Fatalf("release jumped back %v → %v", beforeY, got)
				}
				return
			}
			fingerY, want := float64(445), float64(-25)
			visible := float64(-tt.e.x(list.id).scroll.overY)
			if tc.reverse {
				fingerY, want = 395, 25
			}
			if tc.catch {
				fingerY, want = 233, -25
			}
			step(platform.PointerMove, fingerY)
			if got := offset(); abs32(float32(got-after+visible-want)) > .1 || over().raw[1] != 0 {
				t.Fatalf("new gesture delta %v, want %v (raw %v)", got-after, want, over().raw[1])
			}
			finalY := topRow()
			eventTime += .25
			step(platform.PointerUp, fingerY)
			tt.Advance(time.Second)
			if got := topRow(); abs32(got-finalY) > .5 {
				t.Fatalf("released to different rows: %v → %v", finalY, got)
			}
		})
	}
}

// TestTouchListPrependReverseCatch checks that catching a departing refresh
// gap can scroll back toward the end, where the next pull still bounces.
func TestTouchListPrependReverseCatch(t *testing.T) {
	for _, tc := range []struct {
		name      string
		moveToEnd bool
	}{
		{name: "keep moving"},
		{name: "right back to the end", moveToEnd: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withOverscroll(t, overscrollStretch)
			short := []int{20, 21, 22}
			items, refreshing := NewSignal(&short), NewSignal(false)
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(func() []int { return *items.Get() }, self, func(i int, _ ListRow) { Textf("entry %d", i) }).RowStyle(laFlat).RowHeight(50).Style(laFlat, style.Height(style.Fill), style.Justify(style.End))
				list.FollowEnd().PullToRefresh(refreshing, func() { t.Error("unexpected refresh") }).PullToRefreshIndicator(func(*Painter, Point, float32, bool) {})
			}, 360, 300)
			defer tt.Close()
			tt.e.enableTouch()
			refreshing.Set(true)
			tt.Advance(time.Second)
			long := append(ints(20), short...)
			items.Set(&long)
			refreshing.Set(false)
			tt.Frame()
			tt.Advance(16 * time.Millisecond)
			f := tt.e.touch.(*fingers)
			o := f.overOf(list.id)
			y, content, view := list.v.bar()
			end := content - view
			if o == nil || o.over[1] >= -32 || !list.AtEnd() || abs32(float32(y-end)) > .01 {
				t.Fatalf("setup did not stay at end with a departing refresh gap: y=%v end=%v over=%+v", y, end, o)
			}
			gap := -o.over[1]
			tt.FingerDown(Point{180, 225})
			tt.FingerMove(Point{180, 205})
			y, _, _ = list.v.bar()
			if abs32(float32(y)-float32(end)+gap-12) > .02 || o.raw[1] != 0 || list.AtEnd() {
				t.Fatalf("first reverse drag did not scroll by 12: y=%.2f end=%.2f gap=%.2f raw=%.2f at end=%t", y, end, gap, o.raw[1], list.AtEnd())
			}
			if !tc.moveToEnd {
				tt.FingerMove(Point{180, 185})
				y, _, _ = list.v.bar()
				if abs32(float32(y)-float32(end)+gap-32) > .02 || o.raw[1] != 0 {
					t.Fatalf("second reverse drag did not scroll by 20: y=%.2f end=%.2f gap=%.2f raw=%.2f", y, end, gap, o.raw[1])
				}
				return
			}
			fingerY := 205 - (gap - 12)
			tt.FingerMove(Point{180, fingerY})
			y, _, _ = list.v.bar()
			if abs32(float32(y-end)) > .02 || o.raw[1] != 0 || !list.AtEnd() {
				t.Fatalf("return to end: y=%.2f end=%.2f raw=%.2f at end=%t", y, end, o.raw[1], list.AtEnd())
			}
			tt.FingerMove(Point{180, fingerY - 20})
			y, _, _ = list.v.bar()
			if abs32(float32(y-end)) > .02 || o.raw[1] <= 0 || o.over[1] <= 0 {
				t.Fatalf("true bottom did not bounce: y=%.2f end=%.2f raw=%.2f over=%.2f", y, end, o.raw[1], o.over[1])
			}
		})
	}
}

// A canceled drag ends at the last real point, without an intervening move.
func TestTouchCancelKeepsLastDragPoint(t *testing.T) {
	for _, tc := range []struct {
		name string
		axis style.Axis
		last Point
	}{
		{"horizontal", style.Horizontal, Point{130, 61}},
		{"vertical", style.Vertical, Point{61, 130}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var after []PointerEvent
			var observe bool
			tt := NewTester(func() {
				Box().Style(style.Width(style.Fill), style.Height(style.Fill)).DragAxis(tc.axis).OnPointer(func(ev PointerEvent) {
					if observe {
						after = append(after, ev)
					}
				})
			}, 200, 200)
			defer tt.Close()
			tt.FingerDown(Point{60, 60})
			tt.FingerMove(tc.last)
			observe = true
			tt.FingerCancel()
			if len(after) != 1 || after[0].Kind != PointerCancel || after[0].Window != tc.last {
				t.Fatalf("cancel delivered %+v; want only PointerCancel at %v", after, tc.last)
			}
		})
	}
}
