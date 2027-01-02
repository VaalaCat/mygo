package ui

import (
	"testing"
	"time"

	"github.com/VaalaCat/mygo/internal/platform"
	"github.com/VaalaCat/mygo/internal/reactive"
	"github.com/VaalaCat/mygo/style"
)

// chatFollow is a list of n rows of 40 DIPs, the last last high,
// following its end with Smooth over a box below high, in a window of
// 300×400.
type chatFollow struct {
	n           *Signal[int]
	last, below *Signal[float32]
	l           *ListElement[int, int]
	tt          *Tester
	// made counts the rows made of each index.
	made map[int]int
}

func newChatFollow() *chatFollow {
	c := &chatFollow{n: NewSignal(30), last: NewSignal[float32](40), below: NewSignal[float32](0), made: map[int]int{}}
	items := NewMemoFunc(func() []int { return ints(c.n.Get()) }, nil)
	c.tt = NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			c.l = List(items, self, func(i int, r ListRow) {
				c.made[i]++
				Box().Style(style.Dynamic(func() style.Attr {
					h := float32(40)
					if i == c.n.Get()-1 {
						h = c.last.Get()
					}
					return style.Height(h)
				})).Children(func() { Textf("Message %d", i) })
			}).Style(laFlat, style.Grow(1)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			Box().Style(style.Dynamic(func() style.Attr { return style.Height(c.below.Get()) }))
		})
	}, 300, 400)
	return c
}

// lastEnd returns where the last row ends, 0 if it is not made.
func (c *chatFollow) lastEnd() float32 {
	r, _ := rowBox(c.l, c.l.v.n-1)
	return r.Y + r.H
}

// The list gets shorter (a composer below grows): no rows were added, yet
// the end shows at once.
func TestListFollowEndAsTheListGetsShorter(t *testing.T) {
	c := newChatFollow()
	if e := c.lastEnd(); e != 400 {
		t.Fatalf("at first the last row ends at %v", e)
	}
	c.below.Set(100)
	c.tt.Frame()
	if e := c.lastEnd(); e != 300 {
		t.Errorf("list 100 shorter: the last row ends at %v, want 300 (it is hidden under the composer)", e)
	}
}

// The window gets shorter: the end shows at once.
func TestListFollowEndAsTheWindowGetsShorter(t *testing.T) {
	c := newChatFollow()
	c.tt.Resize(300, 340)
	if e := c.lastEnd(); e != 340 {
		t.Errorf("window 60 shorter: the last row ends at %v, want 340 (%v to go)", e, c.l.v.lagFrom)
	}
}

// The last row shrinks back while the list glides: the rows above it stay
// where they show, then go down to their place.
func TestListFollowGlideLastRowShrinks(t *testing.T) {
	c := newChatFollow()
	c.last.Set(300)
	c.tt.Frame()
	c.tt.Advance(50 * time.Millisecond)
	before, _ := rowBox(c.l, 28)
	c.last.Set(40)
	c.tt.Advance(time.Millisecond)
	if after, _ := rowBox(c.l, 28); after.Y > before.Y+1 {
		t.Errorf("the last row shrank back: the row above it jumped down from %v to %v (%v to go)", before.Y, after.Y, c.l.v.lagFrom)
	}
	c.tt.Advance(2 * time.Second)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after the glide, the last row ends at %v", e)
	}
	// From rest, by most of the view: the rows coming into view as the
	// list glides are made once.
	c.last.Set(300)
	c.tt.Frame()
	c.tt.Advance(2 * time.Second)
	clear(c.made)
	c.last.Set(40)
	for k := 0; k < 100 && (k == 0 || c.tt.FrameRequested()); k++ {
		c.tt.Frame()
	}
	for i, n := range c.made {
		if n > 1 {
			t.Errorf("gliding down, the list made row %d %d times", i, n)
		}
	}
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after the glide down, the last row ends at %v", e)
	}
}

