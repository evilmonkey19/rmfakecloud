package hub

import (
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/messages"
)

func gotEvent(events <-chan struct{}, wait time.Duration) bool {
	select {
	case _, ok := <-events:
		return ok
	case <-time.After(wait):
		return false
	}
}

func TestSubscribersGetTheSyncsOfTheirUser(t *testing.T) {
	h := NewHub()
	first, stopFirst := h.Subscribe("ana")
	defer stopFirst()
	second, stopSecond := h.Subscribe("ana")
	defer stopSecond()
	other, stopOther := h.Subscribe("bob")
	defer stopOther()

	for name, notify := range map[string]func(){
		"sync 1.5":         func() { h.NotifySync("ana", "tablet") },
		"old sync, added":  func() { h.Notify("ana", "tablet", DocumentNotification{ID: "x"}, messages.DocAddedEvent) },
		"old sync, delete": func() { h.Notify("ana", "tablet", DocumentNotification{ID: "x"}, messages.DocDeletedEvent) },
	} {
		notify()
		if !gotEvent(first, time.Second) || !gotEvent(second, time.Second) {
			t.Errorf("%s: a subscriber got no event", name)
		}
	}
	if gotEvent(other, 50*time.Millisecond) {
		t.Error("another user got the event")
	}
}
