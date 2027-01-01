package helper

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUsageDrainAfterDisconnect(t *testing.T) {
	c, resp, info := setupStreamTest(t, strings.NewReader("data: delta\n\ndata: usage\n\ndata: [DONE]\n"))
	info.IsStream = true
	info.RequestURLPath = "/v1/messages?test=1"
	ctx, cancel := context.WithCancel(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	cancel()
	var received []string
	StreamScannerHandler(c, resp, info, func(data string, _ *StreamResult) {
		received = append(received, data)
		assert.NoError(t, StringData(c, data))
	})
	require.NotNil(t, info.StreamStatus)
	assert.True(t, info.StreamStatus.ClientDisconnected)
	assert.Equal(t, []string{"delta", "usage"}, received)
	assert.False(t, c.Writer.Written())
}

func TestUsageDrainDeadline(t *testing.T) {
	t.Setenv("USAGE_DRAIN_SECONDS", "1")
	client, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequest(http.MethodPost, "http://example.invalid", nil)
	require.NoError(t, err)
	upstream, release := UsageRequest(client, req)
	defer release()
	cancel()
	require.NoError(t, upstream.Context().Err())
	select {
	case <-upstream.Context().Done():
		assert.ErrorIs(t, upstream.Context().Err(), context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("provider collection did not stop")
	}
}