// The last row is removed while the list glides (a typing indicator
// goes): with the row it measured from gone, the list shows its rows in
// place, not below by what was left of the glide.
func TestListFollowGlideLastRowRemoved(t *testing.T) {
	c := newChatFollow()
	reactive.Batch(func() { c.n.Set(31); c.last.Set(200) })
	c.tt.Frame()
	c.tt.Advance(50 * time.Millisecond)
	reactive.Batch(func() { c.n.Set(30); c.last.Set(40) })
	c.tt.Advance(time.Millisecond)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("the last row went: the row above it ends at %v, want 400 (%v to go)", e, c.l.v.lagFrom)
	}
}

// A row that is not the last grows while the list follows its end, as a
// reply streams in above a row that stays (a typing indicator): a row in
// view moves the end down as it grows, so the end glides there; a row
// above the view moves nothing in view, so the end shows at once.
func TestListFollowGlideRowAboveLastGrows(t *testing.T) {
	for _, tc := range []struct {
		name   string
		row    int
		glides bool
	}{{"in view", 9, true}, {"above the view", 0, false}} {
		t.Run(tc.name, func(t *testing.T) {
			grow := NewSignal[float32](40)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				Column().Style(style.Height(style.Fill)).Children(func() {
					l = List(ints(11), self, func(i int, r ListRow) {
						Box().Style(style.Dynamic(func() style.Attr {
							h := float32(40)
							if i == tc.row {
								h = grow.Get()
							}
							return style.Height(h)
						})).Children(func() { Textf("Message %d", i) })
					}).Style(laFlat, style.Grow(1)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				})
			}, 300, 400)
			tt.Frame()
			grow.Set(120)
			var ends []float32
			for range 150 {
				tt.Advance(16 * time.Millisecond)
				end, _, _ := lastRowEnd(l)
				ends = append(ends, end)
			}
			if !tc.glides {
				if ends[0] != 400 {
					t.Errorf("the row grew above the view: the last row ends at %v at once, want 400", ends[0])
				}
				return
			}
			moving, largest := 0, float32(0)
			for i := 1; i < len(ends); i++ {
				if d := ends[i-1] - ends[i]; d > 0.5 {
					moving++
					largest = max(largest, d)
				}
			}
			if moving < 5 || largest > 20 {
				t.Errorf("the row grew in view: the last row ends at %v on the frame it grew, moving in %d frames, largest step %.0f; want more than 5 frames, steps of 20 or less", ends[0], moving, largest)
			}
			if ends[len(ends)-1] != 400 {
				t.Errorf("after the glide, the last row ends at %v, want 400", ends[len(ends)-1])
			}
		})
	}
}

// Rows keep coming to a list following its end: each layout measures the
// rows at the end and those that came, not every row since it started.
func TestListFollowGlideMeasuresTheEndAlone(t *testing.T) {
	c := newChatFollow()
	for range 100 {
		c.n.Set(c.n.Peek() + 1)
		c.tt.Frame()
		c.tt.Advance(time.Second)
	}
	// 10 rows fill the view; one came in the last layout.
	if got := c.l.v.n - c.l.v.endsFrom; got > 11 {
		t.Errorf("after 100 rows came one by one, a layout measures %d rows at the end, want 11 at most", got)
	}
}

// A list that drops its oldest row as one comes, as a log of so many
// lines does, glides to its end: where its rows fit the view too, whose
// first row, the one it measured from, is the one that goes.
func TestListFollowGlideFirstRowDropped(t *testing.T) {
	for _, rows := range []int{5, 10, 12} {
		first := NewSignal(0)
		items := NewMemoFunc(func() []int { return ints(first.Get() + rows)[first.Get():] }, nil)
		var l *ListElement[int, int]
		tt := NewTester(func() {
			Column().Style(style.Height(style.Fill)).Children(func() {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Height(40)).Children(func() { Textf("Line %d", i) })
				}).Style(laFlat, style.Grow(1), style.Justify(style.End)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			})
		}, 300, 400)
		tt.Frame()
		first.Set(1)
		tt.Frame()
		if end, _, _ := lastRowEnd(l); end != 440 {
			t.Errorf("%d rows: on the frame one came as the first went, the last row ends at %v, want 440, about to glide", rows, end)
		}
		tt.Advance(2 * time.Second)
		if end, _, _ := lastRowEnd(l); end != 400 {
			t.Errorf("%d rows: after the glide, the last row ends at %v, want 400", rows, end)
		}
	}
}

