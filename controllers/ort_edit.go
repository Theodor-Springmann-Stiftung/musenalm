package controllers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/canonical"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func init() {
	app.Register(&OrtEditPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_ORT_EDIT_NAME,
			URL:      URL_ORT_EDIT,
			Template: TEMPLATE_ORT_EDIT,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

type OrtEditPage struct {
	pagemodels.StaticPage
}

func (p *OrtEditPage) Setup(r *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	coreApp := ia.Core()
	store := ia.GetCanonicalStore()

	rg := r.Group(URL_ORT)
	rg.BindFunc(middleware.IsAdminOrEditor())
	rg.GET(URL_ORT_EDIT, p.GET(engine, coreApp))
	rg.POST(URL_ORT_EDIT, p.POST(engine, coreApp, ia, store))
	rg.POST(URL_ORT_STATUS, postStatusHandler(coreApp, ia, statusHandlerSpec[*dbmodels.Place]{
		EntityName:  "place",
		LogIDField:  "place_id",
		NotFoundMsg: "Ort wurde nicht gefunden.",
		Load:        dbmodels.Places_ID,
		IDOf:        func(pl *dbmodels.Place) string { return pl.Id },
		StateOf:     func(pl *dbmodels.Place) string { return pl.EditState() },
		UpdatedOf:   func(pl *dbmodels.Place) types.DateTime { return pl.Updated() },
		Update:      store.UpdatePlaceStatus,
	}))
	rg.POST(URL_ORT_DELETE, postDeleteHandler(coreApp, ia, deleteHandlerSpec[*dbmodels.Place]{
		EntityName:  "place",
		LogIDField:  "place_id",
		NotFoundMsg: "Ort wurde nicht gefunden.",
		RedirectURL: URL_ORTE_REDIRECT,
		Load:        dbmodels.Places_ID,
		IDOf:        func(pl *dbmodels.Place) string { return pl.Id },
		Delete: func(tx core.App, pl *dbmodels.Place, effects *canonical.MutationEffects) error {
			return store.DeletePlace(tx, pl, canonical.DeleteOptions{}, effects)
		},
	}))

	newGroup := r.Group(URL_ORTE_NEW)
	newGroup.BindFunc(middleware.IsAdminOrEditor())
	newGroup.GET("", p.GETNew(engine, coreApp))
	newGroup.POST("", p.POSTNew(engine, coreApp, ia, store))
	return nil
}

type OrtEditResult struct {
	Place        *dbmodels.Place
	User         *dbmodels.User
	Prev         *dbmodels.Place
	Next         *dbmodels.Place
	PrevMusenalm *dbmodels.Place
	NextMusenalm *dbmodels.Place
	Entries      []*dbmodels.Entry
}

func NewOrtEditResult(app core.App, id string) (*OrtEditResult, error) {
	place, err := dbmodels.Places_ID(app, id)
	if err != nil {
		return nil, err
	}

	prev, next, prevMusenalm, nextMusenalm, err := tableDualNeighbors(
		app, dbmodels.PLACES_TABLE, dbmodels.Sort_Places_Name,
		func(pl *dbmodels.Place) int { return pl.MusenalmID() },
		func(pl *dbmodels.Place) string { return pl.Id },
		place.Id,
	)
	if err != nil {
		app.Logger().Error("Failed to load place neighbors", "place", place.Id, "error", err)
	}

	entries, err := placeEntries(app, place.Id)
	if err != nil {
		app.Logger().Error("Failed to load place entries", "place", place.Id, "error", err)
	}
	if len(entries) > 0 {
		dbmodels.Sort_Entries_Year_Title(entries)
	}

	return &OrtEditResult{
		Place:        place,
		User:         loadEditorUser(app, place.Editor(), "place", place.Id),
		Prev:         prev,
		Next:         next,
		PrevMusenalm: prevMusenalm,
		NextMusenalm: nextMusenalm,
		Entries:      entries,
	}, nil
}

func (p *OrtEditPage) GET(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		result, err := NewOrtEditResult(app, e.Request.PathValue("id"))
		if err != nil {
			return engine.Response404(e, err, map[string]any{})
		}
		return renderEditPage(engine, e, p.Template, p.Layout, result, "", false)
	}
}

func (p *OrtEditPage) GETNew(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		return p.renderNew(engine, app, e, "")
	}
}

