package controllers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/canonical"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/functions"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func init() {
	musapp.Register(&AlmanachEditPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_ALMANACH_EDIT_NAME,
			URL:      URL_ALMANACH_EDIT,
			Template: TEMPLATE_ALMANACH_EDIT,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

type AlmanachEditPage struct {
	pagemodels.StaticPage
}

func (p *AlmanachEditPage) Setup(r *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	coreApp := ia.Core()
	store := ia.GetCanonicalStore()

	rg := r.Group(URL_ALMANACH_ADMIN_BASE)
	rg.BindFunc(middleware.IsAdminOrEditor())
	rg.GET(URL_ALMANACH_EDIT, p.GET(engine, coreApp, ia))
	rg.POST(URL_ALMANACH_STATUS, postStatusHandler(coreApp, ia, statusHandlerSpec[*dbmodels.Entry]{
		EntityName:  "almanach",
		LogIDField:  "entry_id",
		NotFoundMsg: "Band wurde nicht gefunden.",
		Load:        dbmodels.Entries_MusenalmID,
		IDOf:        func(en *dbmodels.Entry) string { return en.Id },
		StateOf:     func(en *dbmodels.Entry) string { return en.EditState() },
		UpdatedOf:   func(en *dbmodels.Entry) types.DateTime { return en.Updated() },
		Update:      store.UpdateEntryStatus,
	}))
	rg.POST(URL_ALMANACH_EDIT+"save", p.POSTSave(coreApp, ia, store))
	rg.POST(URL_ALMANACH_EDIT+"delete", postDeleteHandler(coreApp, ia, deleteHandlerSpec[*dbmodels.Entry]{
		EntityName:  "almanach entry",
		LogIDField:  "entry_id",
		NotFoundMsg: "Band wurde nicht gefunden.",
		RedirectURL: URL_ALMANACH_REIHEN_REDIRECT,
		Load:        dbmodels.Entries_MusenalmID,
		IDOf:        func(en *dbmodels.Entry) string { return en.Id },
		Delete: func(tx core.App, en *dbmodels.Entry, effects *canonical.MutationEffects) error {
			return store.DeleteEntry(tx, en, canonical.DeleteOptions{}, effects)
		},
	}))

	newGroup := r.Group(URL_ALMANACH_NEW)
	newGroup.BindFunc(middleware.IsAdminOrEditor())
	newGroup.GET("", p.GETNew(engine, coreApp))
	newGroup.POST(URL_ALMANACH_NEW_SAVE, p.POSTNewSave(coreApp, ia, store))
	return nil
}

func (p *AlmanachEditPage) renderForm(engine *templating.Engine, app core.App, e *core.RequestEvent, result *AlmanachEditResult, filters BeitraegeFilterParameters, isNew bool) error {
	req := templating.NewRequest(e)
	data := map[string]any{
		"result":           result,
		"filters":          filters,
		"csrf_token":       req.Session().Token,
		"item_types":       dbmodels.ITEM_TYPE_VALUES,
		"agent_relations":  dbmodels.AGENT_RELATIONS,
		"language_options": dbmodels.LANGUAGE_VALUES,
		"cancel_url":       cancelURLFromHeader(e),
	}
	if allPlaces, err := dbmodels.Places_All(app); err == nil {
		dbmodels.Sort_Places_Name(allPlaces)
		data["place_options"] = allPlaces
	}
	if isNew {
		data["is_new"] = true
	} else if msg := popFlashSuccess(e); msg != "" {
		data["success"] = msg
	}
	return engine.Response200(e, p.Template, data, p.Layout)
}

func (p *AlmanachEditPage) GET(engine *templating.Engine, app core.App, ma pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		filters := NewBeitraegeFilterParameters(e)
		displayApp, _ := ma.(*musapp.App)
		result, err := NewAlmanachEditResult(app, displayApp, e.Request.PathValue("id"), filters)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		return p.renderForm(engine, app, e, result, filters, false)
	}
}

func (p *AlmanachEditPage) GETNew(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		collection, err := app.FindCollectionByNameOrId(dbmodels.ENTRIES_TABLE)
		if err != nil {
			return engine.Response500(e, err, map[string]any{})
		}
		entry := dbmodels.NewEntry(core.NewRecord(collection))
		entry.SetEditState("Unknown")

		result := &AlmanachEditResult{
			Series: []*dbmodels.Series{},
			Places: []*dbmodels.Place{},
			Agents: map[string]*dbmodels.Agent{},
			AlmanachResult: AlmanachResult{
				Entry:           entry,
				SeriesRelations: []*dbmodels.REntriesSeries{},
				Contents:        []*dbmodels.Content{},
				Items:           []*dbmodels.Item{},
				EntriesSeries:   map[string]*dbmodels.REntriesSeries{},
				EntriesAgents:   []*dbmodels.REntriesAgents{},
				ContentsAgents:  map[string][]*dbmodels.RContentsAgents{},
				Types:           []string{},
			},
		}
		return p.renderForm(engine, app, e, result, NewBeitraegeFilterParameters(e), true)
	}
}

