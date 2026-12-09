package controllers

import (
	"strings"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

const PERSONEN_ADMIN_PAGE_SIZE = 80

type PersonenAdminPage struct {
	pagemodels.StaticPage
}

type PersonenAdminResult struct {
	Agents        []*dbmodels.Agent
	BandCounts    map[string]int
	ContentCounts map[string]int
	EditorNames   map[string]string
}

type PersonenAdminProfessionFilter struct {
	Value string
	Label string
}

var adminAgentProfessions = []*PersonenAdminProfessionFilter{
	{Value: "musik", Label: "Musik"},
	{Value: "text", Label: "Text"},
	{Value: "graphik", Label: "Graphik"},
	{Value: "hrsg", Label: "Hrsg"},
}

func init() {
	musapp.Register(&PersonenAdminPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_REIHEN_NAME,
			URL:      URL_PERSONEN_ADMIN,
			Template: TEMPLATE_PERSONEN_ADMIN,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

func (p *PersonenAdminPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	musenalmApp, _ := ia.(*musapp.App)
	rg := router.Group(URL_PERSONEN_ADMIN)
	bindAdminListRoutes(rg, engine, adminListRouteSpec{
		PageTemplate:    p.Template,
		PageLayout:      p.Layout,
		ResultsTemplate: URL_PERSONEN_ADMIN_RESULTS,
		MoreTemplate:    TEMPLATE_PERSONEN_ADMIN_MORE,
		BuildData: func(e *core.RequestEvent, req *templating.Request, showAggregated, includePageMeta bool) (map[string]any, error) {
			return p.buildResultData(app, musenalmApp, e, req, showAggregated, includePageMeta)
		},
	})
	rg.GET("delete-info/{id}", p.handleDeleteInfo(engine, app))
	return nil
}

func (p *PersonenAdminPage) handleDeleteInfo(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		if _, redir := requireAdminUserRedirect(e, false); redir != nil {
			return redir
		}

		id := strings.TrimSpace(e.Request.PathValue("id"))
		if id == "" {
			return engine.Response404(e, nil, nil)
		}

		agent, err := dbmodels.Agents_ID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		ids := []any{agent.Id}
		bandCounts, err := dbmodels.CountAgentsBaende(app, ids)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		contentCounts, err := dbmodels.CountAgentsContents(app, ids)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		return engine.Response200(e, TEMPLATE_PERSONEN_ADMIN_DELETE_INFO, map[string]any{
			"agent":         agent,
			"band_count":    bandCounts[agent.Id],
			"content_count": contentCounts[agent.Id],
		}, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *PersonenAdminPage) buildResultData(app core.App, musenalmApp *musapp.App, e *core.RequestEvent, req *templating.Request, showAggregated bool, includePageMeta bool) (map[string]any, error) {
	data := map[string]any{}

	offset := parseAdminOffsetParam(e)
	search := strings.TrimSpace(e.Request.URL.Query().Get("search"))
	letter := parseAdminLetterParam(e)
	status := strings.TrimSpace(e.Request.URL.Query().Get("status"))
	corp := strings.TrimSpace(e.Request.URL.Query().Get("corp"))
	profession := strings.TrimSpace(e.Request.URL.Query().Get("profession"))

	if corp != "" && corp != "person" && corp != "org" {
		corp = ""
	}
	if profession != "" && professionLabelForValue(profession) == "" {
		profession = ""
	}

	finalize := func(result *PersonenAdminResult, totalCount, currentCount, nextOffset int, hasMore bool) map[string]any {
		data["result"] = result
		data["offset"] = offset
		data["total_count"] = totalCount
		data["current_count"] = currentCount
		data["has_more"] = hasMore
		data["next_offset"] = nextOffset
		data["search"] = search
		data["letter"] = letter
		data["status"] = status
		data["corp"] = corp
		data["profession"] = profession
		data["csrf_token"] = req.Session().Token
		if includePageMeta {
			data["letters"] = adminAlphabet
			data["filter_statuses"] = buildNonEntryStatusFilters()
			data["filter_status_labels"] = buildNonEntryStatusLabelMap()
			data["filter_professions"] = buildAdminAgentProfessionFilters()
			data["filter_profession_labels"] = buildAdminAgentProfessionLabelMap()
		}
		return data
	}

	allowedIDs := []map[string]struct{}{}
	if search != "" {
		searchIDs, fts, err := searchAdminAgentIDs(app, search)
		if err != nil {
			return data, err
		}
		allowedIDs = append(allowedIDs, searchIDs)
		data["fts"] = fts
	}

	filteredIDs := applyAllowedIDs(allowedIDs...)
	if filteredIDs != nil && len(filteredIDs) == 0 {
		return finalize(&PersonenAdminResult{
			Agents:        []*dbmodels.Agent{},
			BandCounts:    map[string]int{},
			ContentCounts: map[string]int{},
			EditorNames:   map[string]string{},
		}, 0, 0, 0, false), nil
	}

	var filteredIDList []any
	if filteredIDs != nil {
		filteredIDList = anySliceFromStringSet(filteredIDs)
	}

	var totalCount64 int64
	if err := buildAdminPersonenQuery(app, status, corp, profession, letter, filteredIDList).Select("COUNT(*)").Row(&totalCount64); err != nil {
		return data, err
	}
	totalCount := int(totalCount64)

	queryOffset, limit, currentCount, nextOffset, hasMore := paginatedQueryWindow(offset, totalCount, PERSONEN_ADMIN_PAGE_SIZE, showAggregated)
	pageAgents := []*dbmodels.Agent{}
	if limit > 0 {
		if err := buildAdminPersonenQuery(app, status, corp, profession, letter, filteredIDList).
			OrderBy("[["+dbmodels.AGENTS_NAME_FIELD+"]] COLLATE NOCASE", dbmodels.ID_FIELD).
			Limit(int64(limit)).
			Offset(int64(queryOffset)).
			All(&pageAgents); err != nil {
			return data, err
		}
	}

	ids := make([]any, 0, len(pageAgents))
	editorIDs := make([]string, 0, len(pageAgents))
	for _, agent := range pageAgents {
		if agent != nil {
			ids = append(ids, agent.Id)
			editorIDs = append(editorIDs, agent.Editor())
		}
	}

	bandCounts := map[string]int{}
	contentCounts := map[string]int{}
	if len(ids) > 0 {
		var err error
		if bandCounts, err = dbmodels.CountAgentsBaende(app, ids); err != nil {
			return data, err
		}
		if contentCounts, err = dbmodels.CountAgentsContents(app, ids); err != nil {
			return data, err
		}
	}
	editorNames, err := loadAdminEditorNamesCached(app, musenalmApp, editorIDs)
	if err != nil {
		return data, err
	}

	return finalize(&PersonenAdminResult{
		Agents:        pageAgents,
		BandCounts:    bandCounts,
		ContentCounts: contentCounts,
		EditorNames:   editorNames,
	}, totalCount, currentCount, nextOffset, hasMore), nil
}

func buildAdminPersonenQuery(app core.App, status, corp, profession, letter string, filteredIDList []any) *dbx.SelectQuery {
	query := app.RecordQuery(dbmodels.AGENTS_TABLE)
	if status != "" {
		query = query.AndWhere(dbx.HashExp{dbmodels.EDITSTATE_FIELD: status})
	}
	if corp != "" {
		query = query.AndWhere(dbx.HashExp{dbmodels.AGENTS_CORP_FIELD: corp == "org"})
	}
	if label := professionLabelForValue(profession); label != "" {
		query = query.AndWhere(dbx.Like(dbmodels.AGENTS_PROFESSION_FIELD, label).Match(true, true))
	}
	if letter != "" {
		query = query.AndWhere(adminInitialFilterExp(dbmodels.AGENTS_NAME_FIELD, letter))
	}
	if filteredIDList != nil {
		query = query.AndWhere(dbx.In(dbmodels.ID_FIELD, filteredIDList...))
	}
	return query
}

func searchAdminAgentIDs(app core.App, search string) (map[string]struct{}, bool, error) {
	result := map[string]struct{}{}
	trimmed := strings.TrimSpace(search)
	if trimmed == "" {
		return result, false, nil
	}

	req := dbmodels.IntoQueryRequests(
		[]string{
			dbmodels.AGENTS_NAME_FIELD,
			dbmodels.AGENTS_PSEUDONYMS_FIELD,
			dbmodels.REFERENCES_FIELD,
			dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD,
			dbmodels.ANNOTATION_FIELD,
		},
		dbmodels.NormalizeQuery(trimmed),
	)
	if len(req) > 0 {
		hits, err := dbmodels.FTS5Search(app, dbmodels.AGENTS_TABLE, req...)
		if err != nil {
			return nil, false, err
		}
		if len(hits) > 0 {
			for _, hit := range hits {
				if hit != nil && hit.ID != "" {
					result[hit.ID] = struct{}{}
				}
			}
			return result, true, nil
		}
	}

	rows := []struct {
		ID string `db:"id"`
	}{}
	if err := app.DB().
		Select(dbmodels.ID_FIELD).
		From(dbmodels.AGENTS_TABLE).
		Where(dbx.Or(
			dbx.Like(dbmodels.AGENTS_NAME_FIELD, trimmed).Match(true, true),
			dbx.Like(dbmodels.AGENTS_PSEUDONYMS_FIELD, trimmed).Match(true, true),
			dbx.Like(dbmodels.ANNOTATION_FIELD, trimmed).Match(true, true),
		)).
		All(&rows); err != nil {
		return nil, false, err
	}
	for _, row := range rows {
		if row.ID != "" {
			result[row.ID] = struct{}{}
		}
	}
	return result, false, nil
}

func buildAdminAgentProfessionFilters() []*PersonenAdminProfessionFilter {
	return adminAgentProfessions
}

func buildAdminAgentProfessionLabelMap() map[string]string {
	m := make(map[string]string, len(adminAgentProfessions))
	for _, p := range adminAgentProfessions {
		m[p.Value] = p.Label
	}
	return m
}

func professionLabelForValue(value string) string {
	for _, p := range adminAgentProfessions {
		if p.Value == value {
			return p.Label
		}
	}
	return ""
}
