package common

import (
	"fmt"
	"io"
	"time"
)

// DefaultStreamIdleTimeout bounds how long a streaming response may go
// without delivering bytes before the read fails. Non-streaming requests
// use DefaultRequestTimeout instead.
const DefaultStreamIdleTimeout = 5 * time.Minute

// WithStreamingReadIdleTimeout wraps body so a stalled read closes the body
// and returns an idle-timeout error. A nil body or non-positive timeout
// returns body unchanged.
func WithStreamingReadIdleTimeout(body io.ReadCloser, timeout time.Duration) io.ReadCloser {
	if body == nil || timeout <= 0 {
		return body
	}
	return &streamingReadIdleTimeoutBody{body: body, timeout: timeout}
}

type streamingReadIdleTimeoutBody struct {
	body    io.ReadCloser
	timeout time.Duration
}

func (b *streamingReadIdleTimeoutBody) Read(p []byte) (int, error) {
	timedOut := make(chan struct{})
	timer := time.AfterFunc(b.timeout, func() {
		close(timedOut)
		_ = b.body.Close()
	})
	n, err := b.body.Read(p)
	if !timer.Stop() {
		<-timedOut
		return n, fmt.Errorf("stream idle timeout after %s", b.timeout)
	}
	return n, err
}

func (b *streamingReadIdleTimeoutBody) Close() error {
	return b.body.Close()
}
