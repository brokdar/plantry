package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
)

// apiRequest is a request as the app sends it through the router: a body is
// JSON, which the router's RequireBodyType guard insists on.
func apiRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}
