package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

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
	app.Register(&SettingsAdmin{})
}

type SettingsAdmin struct{}

func (p *SettingsAdmin) Up(ia pagemodels.IApp, engine *templating.Engine) error {
	return nil
}

func (p *SettingsAdmin) Down(ia pagemodels.IApp, engine *templating.Engine) error {
	return nil
}

func (p *SettingsAdmin) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	appInstance := ia.Core()
	musenalmApp, ok := ia.(*app.App)
	if !ok {
		return fmt.Errorf("unexpected app implementation %T", ia)
	}
	rg := router.Group(URL_SETTINGS_ADMIN)
	rg.BindFunc(middleware.Authenticated(appInstance))
	rg.BindFunc(middleware.IsAdmin())
	rg.GET("", p.pageHandler(engine, appInstance))
	rg.POST(URL_SETTINGS_SAVE, handleSettingSave(appInstance, URL_SETTINGS_ADMIN))
	rg.POST(URL_SETTINGS_DELETE, handleSettingDelete(appInstance, URL_SETTINGS_ADMIN))
	rg.POST(URL_SETTINGS_FTS5_REBUILD, handleFTS5Run(appInstance))
	rg.GET(URL_SETTINGS_FTS5_STATUS, handleFTS5Status(appInstance))
	rg.POST(URL_SETTINGS_GND_ENRICH, handleAgentGNDRun(musenalmApp))
	rg.GET(URL_SETTINGS_GND_STATUS, handleAgentGNDStatus(appInstance))
	return nil
}

type settingView struct {
	Key     string
	Value   string
	Updated types.DateTime
}

func (p *SettingsAdmin) pageHandler(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		data, err := settingsData(app)
		if err != nil {
			return engine.Response500(e, err, nil)
		}

		req := templating.NewRequest(e)
		data["csrf_token"] = ""
		if session := req.Session(); session != nil {
			data["csrf_token"] = session.Token
		}

		if msg := popFlashSuccess(e); msg != "" {
			data["success"] = msg
		}
		if errMsg := strings.TrimSpace(e.Request.URL.Query().Get("error")); errMsg != "" {
			data["error"] = errMsg
		}

		return engine.Response200(e, TEMPLATE_SETTINGS, data, pagemodels.LAYOUT_LOGIN_PAGES)
	}
}

func handleSettingSave(app core.App, redirectBase string) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if err := e.Request.ParseForm(); err != nil {
			return redirectSettingsError(e, redirectBase, "Formulardaten ungueltig.")
		}
		if err := req.CheckCSRF(e.Request.FormValue("csrf_token")); err != nil {
			return redirectSettingsError(e, redirectBase, err.Error())
		}

		key := strings.TrimSpace(e.Request.FormValue("key"))
		if key == "" {
			return redirectSettingsError(e, redirectBase, "Schluessel darf nicht leer sein.")
		}

		valueRaw := strings.TrimSpace(e.Request.FormValue("value"))
		value := parseSettingValue(valueRaw)

		collection, err := app.FindCollectionByNameOrId(dbmodels.SETTINGS_TABLE)
		if err != nil {
			return redirectSettingsError(e, redirectBase, "Einstellungen-Tabelle nicht verfuegbar.")
		}

		var record *core.Record
		existing, err := dbmodels.Settings_Key(app, key)
		if err != nil {
			if !isRecordNotFound(err) {
				return redirectSettingsError(e, redirectBase, "Konnte Einstellung nicht laden.")
			}
		} else if existing != nil {
			record = existing.ProxyRecord()
		}

		if record == nil {
			record = core.NewRecord(collection)
		}

		record.Set(dbmodels.KEY_FIELD, key)
		record.Set(dbmodels.VALUE_FIELD, value)
		if err := app.Save(record); err != nil {
			return redirectSettingsError(e, redirectBase, "Einstellung konnte nicht gespeichert werden.")
		}

		setFlashSuccess(e, "Einstellung gespeichert.")
		return e.Redirect(http.StatusSeeOther, redirectBase)
	}
}

func handleSettingDelete(app core.App, redirectBase string) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if err := e.Request.ParseForm(); err != nil {
			return redirectSettingsError(e, redirectBase, "Formulardaten ungueltig.")
		}
		if err := req.CheckCSRF(e.Request.FormValue("csrf_token")); err != nil {
			return redirectSettingsError(e, redirectBase, err.Error())
		}

		key := strings.TrimSpace(e.Request.FormValue("key"))
		if key == "" {
			return redirectSettingsError(e, redirectBase, "Schluessel darf nicht leer sein.")
		}

		record, err := dbmodels.Settings_Key(app, key)
		if err != nil {
			if isRecordNotFound(err) {
				setFlashSuccess(e, "Einstellung entfernt.")
				return e.Redirect(http.StatusSeeOther, redirectBase)
			}
			return redirectSettingsError(e, redirectBase, "Einstellung konnte nicht geladen werden.")
		}

		if err := app.Delete(record.ProxyRecord()); err != nil {
			return redirectSettingsError(e, redirectBase, "Einstellung konnte nicht entfernt werden.")
		}

		setFlashSuccess(e, "Einstellung entfernt.")
		return e.Redirect(http.StatusSeeOther, redirectBase)
	}
}

