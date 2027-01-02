package ui

import (
	"math"
	"testing"
	"time"

	"github.com/VaalaCat/mygo/internal/platform"
	"github.com/VaalaCat/mygo/style"
)

// flingRecorder is a window whose content takes the scrolling of a finger
// itself, recording how far it went along each axis, so a test can follow
// a whole fling without the content's ends.
func flingRecorder(t *testing.T, density float32) (*fingers, *[2]float64) {
	t.Helper()
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 200, 200)
	tt.SetScale(density)
	tt.e.enableTouch()
	var went [2]float64
	tt.e.x(el.id).scrollOf().onScroll = func(dx, dy float32) bool {
		went[0] += float64(dx)
		went[1] += float64(dy)
		return true
	}
	return tt.e.touch.(*fingers), &went
}

// flingAndroid flings the recorder's content at vx, vy pixels a second, as
// a lifted finger does on Android, and runs it to its end a frame at a time.
func flingAndroid(t *testing.T, f *fingers, vx, vy, density float32) {
	t.Helper()
	vx, vy = vx/density, vy/density
	now := f.now()
	f.fl = fling{on: true, x: 100, y: 100, vx: vx, vy: vy, at: now,
		spline: [2]splineAxis{androidSpline(vx, density), androidSpline(vy, density)}}
	for range 1000 {
		now = now.Add(16 * time.Millisecond)
		if !f.flingStep(now) {
			return
		}
	}
	t.Fatal("the fling did not end")
}

// On Android a fling goes as far as OverScroller's: the distances of
// #2928, from AOSP's spline at 440 dpi, in the whole pixels OverScroller
// keeps of them.
func TestFlingAndroidDistance(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	const density = 2.75
	for _, c := range []struct{ v, px float64 }{
		{500, 27}, {1000, 92}, {2000, 307}, {3000, 621}, {5000, 1508}, {8000, 3412}, {-2000, -307},
	} {
		f, went := flingRecorder(t, density)
		flingAndroid(t, f, 0, float32(c.v), density)
		if px := went[1] * density; math.Abs(px-c.px) > 1e-3 || went[0] != 0 {
			t.Errorf("flung at %v px/s: went %v px, %v across, want %v px", c.v, px, went[0], c.px)
		}
	}
	// The same speed in DIPs goes the same DIPs at any density: the
	// coefficient counts the screen's pixels an inch.
	a, _ := flingRecorder(t, 1)
	flingAndroid(t, a, 0, 500, 1)
	b, went := flingRecorder(t, 4)
	flingAndroid(t, b, 0, 2000, 4)
	if math.Abs(went[1]-58) > 1 {
		t.Errorf("500 DIPs a second at 4x went %v DIPs, want 58", went[1])
	}
}

// As OverScroller, each axis follows its own spline: a diagonal fling goes
// as far along each as a fling along it alone.
func TestFlingAndroidAxes(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	f, went := flingRecorder(t, 2.75)
	flingAndroid(t, f, 1000, -3000, 2.75)
	if x, y := went[0]*2.75, went[1]*2.75; math.Abs(x-92) > 1e-3 || math.Abs(y+621) > 1e-3 {
		t.Errorf("flung at 1000, -3000 px/s: went %v, %v px, want 92, -621", x, y)
	}
}

