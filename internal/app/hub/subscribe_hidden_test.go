package hub

import (
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestStuckSubscriberDelaysNobody(t *testing.T) {
	h := NewHub()
	stuck, stopStuck := h.Subscribe("ana")
	defer stopStuck()
	busy, stopBusy := h.Subscribe("ana")
	defer stopBusy()

	start := time.Now()
	for i := 0; i < 500; i++ {
		h.NotifySync("ana", "tablet")
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("500 syncs took %v", took)
	}
	if !gotEvent(busy, time.Second) {
		t.Error("the other subscriber got no event")
	}
	time.Sleep(50 * time.Millisecond)
	pending := 0
	for gotEvent(stuck, 20*time.Millisecond) {
		pending++
	}
	if pending != 1 {
		t.Errorf("%d pending events, want 1", pending)
	}
	h.NotifySync("ana", "tablet")
	if !gotEvent(stuck, time.Second) {
		t.Error("no event after catching up")
	}
}

func TestOnlyChangesAreEvents(t *testing.T) {
	h := NewHub()
	events, stop := h.Subscribe("ana")
	defer stop()
	h.NotifyPasscodeReset("ana", "tablet", "Tablet", "id")
	h.NotifyScreenshare("ana", "tablet", map[string]string{"a": "b"})
	h.NotifyScreenshareRoomCreated("ana", "tablet", "room")
	if gotEvent(events, 100*time.Millisecond) {
		t.Error("an event without a change")
	}
}

func TestStoppedSubscribersAreForgotten(t *testing.T) {
	h := NewHub()
	before := runtime.NumGoroutine()
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			events, stop := h.Subscribe("ana")
			h.NotifySync("ana", "tablet")
			gotEvent(events, 10*time.Millisecond)
			stop()
			stop() // twice does no harm
		}()
	}
	wg.Wait()
	time.Sleep(50 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before+5 {
		t.Errorf("%d goroutines before, %d after", before, after)
	}
	if h.ClientCount() != 0 {
		t.Errorf("%d clients left", h.ClientCount())
	}
	h.NotifySync("ana", "tablet") // must not panic or block
	events, stop := h.Subscribe("ana")
	defer stop()
	h.NotifySync("ana", "tablet")
	if !gotEvent(events, time.Second) {
		t.Error("the hub stopped working")
	}
}
