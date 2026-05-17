package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"runway/backend/internal/modules/apps"
)

type fakeAppsService struct {
	getAllFn    func(ctx context.Context, limit, offset int) ([]apps.App, error)
	getByIDFn   func(ctx context.Context, id int64) (*apps.App, error)
	getByExtFn  func(ctx context.Context, p apps.Provider, ext string) (*apps.App, error)
	getBySlugFn func(ctx context.Context, slug string) (*apps.App, error)
	createFn    func(ctx context.Context, name, ext string, p apps.Provider) (*apps.App, error)

	getAllCall   struct{ limit, offset int }
	getByIDCall  struct{ id int64 }
	getByExtCall struct {
		provider apps.Provider
		ext      string
	}
	getBySlugCall struct{ slug string }
	createCall    struct {
		name, ext string
		provider  apps.Provider
	}
}

func (f *fakeAppsService) GetAllApps(ctx context.Context, limit, offset int) ([]apps.App, error) {
	f.getAllCall.limit = limit
	f.getAllCall.offset = offset
	if f.getAllFn == nil {
		return []apps.App{}, nil
	}
	return f.getAllFn(ctx, limit, offset)
}

func (f *fakeAppsService) GetAppByID(ctx context.Context, id int64) (*apps.App, error) {
	f.getByIDCall.id = id
	if f.getByIDFn == nil {
		return nil, nil
	}
	return f.getByIDFn(ctx, id)
}

func (f *fakeAppsService) GetAppByExternalID(ctx context.Context, p apps.Provider, ext string) (*apps.App, error) {
	f.getByExtCall.provider = p
	f.getByExtCall.ext = ext
	if f.getByExtFn == nil {
		return nil, nil
	}
	return f.getByExtFn(ctx, p, ext)
}

func (f *fakeAppsService) GetAppBySlug(ctx context.Context, slug string) (*apps.App, error) {
	f.getBySlugCall.slug = slug
	if f.getBySlugFn == nil {
		return nil, nil
	}
	return f.getBySlugFn(ctx, slug)
}

func (f *fakeAppsService) CreateApp(ctx context.Context, name, ext string, p apps.Provider) (*apps.App, error) {
	f.createCall.name = name
	f.createCall.ext = ext
	f.createCall.provider = p
	if f.createFn == nil {
		return nil, nil
	}
	return f.createFn(ctx, name, ext, p)
}

func newRouterForTest(svc *fakeAppsService) http.Handler {
	mux := http.NewServeMux()
	h := NewHandler(svc)
	mux.HandleFunc("GET /api/apps", h.List)
	mux.HandleFunc("GET /api/apps/lookup", h.LookupByExternalID)
	mux.HandleFunc("GET /api/apps/{slug}", h.GetBySlug)
	mux.HandleFunc("POST /api/apps", h.Create)
	return mux
}

func do(t *testing.T, mux http.Handler, method, target string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, body)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rr.Body.Bytes(), into); err != nil {
		t.Fatalf("decode body: %v (body=%q)", err, rr.Body.String())
	}
}