// Along the way it follows the spline's table: past 85% of its distance
// at half its time, and slowing down to nothing.
func TestFlingAndroidCurve(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	f, went := flingRecorder(t, 2.75)
	start := f.now()
	s := androidSpline(2000/2.75, 2.75)
	f.fl = fling{on: true, x: 100, y: 100, vy: 2000 / 2.75, at: start, spline: [2]splineAxis{{}, s}}
	if s.duration != 439*time.Millisecond {
		t.Errorf("2000 px/s lasts %v, want OverScroller's 439ms", s.duration)
	}
	last := float32(math.Inf(1))
	for _, c := range []struct {
		at   time.Duration
		part float64
	}{{s.duration / 4, 0.5838}, {s.duration / 2, 0.8584}, {s.duration * 3 / 4, 0.9711}} {
		if !f.flingStep(start.Add(c.at)) {
			t.Fatalf("ended at %v", c.at)
		}
		if part := went[1] / float64(s.distance); math.Abs(part-c.part) > 1e-3 {
			t.Errorf("at %v it went %v of its way, want %v", c.at, part, c.part)
		}
		if f.fl.vy <= 0 || f.fl.vy >= last {
			t.Errorf("at %v its speed is %v, after %v", c.at, f.fl.vy, last)
		}
		last = f.fl.vy
	}
	if f.flingStep(start.Add(s.duration)) || f.fl.vy != 0 || math.Abs(went[1]-float64(s.distance)) > 1e-4 {
		t.Errorf("at its end: on %v, speed %v, went %v of %v", f.fl.on, f.fl.vy, went[1], s.distance)
	}
}

// swipe drags a finger up the window n times by step DIPs, a frame apart,
// and lifts it, returning how far sv had scrolled as it lifted.
func swipe(tt *Tester, sv Element, step float32, n int) float32 {
	y := float32(1900)
	tt.FingerDown(Point{100, y})
	for range n {
		tt.Advance(16 * time.Millisecond)
		y -= step
		tt.FingerMove(Point{100, y})
	}
	at, _ := scrollOf(tt, sv)
	tt.FingerUp(Point{100, y})
	return at
}

// A finger lifted on Android flings the content along the spline of the
// speed it went at, no slower than ViewConfiguration's minimum fling
// velocity and no faster than its maximum.
func TestFlingAndroidFinger(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	for _, step := range []float32{1, 16, 80, 600} {
		var sv Element
		tt := NewTester(tallScroller(&sv, 1e5), 200, 2000)
		tt.SetScale(2.75)
		at := swipe(tt, sv, step, min(20, int(1800/step)))
		// The fling's way along the screen, set as the finger lifted.
		way := tt.e.touch.(*fingers).fl.spline[1].distance
		for range 1000 {
			tt.Advance(16 * time.Millisecond)
		}
		end, _ := scrollOf(tt, sv)
		switch {
		case step == 1:
			if way != 0 || end != at {
				t.Errorf("a finger slower than the minimum flung %v, %v far", way, end-at)
			}
		case step == 600:
			if want := androidSpline(androidMaxFling, 2.75).distance; way != want {
				t.Errorf("a finger faster than the maximum flung %v far, want %v", way, want)
			}
		case way <= androidSpline(androidMinFling, 2.75).distance:
			t.Errorf("a %v DIPs a frame swipe flung %v far", step, way)
		}
		if abs32(end-at-way) > 0.01 || tt.FingersMoving() {
			t.Errorf("a %v DIPs a frame swipe went %v, want %v (moving %v)", step, end-at, way, tt.FingersMoving())
		}
	}
}

// Flung into its end on Android, content stretches there at the speed it
// had, and settles back.
func TestFlingAndroidIntoEnd(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(tallScroller(&sv, 2400), 200, 2000)
	tt.SetScale(2.75)
	swipe(tt, sv, 60, 5)
	stretched := false
	for range 200 {
		tt.Advance(16 * time.Millisecond)
		if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && o.over[1] > 0 {
			stretched = true
		}
	}
	if y, _ := scrollOf(tt, sv); !stretched || y != 400 || tt.FingersMoving() {
		t.Errorf("flung into the end: at %v, stretched %v, moving %v", y, stretched, tt.FingersMoving())
	}
	if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && o.over != ([2]float32{}) {
		t.Errorf("settled stretched by %v", o.over)
	}
}

