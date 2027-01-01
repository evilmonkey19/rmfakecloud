package ui

import (
	"runtime"
	"testing"
	"time"
)

func TestClosedTabsLeaveNothingBehind(t *testing.T) {
	server, h := eventsServer(t)
	token := sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(time.Hour))
	h.NotifySync("ana", "tablet")
	before := runtime.NumGoroutine()
	for i := 0; i < 50; i++ {
		_, lines, closeTab := openEvents(t, server, token)
		closeTab()
		if !ended(lines, time.Second) {
			t.Fatal("the stream did not close")
		}
	}
	after := 0
	for i := 0; i < 40; i++ {
		if after = runtime.NumGoroutine(); after <= before+5 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("%d goroutines before, %d after", before, after)
}

// A busy stream ends too: events must not push the limits back.
func TestBusyStreamEndsWithTheSession(t *testing.T) {
	server, h := eventsServer(t)
	_, lines, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(2*time.Second)))
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				h.NotifySync("ana", "tablet")
			}
		}
	}()
	if !ended(lines, 4*time.Second) {
		t.Error("the stream outlives the session")
	}
}
