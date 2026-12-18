package stash

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
)

// IsRetryable reports whether err is worth retrying unchanged: a timeout, a
// server that is overloaded or restarting, or Stash's database being busy.
// See docs/usage.md#retrying.
func IsRetryable(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		}
		return false
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		for _, m := range apiErr.Messages() {
			if strings.Contains(m, "database is locked") {
				return true
			}
		}
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