// TestBounceReversedRelease 检查手指在边界拉伸中反向松手后只回到原边界。
func TestBounceReversedRelease(t *testing.T) {
	for _, mode := range []struct {
		name string
		kind overscroll
	}{{"Android", overscrollStretch}, {"iOS", overscrollBounce}} {
		for _, view := range []struct {
			name string
			list bool
		}{{"scroll-view", false}, {"list", true}} {
			for _, edge := range []struct {
				name      string
				direction float64
			}{{"top", 1}, {"bottom", -1}} {
				t.Run(mode.name+"/"+view.name+"/"+edge.name, func(t *testing.T) {
					// 1. 在实际滚动容器中定位手势起点。
					withOverscroll(t, mode.kind)
					var viewport Element
					var list *ListElement[int, int]
					var tt *Tester
					if view.list {
						rows := make([]int, 29)
						for i := range rows {
							rows[i] = i
						}
						tt = NewTester(func() {
							list = List(rows, func(i int) int { return i }, func(int, ListRow) {
								Box().Style(style.Height(50))
							}).RowHeight(50)
							viewport = list.Element
						}, 390, 740)
					} else {
						tt = NewTester(tallScroller(&viewport, 1450), 390, 740)
					}
					defer tt.Close()
					tt.SetScale(2.75)
					tt.e.enableTouch()
					f := tt.e.touch.(*fingers)
					position := func() float64 {
						if list != nil {
							off, _, _ := list.v.bar()
							return off
						}
						y, _ := scrollOf(tt, viewport)
						return float64(y)
					}
					if edge.direction < 0 {
						if list == nil {
							viewport.ScrollTo(0, 710)
						} else {
							list.ScrollToEnd()
						}
						tt.Frame()
					}
					atEdge := position()

					// 2. 越界后快速反向，保留少量拉伸再松手。
					send := func(kind platform.SurfaceEventKind, offset, at float64) {
						tt.Advance(8 * time.Millisecond)
						tt.e.event(platform.SurfaceEvent{Kind: kind, X: 190, Y: 340 + edge.direction*offset, Touch: true, TouchTime: at})
						tt.Frame()
					}
					send(platform.PointerDown, 0, 1)
					for i := 1; i <= 5; i++ {
						send(platform.PointerMove, float64(i)*24, 1+float64(i)*0.010)
					}
					for i := 1; i <= 3; i++ {
						send(platform.PointerMove, 120-float64(i)*33, 1.05+float64(i)*0.010)
					}
					o := f.overOf(viewport.id)
					if o == nil || float64(o.over[1])*edge.direction >= 0 || position() != atEdge {
						t.Fatal("松手前应停在原边界且仍有拉伸")
					}
					// 3. 检查松手当帧和后续帧没有换边拉伸，最终回到原位。
					send(platform.PointerUp, 21, 1.085)
					for frame := range 60 {
						if float64(o.over[1])*edge.direction > 0 || position() != atEdge {
							t.Fatalf("第 %d 帧跨过边界：拉伸 %.2f，滚动位置 %.2f", frame, o.over[1], position())
						}
						tt.Advance(16 * time.Millisecond)
					}
					if o.over[1] != 0 || o.v[1] != 0 {
						t.Fatalf("未落回边界：拉伸 %.2f，速度 %.2f", o.over[1], o.v[1])
					}
				})
			}
		}
	}
}

// TestBounceBandSlope 检查松手时的速度比例与手指移动最后一小段的距离一致。
func TestBounceBandSlope(t *testing.T) {
	for _, mode := range []struct {
		name string
		kind overscroll
	}{{"Android", overscrollStretch}, {"iOS", overscrollBounce}} {
		t.Run(mode.name, func(t *testing.T) {
			withOverscroll(t, mode.kind)
			var sv Element
			tt := NewTester(tallScroller(&sv, 1450), 390, 740)
			defer tt.Close()
			tt.e.enableTouch()
			f := tt.e.touch.(*fingers)
			dim := f.bandDim(sv.id, 1)
			o := f.state(sv.id)
			for _, raw := range []float32{-112, 13} {
				o.raw[1] = raw
				want := (rubberband(raw+1, dim) - rubberband(raw-1, dim)) / 2
				if got := o.bandSlope(1, f, sv.id); abs32(got-want) > 0.001 {
					t.Errorf("越界 %.0f：松手速度比例 %.3f，拖动速度比例 %.3f", raw, got, want)
				}
			}
		})
	}
}