// The user scrolls toward the end, less than is left of a glide: the list
// still follows its end.
func TestListFollowGlideScrolledTowardTheEnd(t *testing.T) {
	c := newChatFollow()
	reactive.Batch(func() { c.n.Set(31); c.last.Set(200) })
	c.tt.Frame()
	c.tt.MoveTo(Point{100, 100})
	c.tt.Scroll(Point{100, 100}, 0, 20)
	if !c.l.v.following {
		t.Errorf("scrolling toward the end during the glide stopped following it (at the end %v)", c.l.v.atEnd)
	}
	c.tt.Advance(2 * time.Second)
	c.n.Set(32)
	c.tt.Frame()
	c.tt.Advance(2 * time.Second)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after a row came, the last row ends at %v, want 400", e)
	}
}

// A list following its end that cannot scroll, in containers sizing it
// otherwise than by growing, never glides.
func TestListFollowGlideStaticContainers(t *testing.T) {
	for _, kind := range []string{"row", "max height", "grid", "wrap"} {
		t.Run(kind, func(t *testing.T) {
			var l *ListElement[int, int]
			list := func() *ListElement[int, int] {
				l = List(ints(30), self, func(i int, r ListRow) {
					Box().Style(style.Height(40)).Children(func() { Textf("M %d", i) })
				}).Style(laFlat).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				return l
			}
			tt := NewTester(func() {
				switch kind {
				case "row":
					Row().Style(style.Height(style.Fill)).Children(func() { list().Style(style.Grow(1)) })
				case "max height":
					Column().Children(func() { list().Style(style.MaxHeight(300)) })
				case "grid":
					Box().Style(style.Columns(style.Repeat(1, style.Fr(1))), style.Height(style.Fill)).Children(func() {
						list().Style(style.Height(300))
					})
				case "wrap":
					Row().Style(style.Wrap(true)).Children(func() {
						list().Style(style.Height(300), style.Width(200))
						Box().Style(style.Width(150), style.Height(50))
					})
				}
			}, 300, 400)
			for f := range 5 {
				tt.Frame()
				if l.v.lagFrom != 0 {
					t.Errorf("frame %d: a list that does not move glides, %v to go", f, l.v.lagFrom)
				}
			}
		})
	}
}

// A list following its end as replies stream into its last row, rows
// coming every so often, shows its end in every frame, its rows one after
// another, and rests once the replies stop.
func TestListFollowGlideStreams(t *testing.T) {
	for _, tc := range []struct {
		name    string
		n       int
		justify style.Alignment
		header  bool
	}{{"many", 30, style.Start, false}, {"few at the end", 2, style.End, false}, {"few at the start", 2, style.Start, false}, {"headers", 30, style.Start, true}} {
		t.Run(tc.name, func(t *testing.T) {
			n, last := NewSignal(tc.n), NewSignal[float32](20)
			items := NewMemoFunc(func() []int { return ints(n.Get()) }, nil)
			header := func(i int) bool { return i%7 == 0 }
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(40)
						if tc.header && header(i) {
							h = 24
						}
						if i == n.Get()-1 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("M %d", i) })
				}).Style(laFlat, style.Grow(1)).Style(style.Justify(tc.justify)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				if tc.header {
					l.Header(header)
				}
			}, 300, 400)
			for f := range 200 {
				if f%25 == 24 {
					reactive.Batch(func() { n.Set(n.Peek() + 1); last.Set(20) })
				} else if f < 150 {
					last.Set(last.Peek() + 7)
				}
				tt.Frame()
				if !l.v.atEnd || !l.v.following {
					t.Fatalf("frame %d: at the end %v, following %v", f, l.v.atEnd, l.v.following)
				}
				if tc.header {
					continue
				}
				first, end := l.Visible()
				prev, _ := rowBox(l, first)
				for i := first + 1; i < end; i++ {
					r, ok := rowBox(l, i)
					if d := r.Y - (prev.Y + prev.H); !ok || abs32(d) > 0.01 {
						t.Fatalf("frame %d: row %d at %v after %v", f, i, r, prev)
					}
					prev = r
				}
			}
			tt.Advance(3 * time.Second)
			if r, _ := rowBox(l, n.Peek()-1); r.Y+r.H != 400 && (tc.justify == style.End || tc.n > 8) {
				t.Errorf("rested: the last row ends at %v", r.Y+r.H)
			}
			if tt.FrameRequested() {
				t.Error("frames go on once at rest")
			}
		})
	}
}

