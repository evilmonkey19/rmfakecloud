package ui

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEventsRefuseBadSessions(t *testing.T) {
	server, _ := eventsServer(t)
	later := time.Now().Add(time.Hour)
	for name, token := range map[string]string{
		"expired":       sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(-time.Minute)),
		"wrong key":     sessionToken(t, "ana", WebUsage, []byte("other key"), later),
		"not a browser": sessionToken(t, "ana", "api", eventsKey, later),
		"rubbish":       "x.y.z",
	} {
		res, _, closeTab := openEvents(t, server, token)
		if res.StatusCode != http.StatusUnauthorized || strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
			t.Errorf("%s: status %d, type %q", name, res.StatusCode, res.Header.Get("Content-Type"))
		}
		closeTab()
	}
}

func TestEventsAreNotCachedOrBuffered(t *testing.T) {
	server, h := eventsServer(t)
	res, lines, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(time.Hour)))
	if cache := res.Header.Get("Cache-Control"); !strings.Contains(cache, "no-store") && !strings.Contains(cache, "no-cache") {
		t.Errorf("Cache-Control %q", cache)
	}
	for i := 0; i < 3; i++ {
		h.NotifySync("ana", "tablet")
		if event := nextEvent(lines, time.Second); !isSync(event) {
			t.Fatalf("event %d: %q", i, event)
		}
	}
}

func TestEventsSayNothingAboutTheSender(t *testing.T) {
	server, h := eventsServer(t)
	_, lines, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(time.Hour)))
	h.NotifySync("ana", "secret-device")
	if event := nextEvent(lines, time.Second); strings.Contains(event, "secret") || !isSync(event) {
		t.Errorf("event %q", event)
	}
}