type AlmanachEditResult struct {
	NextByID    *dbmodels.Entry
	PrevByID    *dbmodels.Entry
	NextByTitle *dbmodels.Entry
	PrevByTitle *dbmodels.Entry
	User        *dbmodels.User
	Series      []*dbmodels.Series
	Places      []*dbmodels.Place
	Agents      map[string]*dbmodels.Agent
	AlmanachResult
}

func NewAlmanachEditResult(app core.App, displayApp *musapp.App, id string, filters BeitraegeFilterParameters) (*AlmanachEditResult, error) {
	result, err := NewAlmanachResult(app, id, filters)
	if err != nil {
		return nil, err
	}
	result.ContentAgentDisplays = buildContentAgentDisplays(result.Contents, result.ContentsAgents, displayApp)
	result.ActiveContentNumberReservation, err = dbmodels.ActiveContentNumberReservationForEntry(app, result.Entry.Id)
	if err != nil {
		return nil, err
	}

	prevByTitle, nextByTitle, err := entryNeighborsByPreferredTitle(app, result.Entry.Id)
	if err != nil {
		app.Logger().Error("Failed to load entry neighbors", "entry", result.Entry.Id, "error", err)
	}

	series := []*dbmodels.Series{}
	sids := make([]any, 0, len(result.SeriesRelations)+1)
	if sid := result.Entry.Series(); sid != "" {
		sids = append(sids, sid)
	}
	for _, rel := range result.SeriesRelations {
		if rel != nil && rel.Series() != "" {
			sids = append(sids, rel.Series())
		}
	}
	if len(sids) > 0 {
		if series, err = dbmodels.Series_IDs(app, sids); err != nil {
			return nil, err
		}
		dbmodels.Sort_Series_Title(series)
	}

	places := []*dbmodels.Place{}
	if placeIDs := result.Entry.Places(); len(placeIDs) > 0 {
		placeIDsAny := make([]any, len(placeIDs))
		for i, placeID := range placeIDs {
			placeIDsAny[i] = placeID
		}
		if places, err = dbmodels.Places_IDs(app, placeIDsAny); err != nil {
			return nil, err
		}
		dbmodels.Sort_Places_Name(places)
	}

	agents := map[string]*dbmodels.Agent{}
	if len(result.EntriesAgents) > 0 {
		aids := make([]any, 0, len(result.EntriesAgents))
		for _, rel := range result.EntriesAgents {
			if rel != nil && rel.Agent() != "" {
				aids = append(aids, rel.Agent())
			}
		}
		if len(aids) > 0 {
			loadedAgents, err := dbmodels.Agents_IDs(app, aids)
			if err != nil {
				return nil, err
			}
			for _, agent := range loadedAgents {
				agents[agent.Id] = agent
			}
		}
	}

	return &AlmanachEditResult{
		User:           loadEditorUser(app, result.Entry.Editor(), "entry", result.Entry.Id),
		Series:         series,
		Places:         places,
		Agents:         agents,
		AlmanachResult: *result,
		NextByID:       result.Entry.Next(app),
		PrevByID:       result.Entry.Prev(app),
		NextByTitle:    nextByTitle,
		PrevByTitle:    prevByTitle,
	}, nil
}

func saveEntrySubResources(tx core.App, store *canonical.Store, entry *dbmodels.Entry, payload *almanachEditPayload, effects *canonical.MutationEffects) error {
	if err := store.SaveEntryItems(tx, entry, canonicalItemInputs(payload.Items), payload.DeletedItemIDs); err != nil {
		return err
	}
	if err := store.SaveEntrySeriesRelations(tx, entry, payload.PreferredSeriesID, canonicalEntrySeriesRelationInputs(payload.SeriesRelations), canonicalNewEntrySeriesRelationInputs(payload.NewSeriesRelations), payload.DeletedSeriesRelationIDs, effects); err != nil {
		return err
	}
	return store.SaveEntryAgentRelations(tx, entry, canonicalRelationInputs(payload.AgentRelations), canonicalNewRelationInputs(payload.NewAgentRelations), payload.DeletedAgentRelationIDs, effects)
}

func (p *AlmanachEditPage) POSTSave(app core.App, ma pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		req, payload, respErr := bindJSONWithCSRF(e, func(p *almanachEditPayload) string { return p.CSRFToken })
		if payload == nil {
			return respErr
		}

		entry, err := dbmodels.Entries_MusenalmID(app, id)
		if err != nil {
			return e.JSON(http.StatusNotFound, map[string]any{"error": "Band wurde nicht gefunden."})
		}

		if err := runCanonicalMutation(app, ma, func(tx core.App, effects *canonical.MutationEffects) error {
			if err := store.UpdateEntry(tx, entry, canonicalEntryInput(payload, req.EditorUserID()), effects); err != nil {
				return err
			}
			return saveEntrySubResources(tx, store, entry, payload, effects)
		}); err != nil {
			app.Logger().Error("Failed to save almanach entry", "entry_id", entry.Id, "error", err)
			return e.JSON(canonicalHTTPStatus(err, http.StatusInternalServerError), map[string]any{
				"error": canonicalErrorMessage(err, "Speichern fehlgeschlagen."),
			})
		}

		if freshEntry, err := dbmodels.Entries_MusenalmID(app, id); err == nil {
			entry = freshEntry
		}

		updatedInfo := map[string]string{
			"raw":  entry.Updated().Time().Format(time.RFC3339Nano),
			"date": functions.GermanDate(entry.Updated()),
			"time": functions.GermanTime(entry.Updated()),
		}
		if user := req.User(); user != nil && strings.TrimSpace(user.Name) != "" {
			updatedInfo["user"] = user.Name
		}

		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.JSON(http.StatusOK, map[string]any{
			"success":  true,
			"message":  "Änderungen gespeichert.",
			"updated":  updatedInfo,
			"redirect": fmt.Sprintf(URL_ALMANACH_VIEW_FORMAT, id),
		})
	}
}

