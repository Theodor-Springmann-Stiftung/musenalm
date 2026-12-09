package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	musenalmapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/canonical"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	gndprovider "github.com/Theodor-Springmann-Stiftung/musenalm/providers/gnd"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func init() {
	musenalmapp.Register(&PersonEditPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_PERSON_EDIT_NAME,
			URL:      URL_PERSON_EDIT,
			Template: TEMPLATE_PERSON_EDIT,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

type PersonEditPage struct {
	pagemodels.StaticPage
}

func (p *PersonEditPage) Setup(r *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	coreApp := ia.Core()
	store := ia.GetCanonicalStore()
	musenalmApp, ok := ia.(*musenalmapp.App)
	if !ok {
		return fmt.Errorf("unexpected app implementation %T", ia)
	}

	rg := r.Group(URL_PERSON_EDIT_BASE)
	rg.BindFunc(middleware.IsAdminOrEditor())
	rg.GET(URL_PERSON_EDIT, p.GET(engine, coreApp))
	rg.GET(URL_PERSON_EDIT_SLASH, p.GET(engine, coreApp))
	rg.POST(URL_PERSON_EDIT, p.POST(engine, coreApp, ia, store))
	rg.POST(URL_PERSON_EDIT_SLASH, p.POST(engine, coreApp, ia, store))
	rg.POST(URL_PERSON_STATUS, postStatusHandler(coreApp, ia, statusHandlerSpec[*dbmodels.Agent]{
		EntityName:  "agent",
		LogIDField:  "agent_id",
		NotFoundMsg: "Person wurde nicht gefunden.",
		Load:        dbmodels.Agents_ID,
		IDOf:        func(a *dbmodels.Agent) string { return a.Id },
		StateOf:     func(a *dbmodels.Agent) string { return a.EditState() },
		UpdatedOf:   func(a *dbmodels.Agent) types.DateTime { return a.Updated() },
		Update:      store.UpdateAgentStatus,
	}))
	rg.POST(URL_PERSON_REFRESH, p.POSTRefreshLinkedData(coreApp, ia))
	rg.POST(URL_PERSON_DELETE, postDeleteHandler(coreApp, ia, deleteHandlerSpec[*dbmodels.Agent]{
		EntityName:  "agent",
		LogIDField:  "agent_id",
		NotFoundMsg: "Person wurde nicht gefunden.",
		RedirectURL: URL_PERSONEN_REDIRECT,
		Load:        dbmodels.Agents_ID,
		IDOf:        func(a *dbmodels.Agent) string { return a.Id },
		Delete: func(tx core.App, a *dbmodels.Agent, effects *canonical.MutationEffects) error {
			return store.DeleteAgent(tx, a, canonical.DeleteOptions{}, effects)
		},
	}))

	newGroup := r.Group(URL_PERSONEN_NEW)
	newGroup.BindFunc(middleware.IsAdminOrEditor())
	newGroup.GET("", p.GETNew(engine, coreApp))
	newGroup.POST("", p.POSTNew(engine, coreApp, ia, store))

	lookup := r.Group(URL_PERSON_GND_LOOKUP)
	lookup.BindFunc(middleware.Authenticated(coreApp))
	lookup.BindFunc(middleware.IsAdmin())
	lookup.GET("", p.GETGNDLookup(musenalmApp))
	return nil
}

type PersonEditResult struct {
	Agent          *dbmodels.Agent
	User           *dbmodels.User
	CanRefreshData bool
	Prev           *dbmodels.Agent
	Next           *dbmodels.Agent
	PrevMusenalm   *dbmodels.Agent
	NextMusenalm   *dbmodels.Agent
	Entries        []*dbmodels.Entry
	EntryTypes     map[string][]string
	Contents       []*dbmodels.Content
	ContentEntries map[string]*dbmodels.Entry
	ContentTypes   map[string][]string
}

func NewPersonEditResult(app core.App, id string) (*PersonEditResult, error) {
	agent, err := dbmodels.Agents_ID(app, id)
	if err != nil {
		return nil, err
	}

	prev, next, prevMusenalm, nextMusenalm, err := tableDualNeighbors(
		app, dbmodels.AGENTS_TABLE, dbmodels.Sort_Agents_Name,
		func(a *dbmodels.Agent) int { return a.MusenalmID() },
		func(a *dbmodels.Agent) string { return a.Id },
		agent.Id,
	)
	if err != nil {
		app.Logger().Error("Failed to load agent neighbors", "agent", agent.Id, "error", err)
	}

	entries, entryTypes, err := agentEntries(app, agent.Id)
	if err != nil {
		app.Logger().Error("Failed to load agent entries", "agent", agent.Id, "error", err)
	}
	if len(entries) > 0 {
		dbmodels.Sort_Entries_Year_Title(entries)
	}

	contents, contentEntries, contentTypes, err := agentContentsDetails(app, agent.Id)
	if err != nil {
		app.Logger().Error("Failed to load agent contents", "agent", agent.Id, "error", err)
	}
	if len(contents) > 0 {
		dbmodels.Sort_Contents_Numbering(contents)
	}

	return &PersonEditResult{
		Agent:          agent,
		User:           loadEditorUser(app, agent.Editor(), "agent", agent.Id),
		CanRefreshData: gndprovider.IsGNDURI(agent.URI()),
		Prev:           prev,
		Next:           next,
		PrevMusenalm:   prevMusenalm,
		NextMusenalm:   nextMusenalm,
		Entries:        entries,
		EntryTypes:     entryTypes,
		Contents:       contents,
		ContentEntries: contentEntries,
		ContentTypes:   contentTypes,
	}, nil
}

func (p *PersonEditPage) GET(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		result, err := NewPersonEditResult(app, e.Request.PathValue("id"))
		if err != nil {
			return engine.Response404(e, err, map[string]any{})
		}
		return renderEditPage(engine, e, p.Template, p.Layout, result, "", false)
	}
}

