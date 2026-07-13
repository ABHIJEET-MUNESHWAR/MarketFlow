package graphqlapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestHTTPServerOperationalRoutes(t *testing.T) {
	schema := newTestSchema(t)
	srv := NewHTTPServer(":0", schema, prometheus.NewRegistry(), time.Second)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/healthz", http.StatusOK},
		{"/readyz", http.StatusOK},
		{"/metrics", http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.path, rec.Code, tc.want)
		}
	}
}

func TestGraphQLEndpointServes(t *testing.T) {
	schema := newTestSchema(t)
	srv := NewHTTPServer(":0", schema, prometheus.NewRegistry(), time.Second)
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"query { health { status } }"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("graphql POST got %d", rec.Code)
	}
}
