package mobile

import (
	"testing"

	"github.com/VaalaCat/mygo/internal/mobile/wire"
	"github.com/VaalaCat/mygo/internal/platform"
)

func TestMobilePointerEventsCarryHostTimestamps(t *testing.T) {
	handler := &surfaceEvents{}
	s := newSurface(&window{h: handler})
	phases := [...]string{"down", "move", "up"}
	timestamps := [...]float64{12.5, 12.55, 12.6}
	for i := range phases {
		s.touch(&wire.TouchEvent{Pointer: 1, Phase: phases[i], Kind: "touch", Time: timestamps[i]})
	}
	if len(handler.events) != 8 {
		t.Fatalf("unexpected touch events: %+v", handler.events)
	}
	want := [...]struct {
		index int
		kind  platform.SurfaceEventKind
		phase int
	}{
		{0, platform.TouchDown, 0},
		{2, platform.PointerDown, 0},
		{3, platform.TouchMove, 1},
		{4, platform.PointerMove, 1},
		{5, platform.TouchUp, 2},
		{6, platform.PointerUp, 2},
	}
	for _, w := range want {
		event := handler.events[w.index]
		ts := timestamps[w.phase]
		if event.Kind != w.kind || event.TouchTime != ts || event.Time != ts*1000 {
			t.Fatalf("%s (%d) lost native event time: %+v", phases[w.phase], w.kind, event)
		}
	}
}

func TestTapAfterGesture(t *testing.T) {
	for _, tc := range []struct {
		name           string
		move, duration float64
		phase          string
		want           int
	}{{"scroll", 40, .15, "up", 1}, {"returned", -40, .15, "up", 1}, {"hold", 0, .6, "up", 1}, {"cancel", 0, .05, "cancel", 1}, {"double", 2, .05, "up", 2}} {
		t.Run(tc.name, func(t *testing.T) {
			h := &surfaceEvents{}
			s := newSurface(&window{h: h})
			send := func(phase string, y, at float64) {
				s.touch(&wire.TouchEvent{Kind: "touch", Pointer: 1, Phase: phase, X: 50, Y: y, Time: at})
			}
			send("down", 50, 10)
			send("move", 50+tc.move, 10.03)
			y := 50 + max(0, tc.move)
			send(tc.phase, y, 10+tc.duration)
			send("down", y, 10+tc.duration+.1)
			last := h.events[len(h.events)-1]
			if last.Kind != platform.PointerDown || last.Clicks != tc.want {
				t.Fatalf("next press: %d clicks, want %d", last.Clicks, tc.want)
			}
		})
	}
}
