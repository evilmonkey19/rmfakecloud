package integrations

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddvk/rmfakecloud/internal/model"
)

func TestConnectionLocalfs(t *testing.T) {
	dir := t.TempDir()
	if err := TestConnection(model.IntegrationConfig{Provider: LocalfsProvider, Path: dir}); err != nil {
		t.Fatalf("expected temp dir to pass: %v", err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: LocalfsProvider, Path: filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("expected missing path to fail")
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: LocalfsProvider, Path: file}); err == nil {
		t.Fatal("expected file path to fail")
	}
	if err := TestConnection(model.IntegrationConfig{Provider: LocalfsProvider}); err == nil {
		t.Fatal("expected empty path to fail")
	}
}

func TestConnectionICS(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/calendar.ics":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n"))
		case "/html":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>not a calendar</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	if err := TestConnection(model.IntegrationConfig{Provider: IcsProvider, Address: server.URL + "/calendar.ics"}); err != nil {
		t.Fatalf("expected valid calendar to pass: %v", err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: IcsProvider, Address: server.URL + "/html"}); err == nil || !strings.Contains(err.Error(), "not an ICS") {
		t.Fatalf("expected non-calendar error, got %v", err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: IcsProvider, Address: server.URL + "/missing"}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("expected HTTP status error, got %v", err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: IcsProvider, Address: "ftp://example.com/cal.ics"}); err == nil {
		t.Fatal("expected non-http URL to fail")
	}
}

func TestConnectionWebhook(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
		case "/method":
			w.WriteHeader(http.StatusMethodNotAllowed)
		case "/fail":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	for _, path := range []string{"/ok", "/method"} {
		if err := TestConnection(model.IntegrationConfig{Provider: WebhookProvider, Endpoint: server.URL + path}); err != nil {
			t.Fatalf("%s: unexpected error: %v", path, err)
		}
	}
	if err := TestConnection(model.IntegrationConfig{Provider: WebhookProvider, Endpoint: server.URL + "/fail"}); err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected 500 error, got %v", err)
	}
	if err := TestConnection(model.IntegrationConfig{Provider: WebhookProvider, Endpoint: "not a url"}); err == nil {
		t.Fatal("expected invalid endpoint to fail")
	}
}

func TestConnectionValidation(t *testing.T) {
	cases := []model.IntegrationConfig{
		{Provider: WebdavProvider},
		{Provider: WebdavProvider, Address: "ftp://example.com"},
		{Provider: FtpProvider},
		{Provider: DropboxProvider},
		{Provider: "unknown"},
	}
	for _, cfg := range cases {
		if err := TestConnection(cfg); err == nil {
			t.Errorf("expected error for %+v", cfg)
		}
	}
	// Missing localfs path has a specific message.
	if err := TestConnection(model.IntegrationConfig{Provider: LocalfsProvider}); err == nil || !strings.Contains(err.Error(), "path is required") {
		t.Fatalf("expected path error, got %v", err)
	}
}