// A list following its end with a FollowAnimation leaves the rows that do
// not change where they show on the frame its content changes, then
// glides them to their place: the rows fit it, or overflow it, or stop
// overflowing it, and the list is as tall as its content.
func TestListFollowGlideKeepsRowsThatStay(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     int
		from, to float32 // the last row's height before and after
		add      bool    // a row of height to comes after the last
		justify  style.Alignment
		glide    float32 // how far the row that stays moves, once settled
		// hug, when set, makes the list as tall as its content, up to hug
		// when it is above 0, in a column under a title.
		hug float32
	}{
		{"fit start grow", 3, 40, 100, false, style.Start, 0, 0},
		{"fit start add", 3, 40, 40, true, style.Start, 0, 0},
		{"fit end grow", 3, 40, 100, false, style.End, -60, 0},
		{"fit center grow", 3, 40, 100, false, style.Center, -30, 0},
		{"start to overflow", 9, 40, 100, false, style.Start, -20, 0},
		{"overflow grow", 20, 40, 100, false, style.Start, -60, 0},
		{"overflow add", 20, 40, 40, true, style.Start, -40, 0},
		{"overflow to fit", 10, 300, 40, false, style.Start, 260, 0},
		{"overflow to fit, far", 5, 500, 40, false, style.Start, 260, 0},
		{"hug start grow", 3, 44, 66, false, style.Start, 0, -1},
		{"hug start add", 3, 44, 44, true, style.Start, 0, -1},
		{"hug end grow", 3, 44, 66, false, style.End, 0, -1},
		{"hug center grow", 3, 44, 66, false, style.Center, 0, -1},
		{"hug start shrink", 3, 88, 44, false, style.Start, 0, -1},
		{"hug end shrink", 3, 88, 44, false, style.End, 0, -1},
		{"hug to its max height", 3, 44, 110, false, style.Start, -34, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, last := NewSignal(tc.rows), NewSignal(tc.from)
			items := NewMemoFunc(func() []int { return ints(n.Get()) }, nil)
			var l *ListElement[int, int]
			list := func() *ListElement[int, int] {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(40)
						if tc.hug != 0 {
							h = 44
						}
						if i == n.Get()-1 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Justify(tc.justify)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				return l
			}
			tt := NewTester(func() {
				if tc.hug == 0 {
					Column().Style(style.Height(style.Fill)).Children(func() { list().Style(style.Grow(1)) })
					return
				}
				Column().Style(style.Height(style.Fill), style.Padding(14), style.Gap(10)).Children(func() {
					Text("Chat")
					Box().Children(func() {
						s := style.Of(style.Gap(8), style.Padding(10))
						if tc.hug > 0 {
							s = style.Of(s, style.MaxHeight(tc.hug))
						}
						list().Style(s)
					})
				})
			}, 300, 400)
			stay := tc.rows - 2
			before, _ := rowBox(l, stay)
			reactive.Batch(func() {
				if tc.add {
					n.Set(n.Peek() + 1)
				}
				last.Set(tc.to)
			})
			tt.Frame()
			if r, _ := rowBox(l, stay); r.Y != before.Y {
				t.Errorf("on the frame the content changed, row %d moved from %v to %v (%v to go)", stay, before.Y, r.Y, l.v.lagFrom)
			}
			tt.Advance(50 * time.Millisecond)
			mid, _ := rowBox(l, stay)
			if moved := mid.Y - before.Y; tc.glide == 0 && moved != 0 || tc.glide != 0 && (moved*tc.glide <= 0 || abs32(moved) >= abs32(tc.glide)) {
				t.Errorf("into the glide, row %d is at %v: want it on its way from %v by %v", stay, mid.Y, before.Y, tc.glide)
			}
			tt.Advance(2 * time.Second)
			if r, _ := rowBox(l, stay); abs32(r.Y-(before.Y+tc.glide)) > 0.01 {
				t.Errorf("after the glide, row %d is at %v, want %v", stay, r.Y, before.Y+tc.glide)
			}
			if r, _ := rowBox(l, n.Peek()-1); tc.rows > 9 && r.Y+r.H != 400 {
				t.Errorf("after the glide, the last row ends at %v, want 400", r.Y+r.H)
			}
			if !l.v.following {
				t.Error("the list stopped following its end")
			}
		})
	}
}

