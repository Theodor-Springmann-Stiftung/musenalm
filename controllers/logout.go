package controllers

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func init() {
	lp := &LogoutPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_LOGOUT_NAME,
			Layout:   pagemodels.LAYOUT_BLANK_PAGE,
			Template: TEMPLATE_LOGOUT,
			URL:      URL_LOGOUT,
		},
	}
	app.Register(lp)
}

type LogoutPage struct {
	pagemodels.StaticPage
}

func (p *LogoutPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	router.GET(p.URL, p.GET(app))
	return nil
}

func (p *LogoutPage) GET(app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		Logout(e, &app)
		return RedirectTo(e)
	}
}

func Logout(e *core.RequestEvent, app *core.App) {
	e.SetCookie(&http.Cookie{
		Name:   dbmodels.SESSION_COOKIE_NAME,
		Path:   "/",
		MaxAge: -1,
	})

	e.Response.Header().Set("Clear-Site-Data", "\"cookies\"")

	cookie, err := e.Request.Cookie(dbmodels.SESSION_COOKIE_NAME)
	if err == nil && app != nil {
		middleware.SESSION_CACHE.Delete(cookie.Value)
		pbApp := *app
		session, err := dbmodels.Sessions_Token(pbApp, cookie.Value)
		if err == nil {
			session.SetStatus(dbmodels.TOKEN_STATUS_VALUES[3])
			if err := pbApp.Save(session); err != nil {
				pbApp.Logger().Error("Failed to update session status.", "error", err.Error())
			}
		} else {
			pbApp.Logger().Error("Failed to find session record.", "error", err.Error())
		}
	}
}

func safeRedirectPath(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, "/\\") {
		return fallback
	}
	if strings.ContainsAny(raw, "\r\n") {
		return fallback
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" {
		return fallback
	}
	return raw
}

func RedirectTo(e *core.RequestEvent) error {
	redirect := safeRedirectPath(e.Request.URL.Query().Get("redirectTo"), URL_ADMIN_START)
	return e.Redirect(303, redirect)
}
