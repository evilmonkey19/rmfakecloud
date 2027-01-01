package ui

import (
	"testing"
	"time"
)

// ended tells if the stream ends within wait.
func ended(lines chan string, wait time.Duration) bool {
	timeout := time.After(wait)
	for {
		select {
		case _, ok := <-lines:
			if !ok {
				return true
			}
		case <-timeout:
			return false
		}
	}
}

func TestStreamEndsWithTheSession(t *testing.T) {
	server, _ := eventsServer(t)
	_, short, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(2*time.Second)))
	_, long, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(time.Hour)))
	if !ended(short, 4*time.Second) {
		t.Error("the stream outlives the session")
	}
	if ended(long, 200*time.Millisecond) {
		t.Error("a stream with a valid session ended")
	}
}

func TestStreamEndsAfterTheMaximumAge(t *testing.T) {
	if eventsMaxAge != time.Hour {
		t.Errorf("maximum age %v", eventsMaxAge)
	}
	defer func(old time.Duration) { eventsMaxAge = old }(eventsMaxAge)
	eventsMaxAge = 300 * time.Millisecond
	server, _ := eventsServer(t)
	_, lines, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, time.Now().Add(time.Hour)))
	if !ended(lines, 2*time.Second) {
		t.Error("the stream did not end")
	}
}
