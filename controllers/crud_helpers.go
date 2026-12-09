package controllers

import (
	"net/http"
	"sort"
	"time"

	"github.com/Theodor-Springmann-Stiftung/musenalm/canonical"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

type csrfPayload struct {
	CSRFToken string `json:"csrf_token" form:"csrf_token"`
}

func loadEditorUser(app core.App, editorID, entityName, recordID string) *dbmodels.User {
	if editorID == "" {
		return nil
	}
	u, err := dbmodels.Users_ID(app, editorID)
	if err != nil {
		app.Logger().Error("Failed to load user for "+entityName+" editor", entityName, recordID, "error", err)
		return nil
	}
	return u
}

func sliceNeighbors[T any](items []T, match func(T) bool) (prev, next T) {
	for i, item := range items {
		if !match(item) {
			continue
		}
		if i > 0 {
			prev = items[i-1]
		}
		if i+1 < len(items) {
			next = items[i+1]
		}
		return prev, next
	}
	return prev, next
}

func tableDualNeighbors[T any](
	app core.App,
	table string,
	sortAlpha func([]T),
	musenalmID func(T) int,
	idOf func(T) string,
	currentID string,
) (prev, next, prevMusenalm, nextMusenalm T, err error) {
	items := []T{}
	if err = app.RecordQuery(table).All(&items); err != nil || len(items) == 0 {
		return prev, next, prevMusenalm, nextMusenalm, err
	}
	match := func(item T) bool { return idOf(item) == currentID }

	sortAlpha(items)
	prev, next = sliceNeighbors(items, match)

	sort.Slice(items, func(i, j int) bool {
		return musenalmID(items[i]) < musenalmID(items[j])
	})
	prevMusenalm, nextMusenalm = sliceNeighbors(items, match)
	return prev, next, prevMusenalm, nextMusenalm, nil
}

func renderEditPage(
	engine *templating.Engine,
	e *core.RequestEvent,
	template, layout string,
	result any,
	errMsg string,
	isNew bool,
) error {
	req := templating.NewRequest(e)
	data := map[string]any{
		"result":     result,
		"csrf_token": req.Session().Token,
		"cancel_url": cancelURLFromHeader(e),
	}
	if isNew {
		data["is_new"] = true
	}
	if errMsg != "" {
		data["error"] = errMsg
	} else if !isNew {
		if msg := popFlashSuccess(e); msg != "" {
			data["success"] = msg
		}
	}
	return engine.Response200(e, template, data, layout)
}

func bindJSONWithCSRF[T any](e *core.RequestEvent, tokenOf func(*T) string) (*templating.Request, *T, error) {
	req := templating.NewRequest(e)
	var payload T
	if err := e.BindBody(&payload); err != nil {
		return req, nil, e.JSON(http.StatusBadRequest, map[string]any{"error": "Ungültige Formulardaten."})
	}
	if err := req.CheckCSRF(tokenOf(&payload)); err != nil {
		return req, nil, e.JSON(http.StatusBadRequest, map[string]any{"error": err.Error()})
	}
	return req, &payload, nil
}

type statusHandlerSpec[T any] struct {
	EntityName  string
	LogIDField  string
	NotFoundMsg string
	Load        func(core.App, string) (T, error)
	IDOf        func(T) string
	StateOf     func(T) string
	UpdatedOf   func(T) types.DateTime
	Update      func(tx core.App, rec T, status, editorID string, effects *canonical.MutationEffects) error
}

func postStatusHandler[T any](app core.App, ia pagemodels.IApp, spec statusHandlerSpec[T]) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		req, payload, respErr := bindJSONWithCSRF(e, func(p *statusUpdatePayload) string { return p.CSRFToken })
		if payload == nil {
			return respErr
		}

		rec, err := spec.Load(app, id)
		if err != nil {
			return e.JSON(http.StatusNotFound, map[string]any{"error": spec.NotFoundMsg})
		}

		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			return spec.Update(tx, rec, payload.Status, req.EditorUserID(), effects)
		}); err != nil {
			app.Logger().Error("Failed to update "+spec.EntityName+" status", spec.LogIDField, spec.IDOf(rec), "error", err)
			return e.JSON(canonicalHTTPStatus(err, http.StatusInternalServerError), map[string]any{
				"error": canonicalErrorMessage(err, "Status konnte nicht gespeichert werden."),
			})
		}

		if fresh, err := spec.Load(app, id); err == nil {
			rec = fresh
		}

		return e.JSON(http.StatusOK, map[string]any{
			"success":     true,
			"status":      spec.StateOf(rec),
			"last_edited": spec.UpdatedOf(rec).Time().Format(time.RFC3339Nano),
		})
	}
}

type deleteHandlerSpec[T any] struct {
	EntityName  string
	LogIDField  string
	NotFoundMsg string
	RedirectURL string
	Load        func(core.App, string) (T, error)
	IDOf        func(T) string
	Delete      func(tx core.App, rec T, effects *canonical.MutationEffects) error
}

func postDeleteHandler[T any](app core.App, ia pagemodels.IApp, spec deleteHandlerSpec[T]) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		_, payload, respErr := bindJSONWithCSRF(e, func(p *csrfPayload) string { return p.CSRFToken })
		if payload == nil {
			return respErr
		}

		rec, err := spec.Load(app, id)
		if err != nil {
			return e.JSON(http.StatusNotFound, map[string]any{"error": spec.NotFoundMsg})
		}

		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			return spec.Delete(tx, rec, effects)
		}); err != nil {
			app.Logger().Error("Failed to delete "+spec.EntityName, spec.LogIDField, spec.IDOf(rec), "error", err)
			return e.JSON(canonicalHTTPStatus(err, http.StatusInternalServerError), map[string]any{
				"error": canonicalErrorMessage(err, "Löschen fehlgeschlagen."),
			})
		}

		return e.JSON(http.StatusOK, map[string]any{
			"success":  true,
			"redirect": spec.RedirectURL,
		})
	}
}