func (p *PersonEditPage) GETNew(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		return p.renderNew(engine, app, e, "")
	}
}

func (p *PersonEditPage) renderNew(engine *templating.Engine, app core.App, e *core.RequestEvent, errMsg string) error {
	collection, err := app.FindCollectionByNameOrId(dbmodels.AGENTS_TABLE)
	if err != nil {
		return engine.Response500(e, err, map[string]any{})
	}
	agent := dbmodels.NewAgent(core.NewRecord(collection))
	agent.SetEditState("Unknown")
	return renderEditPage(engine, e, p.Template, p.Layout, &PersonEditResult{
		Agent:          agent,
		Entries:        []*dbmodels.Entry{},
		EntryTypes:     map[string][]string{},
		Contents:       []*dbmodels.Content{},
		ContentEntries: map[string]*dbmodels.Entry{},
		ContentTypes:   map[string][]string{},
	}, errMsg, true)
}

func (p *PersonEditPage) renderError(engine *templating.Engine, app core.App, e *core.RequestEvent, message string, formdata *personEditForm) error {
	result, err := NewPersonEditResult(app, e.Request.PathValue("id"))
	if err != nil {
		return engine.Response404(e, err, map[string]any{})
	}
	if formdata != nil && result.Agent != nil {
		formdata.applyTo(result.Agent)
	}
	return renderEditPage(engine, e, p.Template, p.Layout, result, message, false)
}

func agentEntries(app core.App, agentID string) ([]*dbmodels.Entry, map[string][]string, error) {
	relations, err := dbmodels.REntriesAgents_Agent(app, agentID)
	if err != nil || len(relations) == 0 {
		return []*dbmodels.Entry{}, map[string][]string{}, err
	}
	entryIds := make([]any, 0, len(relations))
	typeMap := make(map[string][]string)
	for _, relation := range relations {
		entryIds = append(entryIds, relation.Entry())
		typeMap[relation.Entry()] = append(typeMap[relation.Entry()], relation.Type())
	}
	entries, err := dbmodels.Entries_IDs(app, entryIds)
	if err != nil {
		return nil, typeMap, err
	}
	return entries, typeMap, nil
}

