package stash

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestIsRetryable(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"locked", fmt.Errorf("stash: updating: %w", &APIError{Errors: []GraphQLError{{Message: "database is locked"}}}), true},
		{"constraint", &APIError{Errors: []GraphQLError{{Message: "UNIQUE constraint failed: tags.name"}}}, false},
		{"503", fmt.Errorf("wrapped: %w", &HTTPError{StatusCode: 503}), true},
		{"429", &HTTPError{StatusCode: 429}, true},
		{"401", &HTTPError{StatusCode: 401}, false},
		{"timeout", fmt.Errorf("post: %w", timeoutErr{}), true},
		{"cancelled", fmt.Errorf("post: %w", context.Canceled), false},
		{"deadline", fmt.Errorf("post: %w", context.DeadlineExceeded), true},
		{"other", errors.New("boom"), false},
	} {
		if got := IsRetryable(c.err); got != c.want {
			t.Errorf("%s: IsRetryable = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsRetryableOnRealResponses(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	if err := c.Ping(context.Background()); !IsRetryable(err) {
		t.Errorf("503: IsRetryable(%v) = false", err)
	}

	_, c = server(t, reply(`{"errors":[{"message":"database is locked"}]}`))
	if err := c.Ping(context.Background()); !IsRetryable(err) {
		t.Errorf("locked: IsRetryable(%v) = false", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer slow.Close()
	cl := NewClient(slow.URL, WithHTTPClient(&http.Client{Timeout: 20 * time.Millisecond}))
	if err := cl.Ping(context.Background()); !IsRetryable(err) {
		t.Errorf("client timeout: IsRetryable(%v) = false", err)
	}
}