// A list as tall as its content, whose last row grows in every frame as a
// reply streams in, keeps the rows above it where they are.
func TestListFollowGlideHugStreams(t *testing.T) {
	last := NewSignal[float32](44)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill), style.Padding(14), style.Gap(10)).Children(func() {
			// As high on every system, whose fonts' lines differ: the rows
			// still fit after the last line streams in.
			Text("Chat").Style(style.Height(16))
			Box().Children(func() {
				l = List(ints(3), self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(44)
						if i == 2 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Gap(8), style.Padding(10)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			})
		})
	}, 300, 400)
	before, _ := rowBox(l, 1)
	for k := range 8 {
		last.Set(last.Peek() + 22)
		tt.Frame()
		if r, _ := rowBox(l, 1); r.Y != before.Y {
			t.Fatalf("line %d: row 1 moved from %v to %v (%v to go)", k+1, before.Y, r.Y, l.v.lagFrom)
		}
	}
}

// A list as high as its rows, in a box as high as what it holds, takes
// their height once it measured them, in its first frame, and follows
// them as they grow and shrink.
func TestListAsHighAsItsRows(t *testing.T) {
	last := NewSignal[float32](44)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			Box().Children(func() {
				l = List(ints(3), self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(44)
						if i == 2 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Gap(8)).RowStyle(laFlat)
			})
		})
	}, 300, 400)
	for _, h := range []float32{44, 100, 60} {
		last.Set(h)
		tt.Frame()
		if got, want := l.Bounds().H, 44*2+h+16; got != want {
			t.Errorf("the last row %v high: the list is %v high, want %v", h, got, want)
		}
		if first, _ := l.Visible(); first != 0 {
			t.Errorf("the last row %v high: the list shows from row %d", h, first)
		}
	}
}

func TestFollowGrowingBodyAboveFooter(t *testing.T) {
	for _, tc := range []struct {
		name   string
		resume bool
	}{{"following", false}, {"resume", true}} {
		t.Run(tc.name, func(t *testing.T) {
			height := NewSignal[float32](40)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(ints(30), self, func(i int, _ ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						if i == 28 {
							return style.Height(height.Get())
						}
						return style.Height(40)
					}))
				}).Style(laFlat, style.Height(400)).RowStyle(laFlat).FollowEnd().FollowAnimation(Animation{Duration: 200 * time.Millisecond, Ease: Linear})
			}, 300, 400)
			defer tt.Close()
			if tc.resume {
				l.ScrollBy(-150)
				tt.Frame()
				l.ScrollBy(200)
				tt.Frame()
			}
			top := func() float32 { r, _ := rowBox(l, 28); return r.Y }
			before := top()
			height.Set(66)
			tt.Frame()
			first := top()
			tt.Advance(80 * time.Millisecond)
			mid := top()
			tt.Advance(300 * time.Millisecond)
			last := top()
			if first != before || mid >= first || mid <= last || last != before-26 {
				t.Fatalf("body top: %v -> %v -> %v -> %v", before, first, mid, last)
			}
		})
	}
}

// 新消息连续到达时，下一帧只从当前视口起点继续跟底。
func TestListFollowAnchorAdvances(t *testing.T) {
	c := newChatFollow()
	defer c.tt.Close()
	for n := 31; n <= 90; n++ {
		c.n.Set(n)
		c.tt.Frame()
	}
	v := c.l.v
	if v.ends.fromRow != 80 || v.endsFrom < 79 {
		t.Fatalf("90 rows, 10 in view: anchor %d, measured from %d", v.ends.fromRow, v.endsFrom)
	}
}

