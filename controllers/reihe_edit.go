package controllers

import (
	"encoding/json"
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
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func init() {
	app.Register(&ReiheEditPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_REIHE_EDIT_NAME,
			URL:      URL_REIHE_EDIT,
			Template: TEMPLATE_REIHE_EDIT,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

type ReiheEditPage struct {
	pagemodels.StaticPage
}

func (p *ReiheEditPage) Setup(r *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	coreApp := ia.Core()
	store := ia.GetCanonicalStore()

	rg := r.Group(URL_REIHE_ADMIN_BASE)
	rg.BindFunc(middleware.IsAdminOrEditor())
	rg.GET(URL_REIHE_EDIT, p.GET(engine, coreApp))
	rg.POST(URL_REIHE_EDIT, p.POST(engine, coreApp, ia, store))
	rg.POST(URL_REIHE_STATUS, postStatusHandler(coreApp, ia, statusHandlerSpec[*dbmodels.Series]{
		EntityName:  "series",
		LogIDField:  "series_id",
		NotFoundMsg: "Reihe wurde nicht gefunden.",
		Load:        dbmodels.Series_MusenalmID,
		IDOf:        func(s *dbmodels.Series) string { return s.Id },
		StateOf:     func(s *dbmodels.Series) string { return s.EditState() },
		UpdatedOf:   func(s *dbmodels.Series) types.DateTime { return s.Updated() },
		Update:      store.UpdateSeriesStatus,
	}))
	rg.POST(URL_REIHE_DELETE, postDeleteHandler(coreApp, ia, deleteHandlerSpec[*dbmodels.Series]{
		EntityName:  "series",
		LogIDField:  "series_id",
		NotFoundMsg: "Reihe wurde nicht gefunden.",
		RedirectURL: URL_REIHEN_REDIRECT,
		Load:        dbmodels.Series_MusenalmID,
		IDOf:        func(s *dbmodels.Series) string { return s.Id },
		Delete: func(tx core.App, s *dbmodels.Series, effects *canonical.MutationEffects) error {
			return store.DeleteSeries(tx, s, canonical.DeleteOptions{}, effects)
		},
	}))

	newGroup := r.Group(URL_REIHEN_NEW)
	newGroup.BindFunc(middleware.IsAdminOrEditor())
	newGroup.GET("", p.GETNew(engine, coreApp))
	newGroup.POST("", p.POSTNew(engine, coreApp, ia, store))
	return nil
}

type ReiheEditResult struct {
	Series            *dbmodels.Series
	User              *dbmodels.User
	Prev              *dbmodels.Series
	Next              *dbmodels.Series
	PrevMusenalm      *dbmodels.Series
	NextMusenalm      *dbmodels.Series
	Entries           []*dbmodels.Entry
	Contents          []*dbmodels.Content
	ContentEntries    map[string]*dbmodels.Entry
	ContentTypes      map[string][]string
	PreferredEntries  []*dbmodels.Entry
	PreferredEntryIDs map[string]bool
	HasCustomOrder    bool
	EntryOrderJSON    string
}

func NewReiheEditResult(app core.App, id string) (*ReiheEditResult, error) {
	series, err := dbmodels.Series_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	prev, next, prevMusenalm, nextMusenalm, err := tableDualNeighbors(
		app, dbmodels.SERIES_TABLE, dbmodels.Sort_Series_Title,
		func(s *dbmodels.Series) int { return s.MusenalmID() },
		func(s *dbmodels.Series) string { return s.Id },
		series.Id,
	)
	if err != nil {
		app.Logger().Error("Failed to load series neighbors", "series", series.Id, "error", err)
	}

	entryOrder := series.EntryOrder()
	entries, _, err := Entries_Series_IDs(app, []any{series.Id})
	if err != nil {
		app.Logger().Error("Failed to load series entries", "series", series.Id, "error", err)
	}
	if len(entries) > 0 {
		dbmodels.SortEntriesForSeries(entries, entryOrder)
	}

	contents, contentEntries, contentTypes, err := seriesContentsDetails(app, entries)
	if err != nil {
		app.Logger().Error("Failed to load series contents", "series", series.Id, "error", err)
	}
	if len(contents) > 0 {
		dbmodels.Sort_Contents_Numbering(contents)
	}

	preferredEntries, err := preferredSeriesEntries(app, series.Id)
	if err != nil {
		app.Logger().Error("Failed to load preferred series entries", "series", series.Id, "error", err)
	}
	preferredEntryIDs := make(map[string]bool, len(preferredEntries))
	for _, entry := range preferredEntries {
		if entry != nil && entry.Id != "" {
			preferredEntryIDs[entry.Id] = true
		}
	}
	if len(preferredEntries) > 0 {
		dbmodels.SortEntriesForSeries(preferredEntries, entryOrder)
	}

	return &ReiheEditResult{
		Series:            series,
		User:              loadEditorUser(app, series.Editor(), "series", series.Id),
		Prev:              prev,
		Next:              next,
		PrevMusenalm:      prevMusenalm,
		NextMusenalm:      nextMusenalm,
		Entries:           entries,
		Contents:          contents,
		ContentEntries:    contentEntries,
		ContentTypes:      contentTypes,
		PreferredEntries:  preferredEntries,
		PreferredEntryIDs: preferredEntryIDs,
		HasCustomOrder:    len(entryOrder) > 0,
		EntryOrderJSON:    marshalEntryOrderJSON(entryOrder),
	}, nil
}

func marshalEntryOrderJSON(order []string) string {
	if len(order) == 0 {
		return "[]"
	}
	if encoded, err := json.Marshal(order); err == nil {
		return string(encoded)
	}
	return "[]"
}

func (p *ReiheEditPage) GET(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		result, err := NewReiheEditResult(app, e.Request.PathValue("id"))
		if err != nil {
			return engine.Response404(e, err, map[string]any{})
		}
		return renderEditPage(engine, e, p.Template, p.Layout, result, "", false)
	}
}

func (p *ReiheEditPage) GETNew(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		return p.renderNew(engine, app, e, "")
	}
}

func (p *ReiheEditPage) renderNew(engine *templating.Engine, app core.App, e *core.RequestEvent, errMsg string) error {
	collection, err := app.FindCollectionByNameOrId(dbmodels.SERIES_TABLE)
	if err != nil {
		return engine.Response500(e, err, map[string]any{})
	}
	series := dbmodels.NewSeries(core.NewRecord(collection))
	series.SetEditState("Unknown")
	return renderEditPage(engine, e, p.Template, p.Layout, &ReiheEditResult{
		Series:           series,
		Entries:          []*dbmodels.Entry{},
		Contents:         []*dbmodels.Content{},
		ContentEntries:   map[string]*dbmodels.Entry{},
		ContentTypes:     map[string][]string{},
		PreferredEntries: []*dbmodels.Entry{},
	}, errMsg, true)
}

func (p *ReiheEditPage) renderError(engine *templating.Engine, app core.App, e *core.RequestEvent, message string, formdata *reiheEditForm) error {
	result, err := NewReiheEditResult(app, e.Request.PathValue("id"))
	if err != nil {
		return engine.Response404(e, err, map[string]any{})
	}
	if formdata != nil && result.Series != nil {
		formdata.applyTo(result.Series)
		if order, update, err := parseSeriesEntryOrderForm(formdata.EntryOrderMode, formdata.EntryOrder); err == nil && update {
			result.HasCustomOrder = len(order) > 0
			result.EntryOrderJSON = marshalEntryOrderJSON(order)
			dbmodels.SortEntriesForSeries(result.Entries, order)
		}
	}
	return renderEditPage(engine, e, p.Template, p.Layout, result, message, false)
}

func seriesContentsDetails(app core.App, entries []*dbmodels.Entry) ([]*dbmodels.Content, map[string]*dbmodels.Entry, map[string][]string, error) {
	if len(entries) == 0 {
		return []*dbmodels.Content{}, map[string]*dbmodels.Entry{}, map[string][]string{}, nil
	}
	entryMap := make(map[string]*dbmodels.Entry, len(entries))
	contents := []*dbmodels.Content{}
	typeMap := make(map[string][]string)
	for _, entry := range entries {
		entryMap[entry.Id] = entry
		entryContents, err := dbmodels.Contents_Entry(app, entry.Id)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, content := range entryContents {
			contents = append(contents, content)
			typeMap[content.Id] = append(typeMap[content.Id], content.MusenalmType()...)
		}
	}
	return contents, entryMap, typeMap, nil
}

func preferredSeriesEntries(app core.App, seriesID string) ([]*dbmodels.Entry, error) {
	return dbmodels.Entries_Series(app, seriesID)
}

type reiheEditForm struct {
	CSRFToken      string `form:"csrf_token"`
	SaveAction     string `form:"save_action"`
	Title          string `form:"title"`
	Pseudonyms     string `form:"pseudonyms"`
	Annotation     string `form:"annotation"`
	References     string `form:"references"`
	Frequency      string `form:"frequency"`
	Status         string `form:"status"`
	Comment        string `form:"edit_comment"`
	EntryOrderMode string `form:"entry_order_mode"`
	EntryOrder     string `form:"entry_order"`
}

func (f reiheEditForm) toInput(editorID string, entryOrder []string, updateEntryOrder bool) canonical.SeriesInput {
	return canonical.SeriesInput{
		Title:            f.Title,
		Pseudonyms:       f.Pseudonyms,
		Annotation:       f.Annotation,
		References:       f.References,
		Frequency:        f.Frequency,
		Status:           f.Status,
		Comment:          f.Comment,
		EditorID:         editorID,
		EntryOrder:       entryOrder,
		UpdateEntryOrder: updateEntryOrder,
	}
}

func (f reiheEditForm) applyTo(series *dbmodels.Series) {
	series.SetTitle(strings.TrimSpace(f.Title))
	series.SetPseudonyms(strings.TrimSpace(f.Pseudonyms))
	series.SetAnnotation(strings.TrimSpace(f.Annotation))
	series.SetReferences(strings.TrimSpace(f.References))
	series.SetFrequency(strings.TrimSpace(f.Frequency))
	series.SetEditState(strings.TrimSpace(f.Status))
	series.SetComment(strings.TrimSpace(f.Comment))
}

func parseSeriesEntryOrderForm(mode string, rawJSON string) ([]string, bool, error) {
	switch strings.TrimSpace(mode) {
	case "":
		return nil, false, nil
	case "default":
		return nil, true, nil
	case "custom":
		rawJSON = strings.TrimSpace(rawJSON)
		if rawJSON == "" {
			return nil, true, nil
		}
		var ids []string
		if err := json.Unmarshal([]byte(rawJSON), &ids); err != nil {
			return nil, false, fmt.Errorf("ungültige Reihenfolge der Bände")
		}
		return dbmodels.NormalizeSeriesEntryOrder(ids, nil), true, nil
	default:
		return nil, false, fmt.Errorf("ungültiger Sortiermodus")
	}
}

func (p *ReiheEditPage) POST(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		req := templating.NewRequest(e)

		var formdata reiheEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderError(engine, app, e, "Formulardaten ungültig.", nil)
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderError(engine, app, e, err.Error(), &formdata)
		}

		series, err := dbmodels.Series_MusenalmID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		entryOrder, updateEntryOrder, err := parseSeriesEntryOrderForm(formdata.EntryOrderMode, formdata.EntryOrder)
		if err != nil {
			return p.renderError(engine, app, e, err.Error(), &formdata)
		}

		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			return store.UpdateSeries(tx, series, formdata.toInput(req.EditorUserID(), entryOrder, updateEntryOrder), effects)
		}); err != nil {
			app.Logger().Error("Failed to save series", "series_id", series.Id, "error", err)
			return p.renderError(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."), &formdata)
		}

		if strings.TrimSpace(formdata.SaveAction) == "view" {
			return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_REIHE_VIEW_FORMAT, id))
		}
		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_REIHE_EDIT_FORMAT, id))
	}
}

func (p *ReiheEditPage) POSTNew(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)

		var formdata reiheEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderNew(engine, app, e, "Formulardaten ungültig.")
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderNew(engine, app, e, err.Error())
		}

		var createdSeries *dbmodels.Series
		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			series, err := store.CreateSeries(tx, formdata.toInput(req.EditorUserID(), nil, false), effects)
			if err != nil {
				return err
			}
			createdSeries = series
			return nil
		}); err != nil {
			app.Logger().Error("Failed to create series", "error", err)
			return p.renderNew(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."))
		}
		if createdSeries == nil {
			return p.renderNew(engine, app, e, "Speichern fehlgeschlagen.")
		}

		setFlashSuccess(e, "Reihe erstellt.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_REIHE_EDIT_FORMAT, strconv.Itoa(createdSeries.MusenalmID())))
	}
}