// indicatorPixels counts the pixels of the top of a window at scale
// 2.75, 200 DIPs wide, that a pull to refresh's indicator paints over
// the background.
func indicatorPixels(tt *Tester) int {
	img := tt.Image()
	bg := img.RGBAAt(2, img.Bounds().Dy()-2)
	n := 0
	for y := range 90 * 275 / 100 {
		for x := 80 * 275 / 100; x < 120*275/100; x++ {
			if img.RGBAAt(x, y) != bg {
				n++
			}
		}
	}
	return n
}

// A fling into a pull to refresh's top brings no indicator down: only a
// finger pulls it. On Android momentum stops at the top, as
// SwipeRefreshLayout takes no flings; on iOS it bounces there, as
// UIKit's scroll views do, with no indicator.
func TestFlingIntoPullRefreshTop(t *testing.T) {
	for _, c := range []struct {
		name string
		kind overscroll
	}{
		{"Android stretch", overscrollStretch},
		{"bounce", overscrollBounce},
	} {
		t.Run(c.name, func(t *testing.T) {
			withOverscroll(t, c.kind)
			refreshing := NewSignal(false)
			fired := 0
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(func() {
					Box().Style(style.Height(2100), style.NoShrink(true))
				})
			}, 200, 2000)
			tt.SetScale(2.75)
			swipe(tt, sv, 60, 5)
			for range 200 {
				tt.Advance(16 * time.Millisecond)
			}
			if y, _ := scrollOf(tt, sv); y != 100 || tt.FingersMoving() {
				t.Fatalf("settled at the bottom: at %v, moving %v", y, tt.FingersMoving())
			}
			f := tt.e.touch.(*fingers)
			const v = -3000
			f.fl = fling{on: true, target: sv.id, x: 100, y: 100, vy: v, at: f.now()}
			if c.kind == overscrollStretch {
				f.fl.spline = [2]splineAxis{androidSpline(0, 2.75), androidSpline(v, 2.75)}
			}
			f.stepAt = f.now()
			f.e.fingersMove = true
			f.e.wake()
			least := float32(0)
			shown := -1
			for range 200 {
				tt.Advance(16 * time.Millisecond)
				if o := f.overOf(sv.id); o != nil && o.over[1] < least {
					least = o.over[1]
					if least < -30 && shown < 0 {
						shown = indicatorPixels(tt)
					}
				}
			}
			if fired != 0 || refreshing.Peek() {
				t.Errorf("a fling refreshed: fired %d, refreshing %v", fired, refreshing.Peek())
			}
			if c.kind == overscrollStretch && least < 0 {
				t.Errorf("a fling overscrolled past the top by %v, bringing the indicator down", -least)
			}
			if c.kind == overscrollBounce && least > -30 {
				t.Errorf("a fling bounced %v past the top, want it to bounce as UIKit's", -least)
			}
			if shown > 0 {
				t.Errorf("a fling bounced with the indicator showing: %d pixels", shown)
			}
			if y, _ := scrollOf(tt, sv); y != 0 || tt.FingersMoving() {
				t.Errorf("a fling into the top ended at %v, moving %v", y, tt.FingersMoving())
			}
			// A finger pulling as far shows it.
			tt.FingerDown(Point{100, 100})
			for i := 1; i <= 8; i++ {
				tt.Advance(16 * time.Millisecond)
				tt.FingerMove(Point{100, 100 + float32(i)*15})
			}
			if n := indicatorPixels(tt); n == 0 {
				t.Errorf("a finger pulled with no indicator showing")
			}
			tt.Advance(16 * time.Millisecond)
			tt.FingerCancel()
			for range 100 {
				tt.Advance(16 * time.Millisecond)
			}
			// The bottom end of the same container still bounces.
			f.fl = fling{on: true, target: sv.id, x: 100, y: 100, vy: -v, at: f.now()}
			if c.kind == overscrollStretch {
				f.fl.spline = [2]splineAxis{androidSpline(0, 2.75), androidSpline(-v, 2.75)}
			}
			f.stepAt = f.now()
			f.e.fingersMove = true
			f.e.wake()
			most := float32(0)
			for range 200 {
				tt.Advance(16 * time.Millisecond)
				if o := f.overOf(sv.id); o != nil && o.over[1] > most {
					most = o.over[1]
				}
			}
			if fired != 0 {
				t.Errorf("a fling into the bottom refreshed: fired %d", fired)
			}
			if most <= 0 {
				t.Errorf("a fling into the bottom of a pull container did not bounce")
			}
			if y, _ := scrollOf(tt, sv); y != 100 || tt.FingersMoving() {
				t.Errorf("a fling into the bottom ended at %v, moving %v", y, tt.FingersMoving())
			}
		})
	}
}

