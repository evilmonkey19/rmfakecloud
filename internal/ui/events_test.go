package ui

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/app/hub"
	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

var eventsKey = []byte("test key")

func eventsServer(t *testing.T) (*httptest.Server, *hub.Hub) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := hub.NewHub()
	app := &ReactAppWrapper{cfg: &config.Config{JWTSecretKey: eventsKey}, h: h, prefix: "/assets"}
	router := gin.New()
	app.RegisterRoutes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server, h
}

func sessionToken(t *testing.T, uid, audience string, key []byte, expires time.Time) string {
	t.Helper()
	token, err := common.SignClaims(&WebUserClaims{UserID: uid, BrowserID: "browser", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(expires), Audience: []string{audience}}}, key)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// openEvents opens the stream of a user; lines gives what the server sends and is closed when the stream ends.
func openEvents(t *testing.T, server *httptest.Server, token string) (res *http.Response, lines chan string, closeTab func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/ui/api/events", nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	}
	got := make(chan *http.Response, 1)
	go func() {
		if r, err := http.DefaultClient.Do(req); err == nil {
			got <- r
		}
	}()
	select {
	case res = <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("no answer: the headers must be sent when the stream opens")
	}
	lines = make(chan string, 100)
	go func() {
		defer close(lines)
		defer res.Body.Close()
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	return res, lines, cancel
}

// nextEvent skips comments and returns the lines of one event.
func nextEvent(lines chan string, wait time.Duration) string {
	timeout := time.After(wait)
	var event []string
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return strings.Join(event, "\n")
			}
			if line == "" && len(event) > 0 {
				return strings.Join(event, "\n")
			}
			if line != "" && !strings.HasPrefix(line, ":") {
				event = append(event, line)
			}
		case <-timeout:
			return strings.Join(event, "\n")
		}
	}
}

func isSync(event string) bool {
	return strings.ReplaceAll(event, ": ", ":") == "event:sync\ndata:{}"
}

func TestEventsTellTheUserAboutASync(t *testing.T) {
	server, h := eventsServer(t)
	later := time.Now().Add(time.Hour)
	res, ana, _ := openEvents(t, server, sessionToken(t, "ana", WebUsage, eventsKey, later))
	_, bob, _ := openEvents(t, server, sessionToken(t, "bob", WebUsage, eventsKey, later))
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status %d, type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}
	h.NotifySync("ana", "tablet")
	if event := nextEvent(ana, time.Second); !isSync(event) {
		t.Errorf("event %q", event)
	}
	if event := nextEvent(bob, 100*time.Millisecond); event != "" {
		t.Errorf("another user got %q", event)
	}
}

func TestEventsNeedALogin(t *testing.T) {
	server, _ := eventsServer(t)
	res, err := http.Get(server.URL + "/ui/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status %d: %s", res.StatusCode, body)
	}
}
