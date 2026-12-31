package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/screenshare"
	"github.com/gin-gonic/gin"
)

func getActiveShare(t *testing.T, app *ReactAppWrapper, uid string) map[string]interface{} {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/ui/api/screenshare/active", nil)
	c.Set(userIDContextKey, uid)
	app.screenshareActive(c)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body map[string]interface{}
	if err := jsonUnmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", w.Body.String(), err)
	}
	return body
}

func jsonUnmarshal(data []byte, out interface{}) error {
	return json.Unmarshal(data, out)
}

func TestScreenshareActiveReportsNoRoomAsOK(t *testing.T) {
	rooms := screenshare.NewRoomManager()
	app := &ReactAppWrapper{roomManager: rooms, cfg: &config.Config{}}

	body := getActiveShare(t, app, "alice")
	if active, _ := body["active"].(bool); active {
		t.Fatalf("active = true with no room: %v", body)
	}
	if _, ok := body["roomId"]; ok {
		t.Fatalf("roomId present with no active room: %v", body)
	}
}

func TestScreenshareActiveReportsNewestOwnedRoomOnly(t *testing.T) {
	rooms := screenshare.NewRoomManager()
	app := &ReactAppWrapper{roomManager: rooms, cfg: &config.Config{}}

	first := rooms.CreateRoom("alice", "tablet-1")
	second := rooms.CreateRoom("alice", "tablet-2")
	rooms.CreateRoom("bob", "tablet-3")

	body := getActiveShare(t, app, "alice")
	if active, _ := body["active"].(bool); !active {
		t.Fatalf("active = false with rooms: %v", body)
	}
	roomID, _ := body["roomId"].(string)
	if roomID != second.RoomID {
		t.Fatalf("roomId = %q, want newest %q (created %q first)", roomID, second.RoomID, first.RoomID)
	}
	clients, ok := body["clients"].([]interface{})
	if !ok || len(clients) != 1 {
		t.Fatalf("clients = %#v, want one owner", body["clients"])
	}

	rooms.DeleteRoom(second.RoomID)
	body = getActiveShare(t, app, "alice")
	if roomID, _ := body["roomId"].(string); roomID != first.RoomID {
		t.Fatalf("roomId after delete = %q, want %q", roomID, first.RoomID)
	}
}