func (p *AlmanachEditPage) POSTNewSave(app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		req, payload, respErr := bindJSONWithCSRF(e, func(p *almanachEditPayload) string { return p.CSRFToken })
		if payload == nil {
			return respErr
		}

		var entry *dbmodels.Entry
		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			newEntry, err := store.CreateEntry(tx, canonicalEntryInput(payload, req.EditorUserID()), effects)
			if err != nil {
				return err
			}
			if err := saveEntrySubResources(tx, store, newEntry, payload, effects); err != nil {
				return err
			}
			entry = newEntry
			return nil
		}); err != nil {
			app.Logger().Error("Failed to create almanach entry", "error", err)
			return e.JSON(canonicalHTTPStatus(err, http.StatusInternalServerError), map[string]any{
				"error": canonicalErrorMessage(err, "Speichern fehlgeschlagen."),
			})
		}

		redirect := URL_HOME
		if entry != nil {
			redirect = fmt.Sprintf(URL_ALMANACH_EDIT_FORMAT, fmt.Sprintf("%d", entry.MusenalmID()))
		}
		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.JSON(http.StatusOK, map[string]any{
			"success":  true,
			"message":  "Änderungen gespeichert.",
			"redirect": redirect,
		})
	}
}

type almanachEditPayload struct {
	CSRFToken                string                             `json:"csrf_token"`
	Entry                    almanachEntryPayload               `json:"entry"`
	Languages                []string                           `json:"languages"`
	Places                   []string                           `json:"places"`
	PreferredSeriesID        string                             `json:"preferred_series_id"`
	Items                    []almanachItemPayload              `json:"items"`
	DeletedItemIDs           []string                           `json:"deleted_item_ids"`
	SeriesRelations          []almanachSeriesRelationPayload    `json:"series_relations"`
	NewSeriesRelations       []almanachNewSeriesRelationPayload `json:"new_series_relations"`
	DeletedSeriesRelationIDs []string                           `json:"deleted_series_relation_ids"`
	AgentRelations           []almanachRelationPayload          `json:"agent_relations"`
	NewAgentRelations        []almanachNewRelationPayload       `json:"new_agent_relations"`
	DeletedAgentRelationIDs  []string                           `json:"deleted_agent_relation_ids"`
}

type almanachEntryPayload struct {
	PreferredTitle          string `json:"preferred_title"`
	Title                   string `json:"title"`
	ParallelTitle           string `json:"parallel_title"`
	Subtitle                string `json:"subtitle"`
	VariantTitle            string `json:"variant_title"`
	Incipit                 string `json:"incipit"`
	ResponsibilityStatement string `json:"responsibility_statement"`
	Pseudonym               bool   `json:"pseudonym"`
	PublicationStatement    string `json:"publication_statement"`
	PlaceStatement          string `json:"place_statement"`
	Edition                 string `json:"edition"`
	Annotation              string `json:"annotation"`
	EditComment             string `json:"edit_comment"`
	Extent                  string `json:"extent"`
	Dimensions              string `json:"dimensions"`
	References              string `json:"references"`
	Status                  string `json:"status"`
	Year                    *int   `json:"year"`
}

type almanachItemPayload struct {
	ID         string   `json:"id"`
	Owner      string   `json:"owner"`
	Identifier string   `json:"identifier"`
	Location   string   `json:"location"`
	Media      []string `json:"media"`
	Annotation string   `json:"annotation"`
	URI        string   `json:"uri"`
	Public     bool     `json:"public"`
	Basis      bool     `json:"basis"`
}

type almanachRelationPayload struct {
	ID        string `json:"id"`
	TargetID  string `json:"target_id"`
	Type      string `json:"type"`
	Uncertain bool   `json:"uncertain"`
}

type almanachNewRelationPayload struct {
	TargetID  string `json:"target_id"`
	Type      string `json:"type"`
	Uncertain bool   `json:"uncertain"`
}

type almanachSeriesRelationPayload struct {
	ID         string `json:"id"`
	TargetID   string `json:"target_id"`
	Annotation string `json:"annotation"`
}

type almanachNewSeriesRelationPayload struct {
	TargetID   string `json:"target_id"`
	Annotation string `json:"annotation"`
}