// A diagonal fling into a pull to refresh's top corner keeps its
// horizontal way, and on Android never overscrolls past the top.
func TestFlingDiagonalIntoPullRefreshTop(t *testing.T) {
	for _, c := range []struct {
		name string
		kind overscroll
	}{
		{"Android stretch", overscrollStretch},
		{"bounce", overscrollBounce},
	} {
		t.Run(c.name, func(t *testing.T) {
			withOverscroll(t, c.kind)
			refreshing := NewSignal(false)
			fired := 0
			var sv Element
			tt := NewTester(func() {
				sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).PullToRefresh(refreshing, func() { fired++ }).Children(func() {
					Box().Style(style.Width(300), style.Height(2100), style.NoShrink(true))
				})
			}, 200, 2000)
			tt.SetScale(2.75)
			tt.e.enableTouch()
			tt.Advance(16 * time.Millisecond)
			x := tt.e.x(sv.id)
			x.scrollOf().scrollX, x.scrollOf().scrollY = 100, 100
			f := tt.e.touch.(*fingers)
			const v = -3000
			f.fl = fling{on: true, target: sv.id, x: 100, y: 100, vx: v, vy: v, at: f.now()}
			if c.kind == overscrollStretch {
				f.fl.spline = [2]splineAxis{androidSpline(v, 2.75), androidSpline(v, 2.75)}
			}
			f.stepAt = f.now()
			f.e.fingersMove = true
			f.e.wake()
			least := float32(0)
			for range 200 {
				tt.Advance(16 * time.Millisecond)
				if o := f.overOf(sv.id); o != nil && o.over[1] < least {
					least = o.over[1]
				}
			}
			if fired != 0 || refreshing.Peek() {
				t.Errorf("a diagonal fling refreshed: fired %d, refreshing %v", fired, refreshing.Peek())
			}
			if c.kind == overscrollStretch && least < 0 {
				t.Errorf("a diagonal fling overscrolled past the top by %v, bringing the indicator down", -least)
			}
			if c.kind == overscrollBounce && least > -30 {
				t.Errorf("a diagonal fling bounced %v past the top, want it to bounce as UIKit's", -least)
			}
			if y, _ := scrollOf(tt, sv); y != 0 || tt.e.x(sv.id).scroll.scrollX != 0 || tt.FingersMoving() {
				t.Errorf("a diagonal fling into the corner ended at %v, %v, moving %v", tt.e.x(sv.id).scroll.scrollX, y, tt.FingersMoving())
			}
		})
	}
}

