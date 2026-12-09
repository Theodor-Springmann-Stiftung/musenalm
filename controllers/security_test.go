package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestSafeRedirectPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw      string
		fallback string
		want     string
	}{
		{raw: "/admin/baende/?search=test", fallback: "/admin/", want: "/admin/baende/?search=test"},
		{raw: "/", fallback: "/admin/", want: "/"},
		{raw: "https://evil.example/phish", fallback: "/admin/", want: "/admin/"},
		{raw: "//evil.example/phish", fallback: "/admin/", want: "/admin/"},
		{raw: `/\evil.example`, fallback: "/admin/", want: "/admin/"},
		{raw: "javascript:alert(1)", fallback: "", want: ""},
		{raw: "/admin/\r\nSet-Cookie: a=b", fallback: "/admin/", want: "/admin/"},
		{raw: "", fallback: "/admin/", want: "/admin/"},
	}

	for _, tc := range tests {
		if got := safeRedirectPath(tc.raw, tc.fallback); got != tc.want {
			t.Errorf("safeRedirectPath(%q, %q) = %q, want %q", tc.raw, tc.fallback, got, tc.want)
		}
	}
}

func TestAdminStartRedirectsUnauthenticated(t *testing.T) {
	t.Parallel()

	page := &AdminStartPage{}
	for _, tc := range []struct {
		name    string
		path    string
		handler HandleFunc
	}{
		{name: "dashboard", path: "/admin/", handler: page.pageHandler(nil, nil)},
		{name: "scans", path: "/admin/start/scans/", handler: page.scansHandler(nil, nil)},
		{name: "baende", path: "/admin/start/baende/", handler: page.baendeHandler(nil, nil)},
		{name: "inhalte", path: "/admin/start/inhalte/", handler: page.inhalteHandler(nil, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ev := &core.RequestEvent{}
			ev.Request = httptest.NewRequest(http.MethodGet, tc.path, nil)
			ev.Response = rec

			if err := tc.handler(ev); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rec.Code != http.StatusSeeOther {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
			}
			if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, URL_LOGIN) {
				t.Fatalf("Location = %q, want prefix %q", loc, URL_LOGIN)
			}
		})
	}
}

func TestRequireAdminUserAndEditorRedirects(t *testing.T) {
	t.Parallel()

	makeEvent := func(role string) (*core.RequestEvent, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		ev := &core.RequestEvent{}
		ev.Request = httptest.NewRequest(http.MethodGet, "/admin/baende/", nil)
		ev.Response = rec
		if role != "" {
			ev.Set("user", &dbmodels.FixedUser{Id: "u1", Role: role})
		}
		return ev, rec
	}

	// Unauthenticated user is redirected and marked handled.
	evAnon, recAnon := makeEvent("")
	if _, handled, err := requireAdminUserRedirect(evAnon, false); !handled || err != nil {
		t.Fatalf("expected unauthenticated redirect to be handled cleanly, got handled=%v err=%v", handled, err)
	}
	if recAnon.Code != http.StatusSeeOther {
		t.Fatalf("unauthenticated status = %d, want %d", recAnon.Code, http.StatusSeeOther)
	}

	// Viewer ("User") can access read-only admin pages, but NOT editor-only delete-info.
	evUser, _ := makeEvent("User")
	if _, handled, err := requireAdminUserRedirect(evUser, false); handled || err != nil {
		t.Fatalf("expected User viewer to be allowed on admin list, got handled=%v err=%v", handled, err)
	}
	if _, handled, err := requireAdminEditorRedirect(evUser); !handled || err == nil {
		t.Fatalf("expected User viewer to be forbidden on editor-only route, got handled=%v err=%v", handled, err)
	}

	// Editor & Admin are allowed on both.
	for _, role := range []string{"Editor", "Admin"} {
		ev, _ := makeEvent(role)
		if _, handled, err := requireAdminEditorRedirect(ev); handled || err != nil {
			t.Fatalf("expected role %q to be allowed, got handled=%v err=%v", role, handled, err)
		}
	}
}
