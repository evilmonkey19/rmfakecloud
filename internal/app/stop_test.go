package app

import (
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/ddvk/rmfakecloud/internal/common"
	"github.com/ddvk/rmfakecloud/internal/config"
	"github.com/ddvk/rmfakecloud/internal/ui"
	"github.com/golang-jwt/jwt/v4"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
}

func TestStopWithAnOpenStream(t *testing.T) {
	cfg := &config.Config{Port: freePort(t), MQTTPort: freePort(t), DataDir: t.TempDir(), JWTSecretKey: []byte("test key")}
	app := NewApp(cfg)
	go app.Start()

	token, err := common.SignClaims(&ui.WebUserClaims{UserID: "ana", RegisteredClaims: jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)), Audience: []string{ui.WebUsage}}}, cfg.JWTSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+cfg.Port+"/ui/api/events", nil)
	req.AddCookie(&http.Cookie{Name: ".Authrmfakecloud", Value: token})
	var res *http.Response
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if res, err = http.DefaultClient.Do(req); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}

	start := time.Now()
	app.Stop()
	if took := time.Since(start); took > time.Second {
		t.Errorf("stopping took %v", took)
	}
}
