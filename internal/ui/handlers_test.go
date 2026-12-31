package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/ddvk/rmfakecloud/internal/storage/fs"
	"github.com/gin-gonic/gin"
)

type fakeCodeGenerator struct {
	code     string
	validity time.Duration
}

func (f *fakeCodeGenerator) NewCode(string) (string, error) { return f.code, nil }
func (f *fakeCodeGenerator) CodeValidity() time.Duration    { return f.validity }

func newUITestApp(t *testing.T) (*ReactAppWrapper, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		DataDir:         t.TempDir(),
		CreateFirstUser: true,
		JWTSecretKey:    []byte("test-secret"),
	}
	store := fs.NewStorage(cfg)
	app := &ReactAppWrapper{
		cfg:           cfg,
		userStorer:    store,
		codeConnector: &fakeCodeGenerator{code: "abcdefgh", validity: 5 * time.Minute},
	}
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.GET("/info", app.serverInfo)
	r.POST("/login", app.login)
	r.POST("/register", app.register)
	r.GET("/connect/code", func(c *gin.Context) {
		c.Set(userIDContextKey, "alice")
		app.connectCode(c)
	})
	return app, r
}

func doJSON(t *testing.T, r http.Handler, method, path string, body any, remote string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if remote != "" {
		req.RemoteAddr = remote
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestFirstUserAndRegistrationRules(t *testing.T) {
	app, r := newUITestApp(t)

	w := doJSON(t, r, http.MethodGet, "/info", nil, "")
	if w.Code != http.StatusOK {
		t.Fatalf("info status = %d", w.Code)
	}
	var info map[string]bool
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if !info["firstUser"] || info["hasUsers"] || info["registrationOpen"] {
		t.Fatalf("unexpected initial info: %+v", info)
	}

	// The first login creates the administrator account.
	w = doJSON(t, r, http.MethodPost, "/login", map[string]string{"email": "alice", "password": "secret"}, "")
	if w.Code != http.StatusOK || w.Body.Len() == 0 {
		t.Fatalf("first login status = %d body=%q", w.Code, w.Body.String())
	}
	user, err := app.userStorer.GetUser("alice")
	if err != nil || user == nil || !user.IsAdmin {
		t.Fatalf("first user not created as admin: user=%+v err=%v", user, err)
	}
	if app.cfg.CreateFirstUser {
		t.Fatal("CreateFirstUser should be cleared after first login")
	}

	w = doJSON(t, r, http.MethodGet, "/info", nil, "")
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info["firstUser"] || !info["hasUsers"] {
		t.Fatalf("unexpected info after first user: %+v", info)
	}

	// Wrong password fails; unknown users are not auto-created once users exist.
	if w = doJSON(t, r, http.MethodPost, "/login", map[string]string{"email": "alice", "password": "wrong"}, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d", w.Code)
	}
	if w = doJSON(t, r, http.MethodPost, "/login", map[string]string{"email": "bob", "password": "secret"}, ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("unknown user status = %d", w.Code)
	}
	if _, err := app.userStorer.GetUser("bob"); err == nil {
		t.Fatal("bob should not have been created")
	}

	// Registration stays closed unless OPEN_REGISTRATION is set.
	if w = doJSON(t, r, http.MethodPost, "/register", map[string]string{"email": "carol", "password": "pw"}, "127.0.0.1:1234"); w.Code != http.StatusBadRequest {
		t.Fatalf("closed register status = %d", w.Code)
	}

	app.cfg.RegistrationOpen = true
	if w = doJSON(t, r, http.MethodPost, "/register", map[string]string{"email": "carol", "password": "pw"}, "203.0.113.5:1234"); w.Code != http.StatusForbidden {
		t.Fatalf("remote register status = %d", w.Code)
	}
	if w = doJSON(t, r, http.MethodPost, "/register", map[string]string{"email": "carol", "password": "pw"}, "127.0.0.1:1234"); w.Code != http.StatusOK {
		t.Fatalf("local register status = %d body=%q", w.Code, w.Body.String())
	}
	if w = doJSON(t, r, http.MethodPost, "/register", map[string]string{"email": "carol", "password": "pw"}, "127.0.0.1:1234"); w.Code != http.StatusBadRequest {
		t.Fatalf("duplicate register status = %d", w.Code)
	}
}

func TestConnectCodeReturnsServerExpiry(t *testing.T) {
	app, r := newUITestApp(t)
	user, err := model.NewUser("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.userStorer.RegisterUser(user); err != nil {
		t.Fatal(err)
	}

	w := doJSON(t, r, http.MethodGet, "/connect/code", nil, "")
	if w.Code != http.StatusOK {
		t.Fatalf("connect code status = %d body=%q", w.Code, w.Body.String())
	}
	var payload struct {
		Code      string `json:"code"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code != "abcdefgh" {
		t.Fatalf("code = %q", payload.Code)
	}
	expires, err := time.Parse(time.RFC3339Nano, payload.ExpiresAt)
	if err != nil {
		t.Fatalf("expiresAt %q: %v", payload.ExpiresAt, err)
	}
	delta := time.Until(expires)
	if delta < 4*time.Minute || delta > 6*time.Minute {
		t.Fatalf("expiry delta = %v", delta)
	}
}