func agentContentsDetails(app core.App, agentID string) ([]*dbmodels.Content, map[string]*dbmodels.Entry, map[string][]string, error) {
	relations, err := dbmodels.RContentsAgents_Agent(app, agentID)
	if err != nil || len(relations) == 0 {
		return []*dbmodels.Content{}, map[string]*dbmodels.Entry{}, map[string][]string{}, err
	}

	contentIDs := make([]any, 0, len(relations))
	typeMap := make(map[string][]string)
	for _, relation := range relations {
		contentIDs = append(contentIDs, relation.Content())
		typeMap[relation.Content()] = append(typeMap[relation.Content()], relation.Type())
	}

	contents, err := dbmodels.Contents_IDs(app, contentIDs)
	if err != nil {
		return nil, nil, nil, err
	}

	entryIDs := make([]any, 0, len(contents))
	for _, content := range contents {
		entryIDs = append(entryIDs, content.Entry())
	}
	entries, err := dbmodels.Entries_IDs(app, entryIDs)
	if err != nil {
		return contents, map[string]*dbmodels.Entry{}, typeMap, nil
	}

	entryMap := make(map[string]*dbmodels.Entry, len(entries))
	for _, entry := range entries {
		entryMap[entry.Id] = entry
	}
	return contents, entryMap, typeMap, nil
}

type personEditForm struct {
	CSRFToken        string `form:"csrf_token"`
	SaveAction       string `form:"save_action"`
	Name             string `form:"name"`
	Pseudonyms       string `form:"pseudonyms"`
	BiographicalData string `form:"biographical_data"`
	Profession       string `form:"profession"`
	References       string `form:"references"`
	Annotation       string `form:"annotation"`
	URI              string `form:"uri"`
	CorporateBody    bool   `form:"corporate_body"`
	Fictional        bool   `form:"fictional"`
	Status           string `form:"status"`
	Comment          string `form:"edit_comment"`
}

func (f personEditForm) toInput(editorID string) canonical.AgentInput {
	return canonical.AgentInput{
		Name:             f.Name,
		Pseudonyms:       f.Pseudonyms,
		BiographicalData: f.BiographicalData,
		Profession:       f.Profession,
		References:       f.References,
		Annotation:       f.Annotation,
		URI:              gndprovider.NormalizeURI(strings.TrimSpace(f.URI)),
		CorporateBody:    f.CorporateBody,
		Fictional:        f.Fictional,
		Status:           f.Status,
		Comment:          f.Comment,
		EditorID:         editorID,
	}
}

func (f personEditForm) applyTo(agent *dbmodels.Agent) {
	agent.SetName(strings.TrimSpace(f.Name))
	agent.SetPseudonyms(strings.TrimSpace(f.Pseudonyms))
	agent.SetBiographicalData(strings.TrimSpace(f.BiographicalData))
	agent.SetProfession(strings.TrimSpace(f.Profession))
	agent.SetReferences(strings.TrimSpace(f.References))
	agent.SetAnnotation(strings.TrimSpace(f.Annotation))
	agent.SetURI(strings.TrimSpace(f.URI))
	agent.SetCorporateBody(f.CorporateBody)
	agent.SetFictional(f.Fictional)
	agent.SetEditState(strings.TrimSpace(f.Status))
	agent.SetComment(strings.TrimSpace(f.Comment))
}

func (p *PersonEditPage) POST(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		req := templating.NewRequest(e)

		var formdata personEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderError(engine, app, e, "Formulardaten ungültig.", nil)
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderError(engine, app, e, err.Error(), &formdata)
		}

		agent, err := dbmodels.Agents_ID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			return store.UpdateAgent(tx, agent, formdata.toInput(req.EditorUserID()), effects)
		}); err != nil {
			app.Logger().Error("Failed to save agent", "agent_id", agent.Id, "error", err)
			return p.renderError(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."), &formdata)
		}

		if musenalmApp, ok := ia.(*musenalmapp.App); ok {
			musenalmApp.ScheduleAgentGNDRefresh(agent.Id)
		}

		if strings.TrimSpace(formdata.SaveAction) == "view" {
			return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_PERSON_VIEW_FORMAT, strconv.Itoa(agent.MusenalmID())))
		}
		setFlashSuccess(e, "Änderungen gespeichert.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_PERSON_EDIT_FORMAT, id))
	}
}