// iOS keeps UIKit's deceleration: a speed decaying by flingDecay a
// millisecond.
func TestFlingIOSDecays(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	f, went := flingRecorder(t, 3)
	start := f.now()
	const v = 1000.0
	f.fl = fling{on: true, x: 100, y: 100, vy: v, at: start}
	if !f.flingStep(start.Add(100 * time.Millisecond)) {
		t.Fatal("the fling ended")
	}
	want := v * (1 - math.Pow(flingDecay, 100)) / -math.Log(flingDecay) / 1000
	if math.Abs(went[1]-want) > 1e-3 {
		t.Errorf("in 100ms it went %v, want %v", went[1], want)
	}
}

// With reduce motion on, a lifted finger still flings: momentum the
// user threw is not decorative motion.
func TestFlingWithReduceMotion(t *testing.T) {
	for _, c := range []struct {
		name string
		kind overscroll
	}{
		{"Android stretch", overscrollStretch},
		{"bounce", overscrollBounce},
	} {
		t.Run(c.name, func(t *testing.T) {
			withOverscroll(t, c.kind)
			var sv Element
			tt := NewTesterWith(tallScroller(&sv, 1e5), 200, 2000, TesterOptions{ReduceMotion: true})
			tt.SetScale(2.75)
			at := swipe(tt, sv, 80, 20)
			for range 1000 {
				tt.Advance(16 * time.Millisecond)
			}
			end, _ := scrollOf(tt, sv)
			var sv2 Element
			tt2 := NewTester(tallScroller(&sv2, 1e5), 200, 2000)
			tt2.SetScale(2.75)
			at2 := swipe(tt2, sv2, 80, 20)
			for range 1000 {
				tt2.Advance(16 * time.Millisecond)
			}
			end2, _ := scrollOf(tt2, sv2)
			if abs32(end-at-(end2-at2)) > 0.01 {
				t.Errorf("with reduce motion a fast swipe flung %v, want %v as without", end-at, end2-at2)
			}
			if tt.FingersMoving() {
				t.Errorf("with reduce motion a fast swipe is still moving")
			}
		})
	}
}

// With reduce motion on, a fling into the end stops there with no
// spring: the end handoff stays suppressed, the travel does not.
func TestFlingIntoEndWithReduceMotion(t *testing.T) {
	for _, c := range []struct {
		name string
		kind overscroll
	}{
		{"Android stretch", overscrollStretch},
		{"bounce", overscrollBounce},
	} {
		t.Run(c.name, func(t *testing.T) {
			withOverscroll(t, c.kind)
			var sv Element
			tt := NewTesterWith(tallScroller(&sv, 2400), 200, 2000, TesterOptions{ReduceMotion: true})
			tt.SetScale(2.75)
			swipe(tt, sv, 60, 5)
			stretched := false
			for range 200 {
				tt.Advance(16 * time.Millisecond)
				if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && o.over[1] > 0 {
					stretched = true
				}
			}
			if y, _ := scrollOf(tt, sv); y != 400 || tt.FingersMoving() {
				t.Errorf("a reduce-motion fling into the end stopped at %v, moving %v", y, tt.FingersMoving())
			}
			if stretched {
				t.Errorf("a reduce-motion fling into the end sprang past it")
			}
			if o := tt.e.touch.(*fingers).overOf(sv.id); o != nil && (o.over != ([2]float32{}) || o.raw != ([2]float32{})) {
				t.Errorf("settled showing %v of %v", o.over, o.raw)
			}
		})
	}
}

