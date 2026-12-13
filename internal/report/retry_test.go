package report

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"testing"
	"time"
)

// jitterSamples is the number of retryDelay calls for each retry.
const jitterSamples = 200

// TestRetryDelay checks the jitter of the waits of TC-2 and TC-5: each wait is
// in [base, base + base/10), and the jitter is not always 0.
func TestRetryDelay(t *testing.T) {
	cases := []struct {
		name string
		n    int
		base time.Duration // RetryDelays[n-1] of the spec contract
	}{
		{"TC-2 retry 1 waits 1m plus a jitter in [0, 6s)", 1, 1 * time.Minute},
		{"TC-2 retry 2 waits 4m plus a jitter in [0, 24s)", 2, 4 * time.Minute},
		{"TC-5 retry 3 waits 16m plus a jitter in [0, 96s)", 3, 16 * time.Minute},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := tc.base
			if got := RetryDelays[tc.n-1]; got != base {
				t.Fatalf("RetryDelays[%d] = %v, want %v", tc.n-1, got, base)
			}
			limit := base + base/10
			larger := false
			for i := 0; i < jitterSamples; i++ {
				d := retryDelay(tc.n)
				if d < base || d >= limit {
					t.Fatalf("retryDelay(%d) = %v, want in [%v, %v)", tc.n, d, base, limit)
				}
				if d > base {
					larger = true
				}
			}
			if !larger {
				t.Errorf("retryDelay(%d) gave %v in all %d calls, want a jitter larger than 0 at least once", tc.n, base, jitterSamples)
			}
		})
	}
}

// smtpErr gives the SMTP reply error with code and msg.
func smtpErr(code int, msg string) error {
	return &textproto.Error{Code: code, Msg: msg}
}

// err451 is the "451" error of the slice 4 spec.
func err451() error {
	return smtpErr(451, "try later")
}

func TestIsTemporary(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"TC-1 421 is temporary", smtpErr(421, "service not available"), true},
		{"TC-1 451 is temporary", err451(), true},
		{"TC-1 452 is temporary", smtpErr(452, "insufficient storage"), true},
		{"TC-1 wrapped 451 is temporary", fmt.Errorf("send: %w", err451()), true},
		{"TC-1 net.OpError dial refused is temporary", &net.OpError{Op: "dial", Err: errors.New("refused")}, true},
		{"TC-1 wrapped io.EOF is temporary", fmt.Errorf("x: %w", io.EOF), true},
		{"TC-1 400 is temporary", smtpErr(400, "lower limit"), true},
		{"TC-1 499 is temporary", smtpErr(499, "upper limit"), true},
		{"TC-1 550 is permanent", smtpErr(550, "mailbox unavailable"), false},
		{"TC-1 552 is permanent", smtpErr(552, "message size exceeds limit"), false},
		{"TC-1 554 is permanent", smtpErr(554, "transaction failed"), false},
		{"TC-1 399 is permanent", smtpErr(399, "below the limit"), false},
		{"TC-1 500 is permanent", smtpErr(500, "above the limit"), false},
		{"TC-1 boom is permanent", errors.New("boom"), false},
		{"TC-1 wrapped context.DeadlineExceeded is permanent", fmt.Errorf("x: %w", context.DeadlineExceeded), false},
		{"TC-1 context.Canceled is permanent", context.Canceled, false},
		{"TC-1 nil is not temporary", nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsTemporary(tc.err); got != tc.want {
				t.Errorf("IsTemporary(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
