package app

import (
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/ui"
	"github.com/golang-jwt/jwt/v4"
)

// Browsers connect again as soon as their stream ends, also while the server stops.
func TestStopWhileBrowsersConnectAgain(t *testing.T) {
	cfg := &config.Config{Port: freePort(t), MQTTPort: freePort(t), DataDir: t.TempDir(), JWTSecretKey: []byte("test key")}
	app := NewApp(cfg)
	go app.Start()
	token, err := common.SignClaims(&ui.WebUserClaims{UserID: "ana", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), Audience: []string{ui.WebUsage}}}, cfg.JWTSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int32
	quit := make(chan struct{})
	defer close(quit)
	for i := 0; i < 20; i++ {
		go func() {
			for {
				select {
				case <-quit:
					return
				default:
				}
				req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+cfg.Port+"/ui/api/events", nil)
				req.AddCookie(&http.Cookie{Name: ".Authrmfakecloud", Value: token})
				res, err := http.DefaultClient.Do(req)
				if err != nil {
					time.Sleep(time.Millisecond)
					continue
				}
				opened.Add(1)
				io.Copy(io.Discard, res.Body)
				res.Body.Close()
			}
		}()
	}
	for deadline := time.Now().Add(3 * time.Second); opened.Load() < 20; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d streams open", opened.Load())
		}
	}
	start := time.Now()
	app.Stop()
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Errorf("stopping took %v", took)
	}
}
