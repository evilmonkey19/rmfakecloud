package ui

import (
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const eventsPingInterval = 25 * time.Second

var eventsMaxAge = time.Hour

func (app *ReactAppWrapper) events(c *gin.Context) {
	events, stop := app.h.Subscribe(userID(c))
	defer stop()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)
	c.Writer.Flush()

	ping := time.NewTicker(eventsPingInterval)
	defer ping.Stop()

	deadline := time.Now().Add(eventsMaxAge)
	if expiry, ok := c.Get(tokenExpiryContextKey); ok {
		if expires, ok := expiry.(time.Time); ok && expires.Before(deadline) {
			deadline = expires
		}
	}
	expires := time.NewTimer(time.Until(deadline))
	defer expires.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-expires.C:
			return
		case _, ok := <-events:
			if !ok {
				return
			}
			if _, err := io.WriteString(c.Writer, "event: sync\ndata: {}\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		case <-ping.C:
			if _, err := io.WriteString(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
