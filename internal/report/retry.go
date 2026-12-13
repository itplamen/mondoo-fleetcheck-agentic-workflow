package report

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/textproto"
	"time"
)

// RetryDelays are the base waits before retry 1, 2 and 3.
var RetryDelays = []time.Duration{1 * time.Minute, 4 * time.Minute, 16 * time.Minute}

// IsTemporary gives true for a temporary SMTP or network error. It gives false
// for nil.
func IsTemporary(err error) bool {
	if err == nil {
		return false
	}
	// context.DeadlineExceeded also implements net.Error.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var smtpErr *textproto.Error
	if errors.As(err, &smtpErr) && smtpErr.Code >= 400 && smtpErr.Code <= 499 {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

// retryDelay gives the wait before retry n (1 or more): the base delay and a
// random jitter of less than one tenth of it.
func retryDelay(n int) time.Duration {
	base := RetryDelays[n-1]
	return base + rand.N(base/10)
}

// sleepTimer waits d. It gives ctx.Err() if ctx ends first.
func sleepTimer(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
