package integrations

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ddvk/rmfakecloud/internal/model"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox"
	"github.com/dropbox/dropbox-sdk-go-unofficial/v6/dropbox/files"
)

// TestConnection verifies that the settings can reach the remote service
// without storing or sending any user document.
func TestConnection(cfg model.IntegrationConfig) error {
	switch cfg.Provider {
	case LocalfsProvider:
		if strings.TrimSpace(cfg.Path) == "" {
			return errors.New("path is required")
		}
		info, err := os.Stat(cfg.Path)
		if err != nil {
			return fmt.Errorf("cannot access directory: %w", err)
		}
		if !info.IsDir() {
			return errors.New("path is not a directory")
		}
		dir, err := os.Open(cfg.Path)
		if err != nil {
			return fmt.Errorf("cannot read directory: %w", err)
		}
		defer dir.Close()
		if _, err := dir.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("cannot read directory: %w", err)
		}
		return nil

	case WebdavProvider:
		if err := requireHTTPURL("address", cfg.Address); err != nil {
			return err
		}
		w := newWebDav(cfg)
		w.c.SetTimeout(15 * time.Second)
		_, err := w.List("root", 1)
		return err

	case FtpProvider:
		if strings.TrimSpace(cfg.Address) == "" {
			return errors.New("address is required")
		}
		ftp := newFTP(cfg)
		if err := ftp.ready(); err != nil {
			return err
		}
		defer ftp.client.Close()
		_, err := ftp.List("root", 1)
		return err

	case DropboxProvider:
		if strings.TrimSpace(cfg.Accesstoken) == "" {
			return errors.New("access token is required")
		}
		client := files.New(dropbox.Config{
			Token:  cfg.Accesstoken,
			Client: &http.Client{Timeout: 15 * time.Second},
		})
		_, err := client.ListFolder(&files.ListFolderArg{Path: "", Limit: 1})
		return err

	case WebhookProvider:
		if err := requireHTTPURL("endpoint", cfg.Endpoint); err != nil {
			return err
		}
		client := &http.Client{Timeout: 10 * time.Second}
		req, err := http.NewRequest(http.MethodHead, cfg.Endpoint, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("cannot reach webhook: %w", err)
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if resp.StatusCode >= 400 && resp.StatusCode != http.StatusMethodNotAllowed {
			return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
		}
		return nil

	case IcsProvider:
		if err := requireHTTPURL("calendar URL", cfg.Address); err != nil {
			return err
		}
		client := &http.Client{Timeout: 15 * time.Second}
		if cfg.Insecure {
			client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
		}
		resp, err := client.Get(cfg.Address)
		if err != nil {
			return fmt.Errorf("cannot fetch calendar: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("calendar returned HTTP %d", resp.StatusCode)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if err != nil {
			return fmt.Errorf("cannot read calendar: %w", err)
		}
		if !strings.Contains(string(body), "BEGIN:VCALENDAR") {
			return errors.New("response is not an ICS calendar")
		}
		return nil
	}
	return fmt.Errorf("unsupported provider %q", cfg.Provider)
}

func requireHTTPURL(field, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("%s is required", field)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be a valid http(s) URL", field)
	}
	return nil
}
