package avanfinity

import (
	"context"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	"github.com/gin-gonic/gin"
)

func resolveService(instance any) *app.Service {
	switch v := instance.(type) {
	case *Module:
		if v != nil {
			return v.Service
		}
	case *app.Service:
		return v
	}
	return nil
}

func RegisterWebhook(group gin.IRoutes, instance any) {
	transport.RegisterWebhookRoutes(group, resolveService(instance))
}

type WebhookWorker struct {
	live *app.ReadOnly
	done chan struct{}
}

func NewWebhookWorker(instance any) *WebhookWorker {
	svc := resolveService(instance)
	if svc == nil || svc.Live == nil {
		return nil
	}
	return &WebhookWorker{live: svc.Live, done: make(chan struct{})}
}

func (w *WebhookWorker) Name() string { return "avanfinity-webhook" }
func (w *WebhookWorker) Start(ctx context.Context) error {
	defer close(w.done)
	w.live.RunWebhooks(ctx)
	return nil
}
func (w *WebhookWorker) Stop(ctx context.Context) error {
	// The app runner cancels the shared start context before Stop.
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
