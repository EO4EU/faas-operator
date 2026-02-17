package utils

import (
	"context"
	"time"
)

type Retrier struct {
	Timeout  time.Duration
	Retries  int
	Callback func(string, int, int)
}

func NewRetrier(timeoutSeconds int, retries int, callback func(string, int, int)) *Retrier {
	return &Retrier{
		Timeout:  time.Duration(timeoutSeconds) * time.Second,
		Retries:  retries,
		Callback: callback,
	}
}

func NewDefaultRetryCallback(logger *Logger, level int, interval int) func(string, int, int) {
	return func(name string, idx int, maxIdx int) {
		if (idx != 0) && (idx%interval == 0) {
			logger.Logf(level, "%s: %d/%d attempts", name, idx, maxIdx)
		}
	}
}

func NewDefaultRetrier(timeoutSeconds int, retries int, level int, interval int, logger *Logger) *Retrier {
	return NewRetrier(
		timeoutSeconds,
		retries,
		NewDefaultRetryCallback(logger, level, interval))
}

func (retrier *Retrier) Execute(ctx context.Context, name string, action func(context.Context) error) error {
	var lastErr error
	for idx := 0; idx < retrier.Retries; idx += 1 {
		select {
		// The context may be deleted by some other goroutine failing
		// We expect most of the resource creating time to be spent retrying
		// various checks, so this should avoid the majority of time waste
		case <-ctx.Done():
			return nil
		default:
			retrier.Callback(name, idx, retrier.Retries)
			if err := action(ctx); err != nil {
				lastErr = err
				time.Sleep(retrier.Timeout)
			} else {
				return nil
			}
		}
	}
	return lastErr
}
