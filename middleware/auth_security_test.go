package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func setupMiddlewareTestApp(t *testing.T) (*tests.TestApp, *core.Record) {
	t.Helper()
	testApp, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	t.Cleanup(testApp.Cleanup)

	superusers, err := testApp.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatalf("find superusers: %v", err)
	}
	superuser := core.NewRecord(superusers)
	superuser.SetEmail("mw-test@example.com")
	superuser.SetPassword("password12345")
	if err := testApp.Save(superuser); err != nil {
		t.Fatalf("save superuser: %v", err)
	}

	sessionsCol := core.NewBaseCollection(dbmodels.SESSIONS_TABLE)
	sessionsCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.SESSIONS_TOKEN_FIELD, Required: true},
		&core.TextField{Name: dbmodels.SESSIONS_CSRF_FIELD, Required: true},
		&core.RelationField{Name: dbmodels.SESSIONS_SUPERUSER_FIELD, CollectionId: superusers.Id},
		&core.DateField{Name: dbmodels.SESSIONS_EXPIRES_FIELD, Required: true},
		&core.DateField{Name: dbmodels.SESSIONS_LAST_ACCESS_FIELD},
		&core.TextField{Name: dbmodels.SESSIONS_IP_FIELD},
		&core.TextField{Name: dbmodels.SESSIONS_USER_AGENT_FIELD},
		&core.BoolField{Name: dbmodels.SESSIONS_PERSIST_FIELD},
		&core.SelectField{Name: dbmodels.SESSIONS_STATUS_FIELD, Required: true, MaxSelect: 1, Values: dbmodels.TOKEN_STATUS_VALUES},
	)
	if err := testApp.Save(sessionsCol); err != nil {
		t.Fatalf("save sessions collection: %v", err)
	}
	return testApp, superuser
}

func newRequestEventWithCookie(app core.App, path string, cookie *http.Cookie) (*core.RequestEvent, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e := &core.RequestEvent{}
	e.App = app
	e.Request = req
	e.Response = rec
	return e, rec
}

func TestAuthenticatedRejectsRevokedSession(t *testing.T) {
	testApp, superuser := setupMiddlewareTestApp(t)
	session, err := dbmodels.CreateSessionToken(testApp, "", superuser.Id, "127.0.0.1", "test", false, time.Hour)
	if err != nil {
		t.Fatalf("CreateSessionToken: %v", err)
	}
	t.Cleanup(func() { SESSION_CACHE.Delete(session.SessionTokenClear) })

	// Active session authenticates.
	ev1, _ := newRequestEventWithCookie(testApp, "/admin/", &http.Cookie{
		Name:  dbmodels.SESSION_COOKIE_NAME,
		Value: session.SessionTokenClear,
	})
	if err := Authenticated(testApp)(ev1); err != nil {
		t.Fatalf("Authenticated active: %v", err)
	}
	if ev1.Get("user") == nil {
		t.Fatal("expected active session to authenticate user")
	}

	// Revoke in DB and clear cache (as Logout / DeleteSessionsForUser does).
	session.SetStatus(dbmodels.TOKEN_STATUS_VALUES[3])
	if err := testApp.Save(session); err != nil {
		t.Fatalf("save revoked session: %v", err)
	}
	SESSION_CACHE.Delete(session.SessionTokenClear)

	// Replaying the same cookie must NOT authenticate.
	ev2, rec2 := newRequestEventWithCookie(testApp, "/admin/", &http.Cookie{
		Name:  dbmodels.SESSION_COOKIE_NAME,
		Value: session.SessionTokenClear,
	})
	if err := Authenticated(testApp)(ev2); err != nil {
		t.Fatalf("Authenticated revoked: %v", err)
	}
	if ev2.Get("user") != nil {
		t.Fatal("expected revoked session to be rejected")
	}
	if rec2.Header().Get("Clear-Site-Data") == "" {
		t.Fatal("expected Clear-Site-Data header to be set synchronously")
	}
}

func TestAuthenticatedExpiredSessionClearsCookieSynchronously(t *testing.T) {
	testApp, superuser := setupMiddlewareTestApp(t)
	session, err := dbmodels.CreateSessionToken(testApp, "", superuser.Id, "127.0.0.1", "test", false, -time.Minute)
	if err != nil {
		t.Fatalf("CreateSessionToken: %v", err)
	}
	t.Cleanup(func() { SESSION_CACHE.Delete(session.SessionTokenClear) })

	ev, rec := newRequestEventWithCookie(testApp, "/admin/", &http.Cookie{
		Name:  dbmodels.SESSION_COOKIE_NAME,
		Value: session.SessionTokenClear,
	})
	if err := Authenticated(testApp)(ev); err != nil {
		t.Fatalf("Authenticated expired: %v", err)
	}
	if ev.Get("user") != nil {
		t.Fatal("expected expired session not to set user")
	}
	if rec.Header().Get("Clear-Site-Data") != "\"cookies\"" {
		t.Fatalf("expected Clear-Site-Data header synchronously, got %q", rec.Header().Get("Clear-Site-Data"))
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("expected deactivation cookie to be written synchronously")
	}
}

func TestHasTokenRejectsInactiveStatus(t *testing.T) {
	future := types.NowDateTime().Add(time.Hour)
	for _, tc := range []struct {
		name      string
		status    string
		wantError bool
	}{
		{name: "active", status: dbmodels.TOKEN_STATUS_VALUES[0], wantError: false},
		{name: "expired status", status: dbmodels.TOKEN_STATUS_VALUES[1], wantError: true},
		{name: "invalid status", status: dbmodels.TOKEN_STATUS_VALUES[2], wantError: true},
		{name: "revoked status", status: dbmodels.TOKEN_STATUS_VALUES[3], wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/user/create/Editor", nil)
			ev := &core.RequestEvent{}
			ev.Request = req
			ev.Response = httptest.NewRecorder()
			ev.Set("access_token", &dbmodels.FixedAccessToken{
				Token:   "tok",
				URL:     "/user/create/Editor",
				Expires: future,
				Status:  tc.status,
			})
			err := HasToken()(ev)
			if tc.wantError && err == nil {
				t.Fatalf("expected error for status %q", tc.status)
			}
			if !tc.wantError && err != nil {
				t.Fatalf("unexpected error for active token: %v", err)
			}
		})
	}
}