// OnScroll hears how far a finger pans what scrolls itself, and its
// fling, as it hears a touchpad, whatever a wheel last turned.
func TestTouchPansOnScroll(t *testing.T) {
	var heard []ScrollEvent
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnScroll(func(ev ScrollEvent) bool {
			heard = append(heard, ev)
			return true
		})
	}, 200, 200)
	tt.Wheel(Point{20, 20}, 0, 40, false, 0)
	heard = nil
	tt.FingerDown(Point{100, 180})
	for y := float32(160); y >= 60; y -= 20 {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, y})
	}
	var dy float32
	for _, ev := range heard {
		if !ev.Precise || ev.Momentum || ev.X != 100 || ev.Y != 180 {
			t.Fatalf("a finger's scroll came as %+v", ev)
		}
		dy += ev.DY
	}
	// Only the touch slop is subtracted from the first move.
	if want := 120 - tt.e.touch.(*fingers).slop(); dy != want {
		t.Errorf("a finger going up 120 scrolled %v, want %v", dy, want)
	}
	heard = nil
	tt.FingerUp(Point{100, 60})
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	dy = 0
	for _, ev := range heard {
		if !ev.Momentum {
			t.Fatalf("a fling's scroll came as %+v", ev)
		}
		dy += ev.DY
	}
	if dy <= 0 {
		t.Errorf("the fling scrolled %v, want on down", dy)
	}
}

// An OnScroll container without OnPointer reports SurfaceScrollsAt, delays
// presses on its children until pressDelay, and lets an OnPointer
// child yield vertical drags; an element with both OnPointer and OnScroll
// (without TextInputClient, as a zoomable canvas) still presses at once,
// and claims the drag its OnPointer takes when nothing scrolls around it,
// whatever its shape (#4416).
func TestTouchOnScrollClaimsDragsAndDelaysPress(t *testing.T) {
	t.Run("scroll container without OnPointer", func(t *testing.T) {
		var scrolled float32
		var pressed, clicked int
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(200)).OnScroll(func(ev ScrollEvent) bool {
				scrolled += ev.DY
				return true
			}).Children(func() {
				Box().Style(style.Width(200), style.Height(40)).OnPress(func(down bool) {
					if down {
						pressed++
					}
				}).OnClick(func() { clicked++ })
				Box().Style(style.Width(200), style.Height(40)).OnPointer(func(PointerEvent) {})
			})
		}, 200, 200)
		tt.Frame()

		if !tt.SurfaceScrollsAt(Point{100, 20}, -20) {
			t.Error("SurfaceScrollsAt over OnScroll container = false, want true")
		}
		// Touch down on child button and swipe immediately: press is delayed and canceled.
		tt.FingerDown(Point{100, 20})
		if pressed != 0 {
			t.Errorf("button pressed immediately on FingerDown over OnScroll container (%d)", pressed)
		}
		for i := float32(1); i <= 6; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(Point{100, 20 + i*15})
		}
		tt.FingerUp(Point{100, 110})
		tt.Frame()
		if pressed != 0 || clicked != 0 {
			t.Errorf("swiping over button inside OnScroll pressed=%d clicked=%d, want 0, 0", pressed, clicked)
		}
		if scrolled == 0 {
			t.Error("swiping over button inside OnScroll did not scroll")
		}

		// Vertical swipe starting on a wide OnPointer child still scrolls.
		scrolled = 0
		tt.FingerDown(Point{100, 60})
		for i := float32(1); i <= 6; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.FingerMove(Point{100, 60 + i*15})
		}
		tt.FingerUp(Point{100, 150})
		tt.Frame()
		if scrolled == 0 {
			t.Error("vertical swipe on wide OnPointer child inside OnScroll did not scroll")
		}
	})

	t.Run("canvas with OnPointer and OnScroll presses immediately", func(t *testing.T) {
		var pressed int
		tt := NewTester(func() {
			Box().Style(style.Width(200), style.Height(100)).
				OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerPress {
						pressed++
					}
				}).
				OnScroll(func(ScrollEvent) bool { return true })
		}, 200, 100)
		tt.Frame()

		if !tt.SurfaceScrollsAt(Point{100, 50}, -20) {
			t.Error("wide OnPointer+OnScroll element did not claim the drag its OnPointer takes")
		}
		tt.FingerDown(Point{100, 50})
		if pressed != 1 {
			t.Errorf("OnPointer+OnScroll element did not press immediately (pressed=%d)", pressed)
		}
		tt.FingerUp(Point{100, 50})
	})
}
