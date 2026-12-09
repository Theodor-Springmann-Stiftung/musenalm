package controllers

import (
	"fmt"
	"time"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func init() {
	ump := &UserManagementAccessPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_USER_MGMT_ACCESS_NAME,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
			Template: TEMPLATE_USER_MANAGEMENT_ACCESS,
			URL:      URL_USER_MANAGEMENT_ACCESS,
		},
	}
	app.Register(ump)
}

type UserManagementAccessPage struct {
	pagemodels.StaticPage
}

func (p *UserManagementAccessPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	rg := router.Group(URL_USER_MANAGEMENT_ACCESS)
	rg.BindFunc(middleware.IsAdmin())
	rg.GET("{"+PATH_VALUE_ROLE+"}", p.GET(engine, app))
	rg.POST("{"+PATH_VALUE_ROLE+"}", p.POST(engine, app))
	return nil
}

func (p *UserManagementAccessPage) GET(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		role := e.Request.PathValue("role")
		if role != "User" && role != "Editor" && role != "Admin" {
			return engine.Response404(e, fmt.Errorf("invalid role: %s", role), nil)
		}

		path_access := URL_USER_CREATE + role
		record, err := app.FindFirstRecordByData(dbmodels.ACCESS_TOKENS_TABLE, dbmodels.ACCESS_TOKENS_URL_FIELD, path_access)
		var access_token *dbmodels.AccessToken
		if err == nil && record != nil {
			existing := dbmodels.NewAccessToken(record)
			if existing.Status() == dbmodels.TOKEN_STATUS_VALUES[0] && !existing.IsExpired() {
				existing.SetExpires(types.NowDateTime().Add(7 * 24 * time.Hour))
				if err := app.Save(existing); err != nil {
					return engine.Response500(e, err, nil)
				}
				access_token = existing
			} else if delErr := app.Delete(record); delErr != nil {
				return engine.Response500(e, delErr, nil)
			}
		}
		if access_token == nil {
			token, err := dbmodels.CreateAccessToken(app, "", path_access, 7*24*time.Hour)
			if err != nil {
				return engine.Response500(e, err, nil)
			}
			access_token = token
		}

		// TODO: check if access token exists, if not generate
		data := make(map[string]any)
		data["role"] = role
		data["access_url"] = e.Request.Host + path_access + "?token=" + access_token.Token()
		data["relative_url"] = path_access + "?token=" + access_token.Token()
		data["validUntil"] = access_token.Expires().Time().Local().Format("02.01.2006 15:04")

		req := templating.NewRequest(e)
		data["csrf_token"] = req.Session().Token

		SetRedirect(data, e)

		return engine.Response200(e, p.Template, data, p.Layout)
	}
}

func (p *UserManagementAccessPage) POST(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		role := e.Request.PathValue("role")
		if role != "User" && role != "Editor" && role != "Admin" {
			return engine.Response404(e, fmt.Errorf("invalid role: %s", role), nil)
		}

		formdata := struct {
			CSRF string `json:"csrf_token" form:"csrf_token"`
		}{}

		if err := e.BindBody(&formdata); err != nil {
			return engine.Response500(e, fmt.Errorf("invalid form data: %w", err), nil)
		}

		req := templating.NewRequest(e)
		if err := req.CheckCSRF(formdata.CSRF); err != nil {
			return engine.Response500(e, fmt.Errorf("invalid CSRF token: %w", err), nil)
		}

		path_access := URL_USER_CREATE + role
		existingRecords, err := app.FindRecordsByFilter(
			dbmodels.ACCESS_TOKENS_TABLE,
			dbmodels.ACCESS_TOKENS_URL_FIELD+" = {:url}",
			"",
			0,
			0,
			map[string]any{"url": path_access},
		)
		if err == nil {
			for _, rec := range existingRecords {
				if delErr := app.Delete(rec); delErr != nil {
					return engine.Response500(e, delErr, nil)
				}
			}
		}

		token, err := dbmodels.CreateAccessToken(app, "", path_access, 7*24*time.Hour)
		if err != nil {
			return engine.Response500(e, err, nil)
		}

		data := make(map[string]any)
		data["role"] = role
		data["access_url"] = e.Request.Host + path_access + "?token=" + token.Token()
		data["relative_url"] = path_access + "?token=" + token.Token()
		data["validUntil"] = token.Expires().Time().Format("02.01.2006 15:04")
		data["csrf_token"] = req.Session().Token

		SetRedirect(data, e)

		return engine.Response200(e, p.Template, data, p.Layout)
	}
}

func SetRedirect(data map[string]any, e *core.RequestEvent) {
	if redirectURL := safeRedirectPath(e.Request.URL.Query().Get("redirectTo"), ""); redirectURL != "" {
		data["redirect_url"] = redirectURL
	}
}
