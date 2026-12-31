package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/gin-gonic/gin"
)

type fakeUserStorer struct {
	users map[string]*model.User
}

func (f *fakeUserStorer) GetUsers() ([]*model.User, error) {
	out := make([]*model.User, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, copyUser(u))
	}
	return out, nil
}

func copyUser(u *model.User) *model.User {
	c := *u
	c.Integrations = append([]model.IntegrationConfig(nil), u.Integrations...)
	return &c
}

func (f *fakeUserStorer) GetUser(uid string) (*model.User, error) {
	u, ok := f.users[uid]
	if !ok {
		return nil, errors.New("not found")
	}
	return copyUser(u), nil
}

func (f *fakeUserStorer) RegisterUser(u *model.User) error {
	f.users[u.ID] = copyUser(u)
	return nil
}

func (f *fakeUserStorer) UpdateUser(u *model.User) error {
	f.users[u.ID] = copyUser(u)
	return nil
}

func (f *fakeUserStorer) RemoveUser(uid string) error {
	delete(f.users, uid)
	return nil
}

func newTestApp() (*ReactAppWrapper, *fakeUserStorer) {
	gin.SetMode(gin.TestMode)
	storer := &fakeUserStorer{users: map[string]*model.User{
		"demo": {
			ID:    "demo",
			Email: "demo@example.com",
			Integrations: []model.IntegrationConfig{
				{ID: "int-1", Provider: "webdav", Name: "Drive", Username: "u", Password: "secret-pass", Address: "https://dav.example.com/", Accesstoken: "secret-token"},
			},
		},
	}}
	return &ReactAppWrapper{userStorer: storer}, storer
}

func callHandler(t *testing.T, method, target string, body any, uid string, params gin.Params, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, &buf)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = params
	if uid != "" {
		c.Set(userIDContextKey, uid)
	}
	handler(c)
	c.Writer.WriteHeaderNow()
	return w
}

func TestListIntegrationsHidesSecrets(t *testing.T) {
	app, _ := newTestApp()
	w := callHandler(t, http.MethodGet, "/ui/api/integrations", nil, "demo", nil, app.listIntegrations)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "secret-pass") || strings.Contains(body, "secret-token") {
		t.Fatalf("secrets leaked in response: %s", body)
	}
	var list []integrationResponse
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || !list[0].HasPassword || !list[0].HasAccesstoken {
		t.Fatalf("unexpected response: %+v", list)
	}
	if list[0].Password != "" || list[0].Accesstoken != "" {
		t.Fatalf("secret fields not cleared: %+v", list[0])
	}
}

func TestCreateIntegrationValidationAndLocalNotice(t *testing.T) {
	app, _ := newTestApp()

	w := callHandler(t, http.MethodPost, "/ui/api/integrations", model.IntegrationConfig{Provider: "webdav", Address: "https://dav.example.com/"}, "demo", nil, app.createIntegration)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "name is required") {
		t.Fatalf("missing name: code=%d body=%s", w.Code, w.Body.String())
	}

	w = callHandler(t, http.MethodPost, "/ui/api/integrations", model.IntegrationConfig{Provider: "webdav", Name: "Bad", Address: "notaurl"}, "demo", nil, app.createIntegration)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "valid http(s) URL") {
		t.Fatalf("invalid address: code=%d body=%s", w.Code, w.Body.String())
	}

	w = callHandler(t, http.MethodPost, "/ui/api/integrations", model.IntegrationConfig{Provider: "localfs", Name: "Local", Path: "/tmp"}, "demo", nil, app.createIntegration)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), ".userprofile") {
		t.Fatalf("localfs notice: code=%d body=%s", w.Code, w.Body.String())
	}

	created := model.IntegrationConfig{Provider: "webdav", Name: " New ", Address: "https://dav.example.com/new/", Username: "user", Password: "new-secret"}
	w = callHandler(t, http.MethodPost, "/ui/api/integrations", created, "demo", nil, app.createIntegration)
	if w.Code != http.StatusOK {
		t.Fatalf("create: code=%d body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "new-secret") {
		t.Fatalf("create leaked secret: %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), `"Name":" New "`) {
		t.Fatalf("name was not trimmed: %s", w.Body.String())
	}
}

func TestUpdateIntegrationPreservesBlankSecret(t *testing.T) {
	app, storer := newTestApp()
	update := model.IntegrationConfig{Provider: "webdav", Name: "Drive renamed", Address: "https://dav.example.com/", Username: "u", Password: ""}
	w := callHandler(t, http.MethodPut, "/ui/api/integrations/int-1", update, "demo", gin.Params{{Key: "intid", Value: "int-1"}}, app.updateIntegration)
	if w.Code != http.StatusOK {
		t.Fatalf("update: code=%d body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "secret-pass") {
		t.Fatalf("update leaked secret: %s", w.Body.String())
	}
	got := storer.users["demo"].Integrations[0]
	if got.Password != "secret-pass" || got.Name != "Drive renamed" || got.ID != "int-1" {
		t.Fatalf("stored integration = %+v", got)
	}

	// Supplying a new password replaces it.
	update.Password = "replacement"
	w = callHandler(t, http.MethodPut, "/ui/api/integrations/int-1", update, "demo", gin.Params{{Key: "intid", Value: "int-1"}}, app.updateIntegration)
	if w.Code != http.StatusOK {
		t.Fatalf("update replacement: code=%d body=%s", w.Code, w.Body.String())
	}
	if got := storer.users["demo"].Integrations[0].Password; got != "replacement" {
		t.Fatalf("password = %q", got)
	}

	// Local filesystem still requires manual configuration.
	update.Provider = "localfs"
	update.Path = "/tmp"
	w = callHandler(t, http.MethodPut, "/ui/api/integrations/int-1", update, "demo", gin.Params{{Key: "intid", Value: "int-1"}}, app.updateIntegration)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), ".userprofile") {
		t.Fatalf("localfs update: code=%d body=%s", w.Code, w.Body.String())
	}
}

func TestUserValidationAndSelfDelete(t *testing.T) {
	app, _ := newTestApp()

	w := callHandler(t, http.MethodPost, "/ui/api/users", map[string]string{"userid": "new user", "email": "a@b.c", "newpassword": "pw"}, "", nil, app.createUser)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "may only contain") {
		t.Fatalf("invalid user id: code=%d body=%s", w.Code, w.Body.String())
	}

	w = callHandler(t, http.MethodPost, "/ui/api/users", map[string]string{"userid": "demo", "email": "a@b.c", "newpassword": "pw"}, "", nil, app.createUser)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "already exists") {
		t.Fatalf("duplicate user: code=%d body=%s", w.Code, w.Body.String())
	}

	w = callHandler(t, http.MethodPost, "/ui/api/users", map[string]string{"userid": "alice", "email": "alice@example.com", "newpassword": "pw"}, "", nil, app.createUser)
	if w.Code != http.StatusCreated {
		t.Fatalf("create user: code=%d body=%s", w.Code, w.Body.String())
	}

	w = callHandler(t, http.MethodDelete, "/ui/api/users/demo", nil, "demo", gin.Params{{Key: "userid", Value: "demo"}}, app.deleteUser)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "cannot delete your own account") {
		t.Fatalf("self delete: code=%d body=%s", w.Code, w.Body.String())
	}
}
