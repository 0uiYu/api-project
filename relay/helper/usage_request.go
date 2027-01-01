package helper

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/0uiYu/api-project/common"
)

func UsageGrace() time.Duration {
	return time.Duration(min(30, max(1, common.GetEnvOrDefault("USAGE_DRAIN_SECONDS", 5)))) * time.Second
}

// Keep provider deadlines, but give an already dispatched request a bounded
// chance to receive its usage frame even before response headers arrive.
func UsageRequest(client context.Context, req *http.Request) (*http.Request, func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(req.Context()))
	var deadlineCancel context.CancelFunc
	if deadline, ok := req.Context().Deadline(); ok {
		ctx, deadlineCancel = context.WithDeadline(ctx, deadline)
	}
	var mu sync.Mutex
	var timer *time.Timer
	stop := context.AfterFunc(client, func() {
		mu.Lock()
		defer mu.Unlock()
		if ctx.Err() == nil {
			timer = time.AfterFunc(UsageGrace(), cancel)
		}
	})
	return req.WithContext(ctx), func() {
		stop()
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		cancel()
		if deadlineCancel != nil {
			deadlineCancel()
		}
	}
}

type usageBody struct {
	io.ReadCloser
	release func()
}

func UsageBody(body io.ReadCloser, release func()) io.ReadCloser { return &usageBody{body, release} }
func (b *usageBody) Close() error                                { b.release(); return b.ReadCloser.Close() }
