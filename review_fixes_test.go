package stash

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
)

// #1: Stash answers a query it rejects with HTTP 400 and GraphQL errors.
func TestRejectedQueryIsAnAPIError(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"errors":[{"message":"Cannot query field \"x\"","extensions":{"code":"GRAPHQL_VALIDATION_FAILED"}}],"data":null}`)
	})
	_, err := c.Execute(context.Background(), `{ nope }`, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 400 || apiErr.Errors[0].Extensions["code"] != "GRAPHQL_VALIDATION_FAILED" {
		t.Fatalf("err = %#v", err)
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		t.Error("a rejected query also matched *HTTPError")
	}
}

func TestNonGraphQLErrorBodyStaysAnHTTPError(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `<html>login</html>`)
	})
	var httpErr *HTTPError
	if err := c.Ping(context.Background()); !errors.As(err, &httpErr) || httpErr.StatusCode != 401 || httpErr.Body != "<html>login</html>" {
		t.Fatalf("err = %#v", err)
	}
}

func TestGraphQLErrorsOnA503AreRetryable(t *testing.T) {
	_, c := server(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, `{"errors":[{"message":"starting"}]}`)
	})
	if err := c.Ping(context.Background()); !IsRetryable(err) {
		t.Fatalf("IsRetryable(%v) = false", err)
	}
}
