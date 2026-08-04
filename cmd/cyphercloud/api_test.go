package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TrimTechBr/cyphercloud/pkg/core"
	"github.com/gin-gonic/gin"
)

// fakeResourceFetcher satisfies both queryExecutor and resourcePropertiesFetcher,
// so setupAPIRoutes registers /api/resource when it's passed in.
type fakeResourceFetcher struct {
	kind, id string
	props    json.RawMessage
	err      error
}

func (f *fakeResourceFetcher) Execute(ctx context.Context, ast *core.Expression) (core.QueryResult, error) {
	return core.QueryResult{}, fmt.Errorf("not used by this test")
}

func (f *fakeResourceFetcher) GetResourceProperties(ctx context.Context, kind, id string) (json.RawMessage, error) {
	f.kind, f.id = kind, id
	return f.props, f.err
}

func TestHandleResource_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{props: json.RawMessage(`{"name":"vm1"}`)}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm&id=%2Fsubscriptions%2Fsub1%2Fvm1", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}
	if fetcher.kind != "vm" || fetcher.id != "/subscriptions/sub1/vm1" {
		t.Errorf("fetcher called with kind=%q id=%q", fetcher.kind, fetcher.id)
	}
	if w.Body.String() != `{"name":"vm1"}` {
		t.Errorf("body = %s, want {\"name\":\"vm1\"}", w.Body.String())
	}
}

func TestHandleResource_MissingParams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandleResource_FetcherError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	fetcher := &fakeResourceFetcher{err: fmt.Errorf("resource not found")}
	router := gin.New()
	setupAPIRoutes(router, fetcher)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm&id=x", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", w.Code)
	}
}

// TestSetupAPIRoutes_NonFetcherExecutorSkipsResourceRoute proves the type-assertion
// route registration degrades gracefully: a queryExecutor that does NOT also implement
// resourcePropertiesFetcher (like fakeQueryExecutor in query_test.go) must not panic and
// must not expose /api/resource -- it should 404, not 200/500.
func TestSetupAPIRoutes_NonFetcherExecutorSkipsResourceRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exec := &fakeQueryExecutor{}
	router := gin.New()
	setupAPIRoutes(router, exec)

	req := httptest.NewRequest(http.MethodGet, "/api/resource?kind=vm&id=x", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404 (route should not be registered)", w.Code)
	}
}
