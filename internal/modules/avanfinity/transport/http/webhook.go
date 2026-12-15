package avanfinityhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/gin-gonic/gin"
)

// This endpoint is called by Avanfinity, whose retry contract depends on
// actual HTTP status codes. Do not emit merchant or order metadata.
func RegisterWebhookRoutes(router gin.IRoutes, svc *app.Service) {
	router.POST(app.HookPath, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if svc == nil || svc.Live == nil {
			c.Status(http.StatusServiceUnavailable)
			return
		}
		if c.ContentType() != "application/json" {
			c.Status(http.StatusUnsupportedMediaType)
			return
		}
		for _, name := range []string{"X-Avanfinity-Webhook-Id", "X-Avanfinity-Webhook-Timestamp", "X-Avanfinity-Signature"} {
			if len(c.Request.Header.Values(name)) != 1 {
				c.Status(http.StatusUnauthorized)
				return
			}
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
		defer cancel()
		body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				c.Status(http.StatusRequestEntityTooLarge)
			} else {
				c.Status(http.StatusBadRequest)
			}
			return
		}
		err = svc.Live.Receive(ctx, app.Delivery{ID: c.GetHeader("X-Avanfinity-Webhook-Id"), Timestamp: c.GetHeader("X-Avanfinity-Webhook-Timestamp"),
			Signature: c.GetHeader("X-Avanfinity-Signature"), Body: body})
		switch {
		case err == nil:
			c.Status(http.StatusNoContent)
		case errors.Is(err, d.ErrSignature):
			c.Status(http.StatusUnauthorized)
		case errors.Is(err, d.ErrInvalid):
			c.Status(http.StatusBadRequest)
		default:
			c.Status(http.StatusServiceUnavailable)
		}
	})
}