func TestHandler(t *testing.T) {
	t.Run("List_defaults", func(t *testing.T) {
		svc := &fakeAppsService{
			getAllFn: func(ctx context.Context, limit, offset int) ([]apps.App, error) {
				return []apps.App{{ID: 1, Slug: "apple-1", Name: "A", Provider: apps.ProviderApple, ExternalID: "1"}}, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		if svc.getAllCall.limit != 25 || svc.getAllCall.offset != 0 {
			t.Errorf("service called with (limit=%d, offset=%d), want (25, 0)", svc.getAllCall.limit, svc.getAllCall.offset)
		}

		var got ListAppsResponse
		decodeBody(t, rr, &got)
		if len(got.Apps) != 1 || got.Apps[0].Slug != "apple-1" {
			t.Errorf("got %+v, want one app with slug apple-1", got)
		}
	})

	t.Run("List_paginationClamps", func(t *testing.T) {
		svc := &fakeAppsService{
			getAllFn: func(ctx context.Context, limit, offset int) ([]apps.App, error) {
				return []apps.App{}, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps?limit=999&offset=-5", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if svc.getAllCall.limit != 100 {
			t.Errorf("limit = %d, want 100", svc.getAllCall.limit)
		}
		if svc.getAllCall.offset != 0 {
			t.Errorf("offset = %d, want 0", svc.getAllCall.offset)
		}
	})

	t.Run("List_serviceError", func(t *testing.T) {
		svc := &fakeAppsService{
			getAllFn: func(ctx context.Context, limit, offset int) ([]apps.App, error) {
				return nil, errors.New("db down")
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps", nil)

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
		var got map[string]string
		decodeBody(t, rr, &got)
		if got["error"] == "" {
			t.Errorf("expected error message in body, got %+v", got)
		}
	})

	t.Run("LookupByExternalID_happy", func(t *testing.T) {
		want := &apps.App{ID: 7, Slug: "apple-389801252", Name: "Instagram", Provider: apps.ProviderApple, ExternalID: "389801252"}
		svc := &fakeAppsService{
			getByExtFn: func(ctx context.Context, p apps.Provider, ext string) (*apps.App, error) {
				return want, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/lookup?provider=apple&externalId=389801252", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		if svc.getByExtCall.provider != apps.ProviderApple || svc.getByExtCall.ext != "389801252" {
			t.Errorf("service called with (%q, %q), want (apple, 389801252)", svc.getByExtCall.provider, svc.getByExtCall.ext)
		}
		var got AppResponse
		decodeBody(t, rr, &got)
		if got.Slug != want.Slug {
			t.Errorf("slug = %q, want %q", got.Slug, want.Slug)
		}
	})

	t.Run("LookupByExternalID_missingProvider", func(t *testing.T) {
		svc := &fakeAppsService{}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/lookup?externalId=1", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
		var got map[string]string
		decodeBody(t, rr, &got)
		if got["error"] == "" {
			t.Errorf("expected error in body, got %+v", got)
		}
	})

	t.Run("LookupByExternalID_invalidProvider", func(t *testing.T) {
		svc := &fakeAppsService{
			getByExtFn: func(ctx context.Context, p apps.Provider, ext string) (*apps.App, error) {
				return nil, apps.ErrInvalidProvider
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/lookup?provider=bogus&externalId=1", nil)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("LookupByExternalID_notFound", func(t *testing.T) {
		svc := &fakeAppsService{
			getByExtFn: func(ctx context.Context, p apps.Provider, ext string) (*apps.App, error) {
				return nil, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/lookup?provider=apple&externalId=1", nil)

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})

	t.Run("GetBySlug_happy", func(t *testing.T) {
		want := &apps.App{ID: 2, Slug: "apple-389801252", Name: "Instagram", Provider: apps.ProviderApple, ExternalID: "389801252"}
		svc := &fakeAppsService{
			getBySlugFn: func(ctx context.Context, slug string) (*apps.App, error) {
				return want, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/apple-389801252", nil)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		if svc.getBySlugCall.slug != "apple-389801252" {
			t.Errorf("slug = %q, want apple-389801252", svc.getBySlugCall.slug)
		}
		var got AppResponse
		decodeBody(t, rr, &got)
		if got.Slug != want.Slug || got.Name != want.Name || got.Provider != want.Provider || got.ExternalID != want.ExternalID {
			t.Errorf("got %+v, want slug=%q name=%q provider=%q externalId=%q", got, want.Slug, want.Name, want.Provider, want.ExternalID)
		}
	})

	t.Run("GetBySlug_notFound", func(t *testing.T) {
		svc := &fakeAppsService{
			getBySlugFn: func(ctx context.Context, slug string) (*apps.App, error) {
				return nil, nil
			},
		}
		rr := do(t, newRouterForTest(svc), http.MethodGet, "/api/apps/missing", nil)

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})

	t.Run("Create_happy", func(t *testing.T) {
		want := &apps.App{ID: 42, Slug: "apple-389801252", Name: "Instagram", Provider: apps.ProviderApple, ExternalID: "389801252"}
		svc := &fakeAppsService{
			createFn: func(ctx context.Context, name, ext string, p apps.Provider) (*apps.App, error) {
				return want, nil
			},
		}
		body := strings.NewReader(`{"name":"Instagram","externalId":"389801252","provider":"apple"}`)
		rr := do(t, newRouterForTest(svc), http.MethodPost, "/api/apps", body)

		if rr.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", rr.Code, rr.Body.String())
		}
		if svc.createCall.name != "Instagram" || svc.createCall.ext != "389801252" || svc.createCall.provider != apps.ProviderApple {
			t.Errorf("service called with %+v, want (Instagram, 389801252, apple)", svc.createCall)
		}
		var got AppResponse
		decodeBody(t, rr, &got)
		if got.Slug != want.Slug || got.Name != want.Name || got.Provider != want.Provider || got.ExternalID != want.ExternalID {
			t.Errorf("got %+v, want slug=%q name=%q provider=%q externalId=%q", got, want.Slug, want.Name, want.Provider, want.ExternalID)
		}
	})

	t.Run("Create_malformedJSON", func(t *testing.T) {
		svc := &fakeAppsService{}
		body := strings.NewReader(`{not json`)
		rr := do(t, newRouterForTest(svc), http.MethodPost, "/api/apps", body)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
		var got map[string]string
		decodeBody(t, rr, &got)
		if got["error"] != "invalid request body" {
			t.Errorf("error = %q, want %q", got["error"], "invalid request body")
		}
	})

	t.Run("Create_missingField", func(t *testing.T) {
		svc := &fakeAppsService{}
		body := strings.NewReader(`{"name":"Instagram","provider":"apple"}`)
		rr := do(t, newRouterForTest(svc), http.MethodPost, "/api/apps", body)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("Create_invalidProvider", func(t *testing.T) {
		svc := &fakeAppsService{
			createFn: func(ctx context.Context, name, ext string, p apps.Provider) (*apps.App, error) {
				return nil, apps.ErrInvalidProvider
			},
		}
		body := strings.NewReader(`{"name":"Instagram","externalId":"389801252","provider":"bogus"}`)
		rr := do(t, newRouterForTest(svc), http.MethodPost, "/api/apps", body)

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("Create_serviceError", func(t *testing.T) {
		svc := &fakeAppsService{
			createFn: func(ctx context.Context, name, ext string, p apps.Provider) (*apps.App, error) {
				return nil, errors.New("db down")
			},
		}
		body := strings.NewReader(`{"name":"Instagram","externalId":"389801252","provider":"apple"}`)
		rr := do(t, newRouterForTest(svc), http.MethodPost, "/api/apps", body)

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})
}