func TestListPinStart(t *testing.T) {
	for _, scenario := range []string{"grow", "overflow", "finish", "prepend", "next", "drag", "history", "disabled", "missing", "end"} {
		t.Run(scenario, func(t *testing.T) {
			rows := NewSignalFunc(ints(22), nil)
			key := NewSignal(-1)
			height := NewSignal[float32](0)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(rows, self, func(i int, _ ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						if i == 21 {
							return style.Height(height.Get())
						}
						return style.Height(40)
					}))
				}).Style(laFlat, style.Height(400), style.Padding(12, 0, 28), style.Gap(4)).RowStyle(laFlat).EstimatedRowHeight(40).FollowEnd().FollowAnimation(Smooth)
				if scenario != "history" {
					l.PinStart(func() (int, bool) { k := key.Get(); return k, k >= 0 })
				}
			}, 300, 400)
			defer tt.Close()
			frame := func() { tt.frameAt(tt.now.Add(time.Second / 60)) }
			top := func(i int) float32 {
				t.Helper()
				r, ok := rowBox(l, i)
				if !ok {
					t.Fatalf("row %d missing", i)
				}
				return r.Y
			}
			pinned := func(i int) {
				t.Helper()
				if y := top(i); y != 12 {
					t.Fatalf("row %d at %v, want 12", i, y)
				}
			}
			if scenario == "history" || scenario == "missing" || scenario == "disabled" {
				if scenario == "missing" {
					key.Set(456)
				}
				height.Set(40)
				for range 50 {
					frame()
				}
				if y := top(21); y != 332 || !l.AtEnd() {
					t.Fatalf("history end %v atEnd %v", y, l.AtEnd())
				}
				return
			}
			anim := Animation{Duration: 200 * time.Millisecond, Ease: Linear}
			key.Set(20)
			l.ScrollTo(20, style.Start, anim)
			for range 20 {
				frame()
			}
			pinned(20)
			for h := float32(4); h <= 160; h += 4 {
				height.Set(h)
				frame()
				pinned(20)
				if !l.AtEnd() {
					t.Fatalf("short answer %v not at end", h)
				}
			}
			switch scenario {
			case "grow":
				off, total, view := l.v.bar()
				if total-view != off {
					t.Fatalf("range %v != offset %v", total-view, off)
				}
			case "overflow":
				for h := float32(164); h <= 480; h += 4 {
					height.Set(h)
					frame()
					pinned(20)
					if l.AtEnd() != (h <= 316) {
						t.Fatalf("height %v end=%v", h, l.AtEnd())
					}
				}
			case "finish":
				for range 30 {
					frame()
					pinned(20)
					if top(21) != 56 {
						t.Fatal("reply moved")
					}
				}
			case "prepend":
				rows.Set(append([]int{-3, -2, -1}, ints(22)...))
				frame()
				pinned(23)
			case "next":
				prev := top(20)
				reactive.Batch(func() { rows.Set(ints(24)); key.Set(22); l.ScrollTo(22, style.Start, anim) })
				mid := false
				for range 20 {
					frame()
					if r, ok := rowBox(l, 20); ok {
						if r.Y > prev+0.01 {
							t.Fatalf("backwards %v -> %v", prev, r.Y)
						}
						prev = r.Y
					}
					if r, ok := rowBox(l, 22); ok && r.Y > 12 && r.Y < 215 {
						mid = true
					}
				}
				pinned(22)
				if !mid {
					t.Fatal("no intermediate frame")
				}
			case "drag":
				height.Set(650)
				frame()
				tt.FingerDown(Point{100, 300})
				tt.FingerMove(Point{100, 260})
				tt.FingerMove(Point{100, 220})
				tt.Advance(200 * time.Millisecond)
				tt.FingerUp(Point{100, 220})
				y := top(21)
				height.Set(750)
				for range 20 {
					frame()
				}
				if y >= 56 || top(21) != y {
					t.Fatalf("drag %v -> %v", y, top(21))
				}
			case "end":
				l.ScrollBy(-40)
				frame()
				if y := top(21); y != 96 || l.AtEnd() {
					t.Fatalf("last row already visible at %v, but AtEnd = %v", y, l.AtEnd())
				}
				l.ScrollToEnd()
				frame()
				pinned(20)
				if !l.AtEnd() || l.ScrollBy(40) {
					t.Fatal("did not reach the scroll end")
				}
			}
		})
	}
}