func settingsData(app core.App) (map[string]any, error) {
	settings, err := dbmodels.Settings_All(app)
	if err != nil {
		return nil, err
	}

	list := make([]settingView, 0, len(settings))
	for _, setting := range settings {
		if setting == nil {
			continue
		}
		list = append(list, settingView{
			Key:     setting.Key(),
			Value:   formatSettingValue(setting.Value()),
			Updated: setting.GetDateTime(dbmodels.UPDATED_FIELD),
		})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Key < list[j].Key
	})

	var lastRebuild string
	var lastRebuildDT types.DateTime
	if setting, err := dbmodels.Settings_Key(app, "fts5_last_rebuild"); err == nil && setting != nil {
		if dt, ok := parseSettingDateTime(setting.Value()); ok {
			lastRebuildDT = dt
			lastRebuild = formatSettingValue(dt)
		} else {
			lastRebuild = formatSettingValue(setting.Value())
		}
	}

	var gndLastRun string
	var gndLastRunDT types.DateTime
	if setting, err := dbmodels.Settings_Key(app, "agents_gnd_enrichment_last_run"); err == nil && setting != nil {
		if dt, ok := parseSettingDateTime(setting.Value()); ok {
			gndLastRunDT = dt
			gndLastRun = formatSettingValue(dt)
		} else {
			gndLastRun = formatSettingValue(setting.Value())
		}
	}

	return map[string]any{
		"settings":             list,
		"fts5_last_rebuild":    lastRebuild,
		"fts5_last_rebuild_dt": lastRebuildDT,
		"gnd_last_run":         gndLastRun,
		"gnd_last_run_dt":      gndLastRunDT,
	}, nil
}

func handleAgentGNDRun(musenalmApp *app.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if err := e.Request.ParseForm(); err != nil {
			return e.JSON(http.StatusBadRequest, map[string]any{"error": "Formulardaten ungueltig."})
		}
		if err := req.CheckCSRF(e.Request.FormValue("csrf_token")); err != nil {
			return e.JSON(http.StatusUnauthorized, map[string]any{"error": err.Error()})
		}

		status, err := app.StartAgentGNDEnrichment(musenalmApp, true)
		if err != nil {
			return e.JSON(http.StatusInternalServerError, map[string]any{"error": "GND-Anreicherung konnte nicht gestartet werden."})
		}
		musenalmApp.Logger().Info("Manual GND enrichment triggered", "status", status)
		return e.JSON(http.StatusAccepted, map[string]any{"success": true, "status": status})
	}
}

func handleAgentGNDStatus(coreApp core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		status := settingString(coreApp, "agents_gnd_enrichment_status")
		if status == "" {
			status = "idle"
		}
		message := normalizeGermanMessage(settingString(coreApp, "agents_gnd_enrichment_message"))
		errMsg := normalizeGermanMessage(settingString(coreApp, "agents_gnd_enrichment_error"))
		done := 0
		total := 0
		if setting, err := dbmodels.Settings_Key(coreApp, "agents_gnd_enrichment_done"); err == nil && setting != nil {
			done = parseSettingInt(setting.Value())
		}
		if setting, err := dbmodels.Settings_Key(coreApp, "agents_gnd_enrichment_total"); err == nil && setting != nil {
			total = parseSettingInt(setting.Value())
		}

		if snapshot, ok := app.AgentGNDStatus(); ok {
			if app.AgentGNDIsRunning() || status == "" || status == "idle" || status == "running" || status == "restarting" {
				status = snapshot.Status
				message = normalizeGermanMessage(snapshot.Message)
				errMsg = normalizeGermanMessage(snapshot.Error)
				done = snapshot.Done
				total = snapshot.Total
			}
		} else if (status == "running" || status == "restarting") && !app.AgentGNDIsRunning() {
			status = "aborted"
			message = "GND-Anreicherung wurde unterbrochen."
		}

		lastRun := ""
		if setting, err := dbmodels.Settings_Key(coreApp, "agents_gnd_enrichment_last_run"); err == nil && setting != nil {
			lastRun = formatSettingValue(setting.Value())
		}

		return e.JSON(http.StatusOK, map[string]any{
			"status":   status,
			"message":  message,
			"error":    errMsg,
			"done":     done,
			"total":    total,
			"last_run": lastRun,
		})
	}
}

func parseSettingValue(valueRaw string) any {
	if valueRaw == "" {
		return ""
	}
	var parsed any
	if err := json.Unmarshal([]byte(valueRaw), &parsed); err == nil {
		return parsed
	}
	return valueRaw
}

func formatSettingValue(value any) string {
	if value == nil {
		return ""
	}
	if formatted, ok := formatSettingDateTime(value); ok {
		return formatted
	}
	if str, ok := parseSettingString(value); ok && str != "" {
		return str
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(data)
}

func isRecordNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "no rows in result set") || strings.Contains(msg, "not found")
}

func redirectSettingsError(e *core.RequestEvent, baseURL, message string) error {
	redirect := fmt.Sprintf("%s?error=%s", baseURL, url.QueryEscape(message))
	return e.Redirect(http.StatusSeeOther, redirect)
}
