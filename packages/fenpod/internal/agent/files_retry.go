package agent

import (
	"fmt"
	"strings"
	"time"

	"github.com/fenpod/fenpod/packages/fenpod-core/transfer"
	"github.com/fenpod/fenpod/packages/fenpod/internal/env"
)

// WriteFileRetry deletes then PUTs guestPath, retrying on sharing violations /
// access denied / transfer integrity failures for up to budget (capped at
// transfer.MaxAttempts for checksum/EOF class errors).
func (c Client) WriteFileRetry(guestPath string, content []byte, putTimeout, budget time.Duration) error {
	if putTimeout <= 0 {
		putTimeout = 60 * time.Second
	}
	if budget <= 0 {
		budget = env.StagingWriteRetryBudget()
	}
	deadline := time.Now().Add(budget)
	var lastErr error
	attempt := 0
	integrityAttempts := 0
	for {
		attempt++
		if delErr := c.DeleteFile(guestPath); delErr != nil {
			// Keep trying PUT; surface delete failure only if PUT also fails.
			lastErr = fmt.Errorf("delete before write: %w", delErr)
		}
		writeErr := c.WriteFileWithTimeout(guestPath, content, putTimeout)
		if writeErr == nil {
			return nil
		}
		lastErr = writeErr
		msg := strings.ToLower(writeErr.Error())
		shareBusy := strings.Contains(msg, "being used by another process") ||
			strings.Contains(msg, "access is denied") ||
			strings.Contains(msg, "delete before write")
		integrity := transfer.IsTransient(writeErr)
		if integrity {
			integrityAttempts++
		}
		retryable := shareBusy || (integrity && integrityAttempts < transfer.MaxAttempts)
		if !retryable || !time.Now().Before(deadline) {
			break
		}
		// Exponential-ish backoff: 500ms, 1s, 1.5s, … capped at 5s.
		backoff := time.Duration(attempt) * 500 * time.Millisecond
		if backoff > 5*time.Second {
			backoff = 5 * time.Second
		}
		remaining := time.Until(deadline)
		if backoff > remaining {
			backoff = remaining
		}
		if backoff > 0 {
			time.Sleep(backoff)
		}
	}
	if lastErr == nil {
		return fmt.Errorf("write %s failed after retries", guestPath)
	}
	return fmt.Errorf("write %s failed after %d attempt(s): %w", guestPath, attempt, lastErr)
}