func TestListPinStartScrollToEnd(t *testing.T) {
	const duration = 256 * time.Millisecond
	anim := Animation{Duration: duration, Ease: Linear}
	for _, tc := range []struct {
		name          string
		animated      bool
		initialHeight float32
		grow          float32
		appendAt      int
		wantReplyTop  float32
	}{
		{name: "short immediate", initialHeight: 80, wantReplyTop: 56},
		{name: "long immediate", initialHeight: 440, wantReplyTop: -68},
		{name: "short animated", animated: true, initialHeight: 80, wantReplyTop: 56},
		{name: "long animated", animated: true, initialHeight: 440, wantReplyTop: -68},
		{name: "grows during glide", animated: true, initialHeight: 80, grow: 440, wantReplyTop: -68},
		{name: "appends on landing frame", animated: true, initialHeight: 280, appendAt: 15, wantReplyTop: -32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, pin := NewSignalFunc(ints(22), nil), NewSignal(20)
			reply, nextReply := NewSignal(tc.initialHeight), NewSignal[float32](80)
			var list *ListElement[int, int]
			tt := NewTester(func() {
				list = List(rows, self, func(i int, _ ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						switch i {
						case 21:
							return style.Height(reply.Get())
						case 22:
							return style.Height(120)
						case 24:
							return style.Height(nextReply.Get())
						}
						return style.Height(40)
					}))
				}).Style(laFlat, style.Height(400), style.Padding(12, 0, 28), style.Gap(4)).RowStyle(laFlat).
					EstimatedRowHeight(40).FollowEnd().FollowAnimation(anim).PinStart(func() (int, bool) { return pin.Get(), true })
			}, 300, 400)
			defer tt.Close()
			top := func(i int) float32 {
				t.Helper()
				row, ok := rowBox(list, i)
				if !ok {
					t.Fatalf("row %d not shown", i)
				}
				return row.Y
			}
			checkEnd := func(i int, wantTop float32) {
				t.Helper()
				off, total, view := list.v.bar()
				if got := top(i); !list.AtEnd() || abs32(got-wantTop) > 0.01 || abs32(float32(off-total+view)) > 0.01 {
					t.Fatalf("row %d top=%v (want %v), atEnd=%v, scrollbar=%v/%v", i, got, wantTop, list.AtEnd(), off, total-view)
				}
			}

			list.ScrollTo(20, style.Start)
			tt.Frame()
			list.ScrollBy(-160)
			tt.Frame()
			if list.AtEnd() {
				t.Fatal("scrolling up did not leave the end")
			}
			if tc.animated {
				list.ScrollToEnd(anim)
				previous := top(21)
				for frame := range 40 {
					if frame == 7 && tc.grow != 0 {
						reply.Set(tc.grow)
					}
					if tc.appendAt > 0 && frame == tc.appendAt {
						rows.Set(ints(23))
					}
					tt.Frame()
					y := top(21)
					if step := previous - y; step < -0.01 || step > 28 || frame == 0 && (step == 0 || list.AtEnd()) {
						t.Fatalf("frame %d: reply jumped or did not start: %v → %v, atEnd=%v", frame, previous, y, list.AtEnd())
					}
					previous = y
				}
			} else {
				list.ScrollToEnd()
				tt.Frame()
			}
			checkEnd(21, tc.wantReplyTop)

			// 回底后，从预留空间过渡到长回复的真实尾部，并跟随追加行。
			reply.Set(480)
			tt.Advance(time.Second)
			want := float32(-108)
			if tc.appendAt > 0 {
				want -= 124
			}
			checkEnd(21, want)
			rows.Set(ints(23))
			tt.Advance(time.Second)
			checkEnd(22, 252)

			list.ScrollBy(-100)
			tt.Frame()
			before := top(21)
			reply.Set(520)
			tt.Advance(time.Second)
			if y := top(21); y != before || list.AtEnd() {
				t.Fatalf("followed after scrolling up: %v → %v, atEnd=%v", before, y, list.AtEnd())
			}

			list.ScrollToEnd()
			tt.Frame()
			checkEnd(22, 252)
			reactive.Batch(func() { rows.Set(ints(25)); pin.Set(23); list.ScrollTo(23, style.Start, anim) })
			tt.Advance(time.Second)
			checkEnd(23, 12)
			nextReply.Set(480)
			tt.Advance(time.Second)
			if y := top(23); y != 12 || list.AtEnd() {
				t.Fatalf("new pin moved during streaming: %v, atEnd=%v", y, list.AtEnd())
			}
		})
	}
}

