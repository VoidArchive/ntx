package worker

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryStopsAtSuccessOrAfterTheLastAttempt(t *testing.T) {
	down := errors.New("feed down")
	for _, tt := range []struct {
		failures, wantCalls int
		wantErr             error
	}{
		{0, 1, nil},
		{2, 3, nil},
		{9, 4, down},
	} {
		calls := 0
		err := retry(4, time.Second, time.Millisecond, func(context.Context) error {
			calls++
			if calls <= tt.failures {
				return down
			}
			return nil
		})(context.Background())
		if calls != tt.wantCalls || !errors.Is(err, tt.wantErr) {
			t.Errorf("%d failures: %d calls, err %v; want %d, %v", tt.failures, calls, err, tt.wantCalls, tt.wantErr)
		}
	}
}