func (p *PersonEditPage) POSTNew(engine *templating.Engine, app core.App, ia pagemodels.IApp, store *canonical.Store) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)

		var formdata personEditForm
		if err := e.BindBody(&formdata); err != nil {
			return p.renderNew(engine, app, e, "Formulardaten ungültig.")
		}
		if err := req.CheckCSRF(formdata.CSRFToken); err != nil {
			return p.renderNew(engine, app, e, err.Error())
		}

		var createdAgent *dbmodels.Agent
		if err := runCanonicalMutation(app, ia, func(tx core.App, effects *canonical.MutationEffects) error {
			agent, err := store.CreateAgent(tx, formdata.toInput(req.EditorUserID()), effects)
			if err != nil {
				return err
			}
			createdAgent = agent
			return nil
		}); err != nil {
			app.Logger().Error("Failed to create agent", "error", err)
			return p.renderNew(engine, app, e, canonicalErrorMessage(err, "Speichern fehlgeschlagen."))
		}
		if createdAgent == nil {
			return p.renderNew(engine, app, e, "Speichern fehlgeschlagen.")
		}

		if musenalmApp, ok := ia.(*musenalmapp.App); ok {
			musenalmApp.ScheduleAgentGNDRefresh(createdAgent.Id)
		}

		setFlashSuccess(e, "Person erstellt.")
		return e.Redirect(http.StatusSeeOther, fmt.Sprintf(URL_PERSON_EDIT_FORMAT, createdAgent.Id))
	}
}

func (p *PersonEditPage) POSTRefreshLinkedData(app core.App, ia pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		_, payload, respErr := bindJSONWithCSRF(e, func(p *csrfPayload) string { return p.CSRFToken })
		if payload == nil {
			return respErr
		}

		musenalmApp, ok := ia.(*musenalmapp.App)
		if !ok {
			app.Logger().Error("Person linked data refresh unavailable: app type mismatch")
			return e.JSON(http.StatusInternalServerError, map[string]any{
				"error": "Verknüpfte Daten konnten nicht aktualisiert werden.",
			})
		}

		agent, err := dbmodels.Agents_ID(app, id)
		if err != nil {
			return e.JSON(http.StatusNotFound, map[string]any{"error": "Person wurde nicht gefunden."})
		}

		if !musenalmApp.CanRefreshAgentLinkedDataURI(agent.URI()) {
			return e.JSON(http.StatusBadRequest, map[string]any{"error": "Für diese URL ist kein Datenabgleich verfügbar."})
		}

		refreshedAgent, err := musenalmApp.RefreshAgentLinkedData(agent.Id)
		if err != nil {
			switch {
			case errors.Is(err, musenalmapp.ErrLinkedDataRefreshUnsupportedURI):
				return e.JSON(http.StatusBadRequest, map[string]any{"error": "Für diese URL ist kein Datenabgleich verfügbar."})
			case errors.Is(err, musenalmapp.ErrLinkedDataRefreshStaleURI):
				return e.JSON(http.StatusConflict, map[string]any{"error": "Die URL wurde inzwischen geändert. Bitte Seite neu laden."})
			default:
				app.Logger().Error("Failed to refresh person linked data", "agent_id", agent.Id, "error", err)
				return e.JSON(http.StatusInternalServerError, map[string]any{"error": "Verknüpfte Daten konnten nicht aktualisiert werden."})
			}
		}

		return e.JSON(http.StatusOK, map[string]any{
			"success":                 true,
			"message":                 "Verknüpfte Daten aktualisiert.",
			"uri":                     refreshedAgent.URI(),
			"can_refresh_linked_data": musenalmApp.CanRefreshAgentLinkedDataURI(refreshedAgent.URI()),
		})
	}
}

func (p *PersonEditPage) GETGNDLookup(app *musenalmapp.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		query := strings.TrimSpace(e.Request.URL.Query().Get("q"))
		if query == "" {
			return e.JSON(http.StatusOK, []map[string]any{})
		}
		results, err := app.SearchPersonGNDNameSuggestions(e.Request.Context(), query)
		if err != nil {
			app.Logger().Error("Failed person GND lookup", "query", query, "error", err)
			return e.JSON(http.StatusBadGateway, map[string]any{"error": "GND-Suche ist gerade nicht verfuegbar."})
		}
		return e.JSON(http.StatusOK, results)
	}
}