// 提问进入测量区后，实际行高替代估算值，落地时不应再跳一帧。
func TestListPinStartMeasuredLanding(t *testing.T) {
	for _, tc := range []struct {
		name  string
		close bool
	}{{"keyboard", false}, {"retract", true}} {
		t.Run(tc.name, func(t *testing.T) {
			rows := NewSignalFunc(ints(30), nil)
			pin := NewSignal(false)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(rows, self, func(i int, _ ListRow) {
					if i == 30 {
						Box().Style(style.Width(style.Fill), style.Height(170), style.Background(style.RGB(255, 0, 0))).Children(func() { Text("first\nsecond\nthird\nfourth\nfifth\nsixth").Style(style.MaxLines(4)) })
						return
					}
					Box().Style(style.Height(float32(26 + 15*(i%4))))
				}).Style(laFlat, style.Height(style.Fill), style.Padding(16, 0, 130), style.Gap(12)).RowStyle(laFlat).FollowEnd().PinStart(func() (int, bool) { return 30, pin.Get() })
			}, 390, 844)
			defer tt.Close()
			tt.SetInsets(24, 0, 24, 0)
			l.ScrollBy(-600)
			tt.Frame()
			tt.SetInsets(24, 0, 300, 0)
			tt.Advance(time.Second)
			reactive.Batch(func() { rows.Set(ints(31)); pin.Set(true); l.ScrollTo(30, style.Start, Snappy) })
			prev := -1
			maxJump := 0
			landing := -1
			for i := range 110 {
				if tc.close && i < 15 {
					tt.e.setInsets(platform.Insets{Top: 24, Bottom: 300 - 276*float64(i+1)/15})
				}
				tt.frameAt(tt.now.Add(time.Second / 60))
				if i < 25 {
					continue
				}
				im := tt.Image()
				y := -1
				for j := 24; j < 544; j++ {
					if red(im.RGBAAt(260, j)) {
						y = j
						break
					}
				}
				if y < 0 {
					r, ok := rowBox(l, 30)
					t.Fatalf("frame %d missing row %v %v", i, r, ok)
				}
				if prev >= 0 {
					d := max(prev-y, y-prev)
					if d > maxJump {
						maxJump = d
						landing = i
					}
				}
				prev = y
			}
			t.Logf("final=%d largest late step=%d frame=%d", prev, maxJump, landing)
			if maxJump > 2 || prev != 40 {
				t.Fatal("late pin correction")
			}
		})
	}
}

// TestListPinStartSubpixelLanding checks that a long list settles at its pinned row.
func TestListPinStartSubpixelLanding(t *testing.T) {
	const last = 100000
	var list *ListElement[int, int]
	tt := NewTester(func() {
		list = List(ints(last+1), self, func(int, ListRow) {
			Box().Style(style.Height(40))
		}).Style(laFlat, style.Height(style.Fill), style.Gap(0)).RowStyle(laFlat).RowHeight(40).
			PinStart(func() (int, bool) { return last, true })
	}, 300, 400)
	defer tt.Close()
	list.ScrollToEnd()
	tt.Frame()
	list.ScrollBy(-0.125)
	tt.Frame()
	if row, ok := rowBox(list, last); !ok || row.Y != 0.125 || list.AtEnd() {
		t.Fatalf("before animated return: last row %v (shown %v), at end %v", row, ok, list.AtEnd())
	}
	list.ScrollToEnd(Smooth)
	tt.Advance(time.Second)
	if row, ok := rowBox(list, last); !ok || row.Y != 0 || !list.AtEnd() || tt.FrameRequested() {
		t.Fatalf("animated return did not settle: last row %v (shown %v), at end %v, frame requested %v", row, ok, list.AtEnd(), tt.FrameRequested())
	}
}