func (p *OrtEditPage) renderNew(engine *templating.Engine, app core.App, e *core.RequestEvent, errMsg string) error {
	collection, err := app.FindCollectionByNameOrId(dbmodels.PLACES_TABLE)
	if err != nil {
		return engine.Response500(e, err, map[string]any{})
	}
	place := dbmodels.NewPlace(core.NewRecord(collection))
	place.SetEditState("Unknown")
	return renderEditPage(engine, e, p.Template, p.Layout, &OrtEditResult{
		Place:   place,
		Entries: []*dbmodels.Entry{},
	}, errMsg, true)
}

func (p *OrtEditPage) renderError(engine *templating.Engine, app core.App, e *core.RequestEvent, message string, formdata *ortEditForm) error {
	result, err := NewOrtEditResult(app, e.Request.PathValue("id"))
	if err != nil {
		return engine.Response404(e, err, map[string]any{})
	}
	if formdata != nil && result.Place != nil {
		formdata.applyTo(result.Place)
	}
	return renderEditPage(engine, e, p.Template, p.Layout, result, message, false)
}

type ortEditForm struct {
	CSRFToken  string `form:"csrf_token"`
	SaveAction string `form:"save_action"`
	Name       string `form:"name"`
	Pseudonyms string `form:"pseudonyms"`
	Annotation string `form:"annotation"`
	URI        string `form:"uri"`
	Fictional  bool   `form:"fictional"`
	Status     string `form:"status"`
	Comment    string `form:"edit_comment"`
}

func (f ortEditForm) toInput(editorID string) canonical.PlaceInput {
	return canonical.PlaceInput{
		Name:       f.Name,
		Pseudonyms: f.Pseudonyms,
		Annotation: f.Annotation,
		URI:        f.URI,
		Fictional:  f.Fictional,
		Status:     f.Status,
		Comment:    f.Comment,
		EditorID:   editorID,
	}
}

func (f ortEditForm) applyTo(place *dbmodels.Place) {
	place.SetName(strings.TrimSpace(f.Name))
	place.SetPseudonyms(strings.TrimSpace(f.Pseudonyms))
	place.SetAnnotation(strings.TrimSpace(f.Annotation))
	place.SetURI(strings.TrimSpace(f.URI))
	place.SetFictional(f.Fictional)
	place.SetEditState(strings.TrimSpace(f.Status))
	place.SetComment(strings.TrimSpace(f.Comment))
}

func (p *OrtEditPage) POST(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		req := templating.NewRequest(e)

		var formdata ortEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderError(engine, app, e, "Formulardaten ungültig.", nil)
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderError(engine, app, e, err.Error(), &formdata)
		}

		place, err := dbmodels.Places_ID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			return store.UpdatePlace(tx, place, formdata.toInput(req.EditorUserID()), effects)
		}); err != nil {
			app.Logger().Error("Failed to save place", "place_id", place.Id, "error", err)
			return p.renderError(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."), &formdata)
		}

		if strings.TrimSpace(formdata.SaveAction) == "view" {
			return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_REIHEN_PLACE_FILTER, strconv.Itoa(place.MusenalmID())))
		}
		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_ORT_EDIT_FORMAT, id))
	}
}

func (p *OrtEditPage) POSTNew(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)

		var formdata ortEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderNew(engine, app, e, "Formulardaten ungültig.")
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderNew(engine, app, e, err.Error())
		}

		var createdPlace *dbmodels.Place
		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			place, err := store.CreatePlace(tx, formdata.toInput(req.EditorUserID()), effects)
			if err != nil {
				return err
			}
			createdPlace = place
			return nil
		}); err != nil {
			app.Logger().Error("Failed to create place", "error", err)
			return p.renderNew(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."))
		}
		if createdPlace == nil {
			return p.renderNew(engine, app, e, "Speichern fehlgeschlagen.")
		}

		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_ORT_EDIT_REDIRECT, createdPlace.Id))
	}
}

func placeEntries(app core.App, placeID string) ([]*dbmodels.Entry, error) {
	entries := []*dbmodels.Entry{}
	err := app.RecordQuery(dbmodels.ENTRIES_TABLE).
		Where(dbx.NewExp(
			dbmodels.PLACES_TABLE+" = {:id} OR (json_valid("+dbmodels.PLACES_TABLE+") = 1 AND EXISTS (SELECT 1 FROM json_each("+dbmodels.PLACES_TABLE+") WHERE value = {:id}))",
			dbx.Params{"id": placeID},
		)).
		All(&entries)
	return entries, err
}
