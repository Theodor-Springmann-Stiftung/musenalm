package controllers

import (
	"fmt"
	"strconv"
	"strings"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

const (
	REIHEN_ADMIN_PAGE_SIZE = 80
)

var adminAlphabet = []string{
	"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M",
	"N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z",
}

func init() {
	rp := &ReihenAdminPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_REIHEN_NAME,
			URL:      URL_REIHEN_ADMIN,
			Template: TEMPLATE_REIHEN_ADMIN,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	}
	musapp.Register(rp)
}

type ReihenAdminPage struct {
	pagemodels.StaticPage
}

type ReihenAdminResult struct {
	Series                 []*dbmodels.Series
	Entries                map[string]*dbmodels.Entry
	SeriesEntries          map[string][]*dbmodels.REntriesSeries
	PreferredSeriesEntries map[string][]*dbmodels.Entry // Key: series ID
	BandLinks              map[string][]*ReihenBandLink
	BandCounts             map[string]int
	Users                  map[string]*dbmodels.User
}

type ReihenBandLink struct {
	Entry    *dbmodels.Entry
	Relation *dbmodels.REntriesSeries
}

func (p *ReihenAdminPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	musenalmApp, ok := ia.(*musapp.App)
	if !ok {
		return fmt.Errorf("unexpected app type %T", ia)
	}
	rg := router.Group(URL_REIHEN_ADMIN)
	bindAdminListRoutes(rg, engine, adminListRouteSpec{
		PageTemplate:    p.Template,
		PageLayout:      p.Layout,
		ResultsTemplate: URL_REIHEN_ADMIN_RESULTS,
		MoreTemplate:    TEMPLATE_REIHEN_ADMIN_MORE,
		FilterTemplate:  TEMPLATE_REIHEN_ADMIN_FILTERS,
		BuildData: func(e *core.RequestEvent, req *templating.Request, showAggregated, includePageMeta bool) (map[string]any, error) {
			return p.buildResultData(app, musenalmApp, e, req, showAggregated, includePageMeta)
		},
		BuildFilter: func(kind string) (*adminLazyFilterData, error) {
			return buildAdminReihenLazyFilterData(app, musenalmApp, kind)
		},
	})
	rg.GET("row/{id}", p.handleRow(engine, app))
	rg.GET("details/{id}", p.handleDetails(engine, app))
	rg.GET("delete-info/{id}", p.handleDeleteInfo(engine, app))
	return nil
}

func (p *ReihenAdminPage) handleDeleteInfo(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		if _, redir := requireAdminUserRedirect(e, false); redir != nil {
			return redir
		}

		id := e.Request.PathValue("id")
		if id == "" {
			return engine.Response404(e, nil, nil)
		}

		series, err := dbmodels.Series_MusenalmID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		entries, err := preferredSeriesEntries(app, series.Id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		dbmodels.Sort_Entries_Year_Title(entries)

		return engine.Response200(e, TEMPLATE_REIHEN_ADMIN_DELETE_INFO, map[string]any{
			"series":  series,
			"entries": entries,
		}, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleRow(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req, redir := requireAdminUserRedirect(e, false)
		if redir != nil {
			return redir
		}
		data, err := p.buildSingleSeriesRowData(app, e.Request.PathValue("id"), req)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		return engine.Response200(e, "/admin/reihen/row/", data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleDetails(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req, redir := requireAdminUserRedirect(e, false)
		if redir != nil {
			return redir
		}
		data, err := p.buildSingleSeriesRowData(app, e.Request.PathValue("id"), req)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		data["expanded"] = true
		return engine.Response200(e, "/admin/reihen/details/", data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) buildResultData(app core.App, musenalmApp *musapp.App, e *core.RequestEvent, req *templating.Request, showAggregated bool, includePageMeta bool) (data map[string]any, err error) {
	data = map[string]any{}
	timer := newAdminRequestTimer(app, e, "reihen", showAggregated)
	defer func() {
		timer.Finish(err)
	}()

	q := e.Request.URL.Query()
	offset := parseAdminOffsetParam(e)
	search := strings.TrimSpace(q.Get("search"))
	letter := parseAdminLetterParam(e)
	status := strings.TrimSpace(q.Get("status"))
	person := strings.TrimSpace(q.Get("person"))
	place := strings.TrimSpace(q.Get("place"))
	yearStr := strings.TrimSpace(q.Get("year"))
	entry := strings.TrimSpace(q.Get("entry"))
	sortField := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	sortOrder := strings.ToLower(strings.TrimSpace(q.Get("order")))

	if sortField != "title" && sortField != "nr" && sortField != "updated" {
		sortField = "title"
	}
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "asc"
	}
	timer.Mark("params")

	allowedIDs := []map[string]struct{}{}
	if search != "" {
		searchIDs, err := searchAdminSeriesIDs(app, search)
		if err != nil {
			return data, err
		}
		allowedIDs = append(allowedIDs, searchIDs)
	}
	if person != "" {
		personIDs, err := seriesIDsForAgent(app, person)
		if err != nil {
			return data, err
		}
		allowedIDs = append(allowedIDs, personIDs)
	}
	if place != "" {
		placeIDs, err := seriesIDsForPlace(app, place)
		if err != nil {
			return data, err
		}
		allowedIDs = append(allowedIDs, placeIDs)
	}
	if yearStr != "" {
		yearVal, err := strconv.Atoi(yearStr)
		if err != nil {
			allowedIDs = append(allowedIDs, map[string]struct{}{})
		} else {
			yearIDs, err := seriesIDsForYear(app, yearVal)
			if err != nil {
				return data, err
			}
			allowedIDs = append(allowedIDs, yearIDs)
		}
	}
	if entry != "" {
		entryIDs, err := seriesIDsForEntrySet(app, map[string]struct{}{entry: {}})
		if err != nil {
			return data, err
		}
		allowedIDs = append(allowedIDs, entryIDs)
	}
	timer.Mark("allowed_ids")

	filteredIDs := applyAllowedIDs(allowedIDs...)
	var (
		result       *ReihenAdminResult
		totalCount   int
		currentCount int
		nextOffset   int
		hasMore      bool
	)
	if filteredIDs != nil && len(filteredIDs) == 0 {
		result = &ReihenAdminResult{
			Series:     []*dbmodels.Series{},
			BandCounts: map[string]int{},
			Users:      map[string]*dbmodels.User{},
		}
	} else {
		var filteredIDList []any
		if filteredIDs != nil {
			filteredIDList = anySliceFromStringSet(filteredIDs)
		}

		var totalCount64 int64
		if err := buildAdminReihenSeriesQuery(app, letter, status, filteredIDList).
			Select("COUNT(*)").
			Row(&totalCount64); err != nil {
			return data, err
		}
		totalCount = int(totalCount64)
		timer.Mark("count_query")

		var queryOffset, limit int
		queryOffset, limit, currentCount, nextOffset, hasMore = paginatedQueryWindow(offset, totalCount, REIHEN_ADMIN_PAGE_SIZE, showAggregated)
		pageSeries := []*dbmodels.Series{}
		if limit > 0 {
			if err := buildAdminReihenSeriesQuery(app, letter, status, filteredIDList).
				OrderBy(adminReihenOrderBy(sortField, sortOrder)...).
				Limit(int64(limit)).
				Offset(int64(queryOffset)).
				All(&pageSeries); err != nil {
				return data, err
			}
		}
		timer.Mark("page_query")

		result, err = loadAdminReihenPageResult(app, musenalmApp, pageSeries)
		if err != nil {
			return data, err
		}
		timer.Mark("page_result")
	}

	data["result"] = result
	data["offset"] = offset
	data["total_count"] = totalCount
	data["current_count"] = currentCount
	data["has_more"] = hasMore
	data["next_offset"] = nextOffset
	data["search"] = search
	data["letter"] = letter
	data["status"] = status
	data["person"] = person
	data["place"] = place
	data["year"] = yearStr
	data["entry"] = entry
	data["sort_field"] = sortField
	data["sort_order"] = sortOrder
	data["csrf_token"] = req.Session().Token
	if includePageMeta {
		data["letters"] = adminAlphabet
		data["filter_statuses"] = buildNonEntryStatusFilters()
		data["filter_status_labels"] = buildNonEntryStatusLabelMap()
		data["selected_filter_labels"] = buildAdminReihenSelectedFilterLabelsDirect(musenalmApp, status, person, place, yearStr)
	}
	timer.Mark("result")

	return data, nil
}

func buildAdminReihenSelectedFilterLabelsDirect(musenalmApp *musapp.App, status, person, place, year string) map[string]string {
	statusLabels := buildNonEntryStatusLabelMap()
	labels := map[string]string{
		"status": statusLabels[status],
		"person": "",
		"place":  "",
		"year":   "",
	}
	if status != "" && labels["status"] == "" {
		labels["status"] = status
	}
	if person != "" && musenalmApp != nil {
		if d := musenalmApp.GetAgentDisplay(person); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["person"] = d.Name
		} else {
			labels["person"] = person
		}
	}
	if place != "" && musenalmApp != nil {
		if d := musenalmApp.GetPlaceDisplay(place); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["place"] = d.Name
		} else {
			labels["place"] = place
		}
	}
	if year != "" {
		if year == "0" {
			labels["year"] = "ohne Jahr"
		} else {
			labels["year"] = year
		}
	}
	return labels
}

func buildAdminReihenLazyFilterData(app core.App, musenalmApp *musapp.App, kind string) (*adminLazyFilterData, error) {
	switch kind {
	case "person":
		entryAgentIDs, err := musenalmApp.GetEntryAgentOrderIDs()
		if err != nil {
			return nil, err
		}
		agentOptions, _, err := buildBaendeAgentOptions(app, musenalmApp, entryAgentIDs)
		if err != nil {
			return nil, err
		}
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Person",
			Placeholder: "Personen filtern...",
			SpinnerID:   "reihen-person-spinner",
			Options:     agentOptions,
		}, nil
	case "place":
		placeIDs, err := musenalmApp.GetPlaceOrderIDs()
		if err != nil {
			return nil, err
		}
		placeOptions, _ := buildBaendePlaceOptions(musenalmApp, placeIDs)
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Ort",
			Placeholder: "Orte filtern...",
			SpinnerID:   "reihen-place-spinner",
			Options:     placeOptions,
		}, nil
	case "year":
		return buildAdminYearLazyFilter(musenalmApp, "reihen-year-spinner")
	default:
		return nil, fmt.Errorf("unsupported reihen filter kind %q", kind)
	}
}

func buildAdminReihenSeriesQuery(app core.App, letter, status string, filteredIDList []any) *dbx.SelectQuery {
	query := app.RecordQuery(dbmodels.SERIES_TABLE)
	if letter != "" {
		query = query.AndWhere(adminInitialFilterExp(dbmodels.SERIES_TITLE_FIELD, letter))
	}
	if status != "" {
		query = query.AndWhere(dbx.HashExp{dbmodels.EDITSTATE_FIELD: status})
	}
	if filteredIDList != nil {
		query = query.AndWhere(dbx.In(dbmodels.ID_FIELD, filteredIDList...))
	}
	return query
}

func adminReihenOrderBy(sortField, sortOrder string) []string {
	desc := sortOrder == "desc"
	order := "ASC"
	if desc {
		order = "DESC"
	}

	switch sortField {
	case "nr":
		return []string{
			dbmodels.MUSENALMID_FIELD + " " + order,
			"[[" + dbmodels.SERIES_TITLE_FIELD + "]] COLLATE NOCASE " + order,
			dbmodels.ID_FIELD + " " + order,
		}
	case "updated":
		return []string{
			dbmodels.UPDATED_FIELD + " " + order,
			"[[" + dbmodels.SERIES_TITLE_FIELD + "]] COLLATE NOCASE " + order,
			dbmodels.ID_FIELD + " " + order,
		}
	default:
		return []string{
			"[[" + dbmodels.SERIES_TITLE_FIELD + "]] COLLATE NOCASE " + order,
			dbmodels.ID_FIELD + " " + order,
		}
	}
}

func loadAdminReihenPageResult(app core.App, musenalmApp *musapp.App, pageSeries []*dbmodels.Series) (*ReihenAdminResult, error) {
	result := &ReihenAdminResult{
		Series:     pageSeries,
		BandCounts: make(map[string]int, len(pageSeries)),
		Users:      map[string]*dbmodels.User{},
	}

	if len(pageSeries) == 0 {
		return result, nil
	}

	seriesIDs := dbmodels.Ids(pageSeries)
	if counts, err := countDeduplicatedSeriesEntries(app, seriesIDs); err != nil {
		return nil, err
	} else {
		result.BandCounts = counts
	}

	if musenalmApp != nil {
		if cache, err := musenalmApp.EnsureBaendeCache(); err == nil && cache != nil && cache.Users != nil {
			result.Users = cache.Users
			return result, nil
		}
	}

	userIDs := map[string]struct{}{}
	for _, series := range pageSeries {
		if series != nil && series.Editor() != "" {
			userIDs[series.Editor()] = struct{}{}
		}
	}
	if len(userIDs) > 0 {
		users, err := dbmodels.TableByIDs[*dbmodels.User](app, dbmodels.USERS_TABLE, anySliceFromStringSet(userIDs))
		if err != nil {
			return nil, err
		}
		for _, user := range users {
			if user != nil {
				result.Users[user.Id] = user
			}
		}
	}

	return result, nil
}

func countDeduplicatedSeriesEntries(app core.App, seriesIDs []any) (map[string]int, error) {
	counts := make(map[string]int, len(seriesIDs))
	if len(seriesIDs) == 0 {
		return counts, nil
	}

	seen := make(map[string]map[string]struct{}, len(seriesIDs))
	addPair := func(seriesID, entryID string) {
		if seriesID == "" || entryID == "" {
			return
		}
		set := seen[seriesID]
		if set == nil {
			set = map[string]struct{}{}
			seen[seriesID] = set
		}
		set[entryID] = struct{}{}
	}

	prefRows := []struct {
		Series string `db:"series"`
		ID     string `db:"id"`
	}{}
	if err := app.DB().
		Select(dbmodels.SERIES_TABLE, dbmodels.ID_FIELD).
		From(dbmodels.ENTRIES_TABLE).
		Where(dbx.In(dbmodels.SERIES_TABLE, seriesIDs...)).
		All(&prefRows); err != nil {
		return nil, err
	}
	for _, row := range prefRows {
		addPair(row.Series, row.ID)
	}

	relRows := []struct {
		Series string `db:"series"`
		Entry  string `db:"entries"`
	}{}
	if err := app.DB().
		Select(dbmodels.SERIES_TABLE, dbmodels.ENTRIES_TABLE).
		From(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE)).
		Where(dbx.In(dbmodels.SERIES_TABLE, seriesIDs...)).
		All(&relRows); err != nil {
		return nil, err
	}
	for _, row := range relRows {
		addPair(row.Series, row.Entry)
	}

	for sid, set := range seen {
		counts[sid] = len(set)
	}
	return counts, nil
}

func seriesIDsForAgent(app core.App, agentID string) (map[string]struct{}, error) {
	rows := []struct {
		Entry string `db:"entries"`
	}{}
	if err := app.DB().
		Select(dbmodels.ENTRIES_TABLE).
		From(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE)).
		Where(dbx.HashExp{dbmodels.AGENTS_TABLE: agentID}).
		All(&rows); err != nil {
		return nil, err
	}

	entryIDs := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.Entry != "" {
			entryIDs[row.Entry] = struct{}{}
		}
	}
	return seriesIDsForEntrySet(app, entryIDs)
}

func seriesIDsForPlace(app core.App, placeID string) (map[string]struct{}, error) {
	entryRows := []struct {
		ID     string `db:"id"`
		Series string `db:"series"`
	}{}
	if err := app.DB().
		Select(dbmodels.ID_FIELD, dbmodels.SERIES_TABLE).
		From(dbmodels.ENTRIES_TABLE).
		Where(dbx.NewExp(
			"json_valid("+dbmodels.PLACES_TABLE+") = 1 AND EXISTS (SELECT 1 FROM json_each("+dbmodels.PLACES_TABLE+") WHERE value = {:id})",
			dbx.Params{"id": placeID},
		)).
		All(&entryRows); err != nil {
		return nil, err
	}

	return seriesIDsFromEntryRows(app, entryRows)
}

func seriesIDsForYear(app core.App, year int) (map[string]struct{}, error) {
	entryRows := []struct {
		ID     string `db:"id"`
		Series string `db:"series"`
	}{}
	if err := app.DB().
		Select(dbmodels.ID_FIELD, dbmodels.SERIES_TABLE).
		From(dbmodels.ENTRIES_TABLE).
		Where(dbx.HashExp{dbmodels.YEAR_FIELD: year}).
		All(&entryRows); err != nil {
		return nil, err
	}

	return seriesIDsFromEntryRows(app, entryRows)
}

func seriesIDsFromEntryRows(app core.App, entryRows []struct {
	ID     string `db:"id"`
	Series string `db:"series"`
}) (map[string]struct{}, error) {
	if len(entryRows) == 0 {
		return map[string]struct{}{}, nil
	}
	seriesIDs := map[string]struct{}{}
	entryIDList := make([]any, 0, len(entryRows))
	for _, row := range entryRows {
		if row.ID != "" {
			entryIDList = append(entryIDList, row.ID)
		}
		if row.Series != "" {
			seriesIDs[row.Series] = struct{}{}
		}
	}
	if err := appendSecondarySeriesIDsForEntries(app, entryIDList, seriesIDs); err != nil {
		return nil, err
	}
	return seriesIDs, nil
}

func appendSecondarySeriesIDsForEntries(app core.App, entryIDList []any, out map[string]struct{}) error {
	if len(entryIDList) == 0 {
		return nil
	}
	relTable := dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE)
	const chunkSize = 500
	for start := 0; start < len(entryIDList); start += chunkSize {
		end := min(start+chunkSize, len(entryIDList))
		rows := []struct {
			Series string `db:"series"`
		}{}
		if err := app.DB().
			Select(dbmodels.SERIES_TABLE).
			Distinct(true).
			From(relTable).
			Where(dbx.In(dbmodels.ENTRIES_TABLE, entryIDList[start:end]...)).
			All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.Series != "" {
				out[row.Series] = struct{}{}
			}
		}
	}
	return nil
}

func seriesIDsForEntrySet(app core.App, entryIDs map[string]struct{}) (map[string]struct{}, error) {
	if len(entryIDs) == 0 {
		return map[string]struct{}{}, nil
	}

	entryIDList := anySliceFromStringSet(entryIDs)
	seriesIDs := map[string]struct{}{}
	if err := appendSecondarySeriesIDsForEntries(app, entryIDList, seriesIDs); err != nil {
		return nil, err
	}

	const chunkSize = 500
	for start := 0; start < len(entryIDList); start += chunkSize {
		end := min(start+chunkSize, len(entryIDList))
		rows := []struct {
			Series string `db:"series"`
		}{}
		if err := app.DB().
			Select(dbmodels.SERIES_TABLE).
			Distinct(true).
			From(dbmodels.ENTRIES_TABLE).
			Where(dbx.In(dbmodels.ID_FIELD, entryIDList[start:end]...)).
			All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Series != "" {
				seriesIDs[row.Series] = struct{}{}
			}
		}
	}

	return seriesIDs, nil
}

func searchAdminSeriesIDs(app core.App, search string) (map[string]struct{}, error) {
	trimmed := strings.TrimSpace(search)
	result := map[string]struct{}{}
	if trimmed == "" {
		return result, nil
	}

	// Lightweight title LIKE match (ID only, no struct hydration)
	titleRows := []struct {
		ID string `db:"id"`
	}{}
	if err := app.DB().
		Select(dbmodels.ID_FIELD).
		From(dbmodels.SERIES_TABLE).
		Where(dbx.Like(dbmodels.SERIES_TITLE_FIELD, trimmed).Match(true, true)).
		All(&titleRows); err != nil {
		return nil, err
	}
	for _, row := range titleRows {
		if row.ID != "" {
			result[row.ID] = struct{}{}
		}
	}

	// FTS5 IDs directly (no Series_IDs struct hydration)
	terms := dbmodels.NormalizeQuery(trimmed)
	req := dbmodels.IntoQueryRequests(dbmodels.SERIES_FTS5_FIELDS, terms)
	if len(req) > 0 {
		if ftsIDs, err := dbmodels.FTS5Search(app, dbmodels.SERIES_TABLE, req...); err == nil {
			for _, id := range ftsIDs {
				if id.ID != "" {
					result[id.ID] = struct{}{}
				}
			}
		}
	}

	if _, err := strconv.Atoi(trimmed); err == nil {
		entryRows := []struct {
			ID     string `db:"id"`
			Series string `db:"series"`
		}{}
		err := app.DB().
			Select(dbmodels.ID_FIELD, dbmodels.SERIES_TABLE).
			From(dbmodels.ENTRIES_TABLE).
			Where(dbx.HashExp{dbmodels.MUSENALMID_FIELD: trimmed}).
			All(&entryRows)
		if err != nil {
			return nil, err
		}
		if len(entryRows) > 0 {
			idSeries, err := seriesIDsFromEntryRows(app, entryRows)
			if err != nil {
				return nil, err
			}
			for id := range idSeries {
				result[id] = struct{}{}
			}
		}
	}

	return result, nil
}

func firstTitleLetter(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) == 0 {
		return ""
	}
	return string(runes[0])
}

func normalizeAdminLetter(letter string) string {
	switch strings.ToUpper(strings.TrimSpace(letter)) {
	case "Ä":
		return "A"
	case "Ö":
		return "O"
	case "Ü":
		return "U"
	default:
		return strings.ToUpper(strings.TrimSpace(letter))
	}
}

func normalizedAdminInitial(value string) string {
	return normalizeAdminLetter(firstTitleLetter(value))
}

func buildReihenBandLinks(series *dbmodels.Series, entries map[string]*dbmodels.Entry, rels []*dbmodels.REntriesSeries, preferredEntries []*dbmodels.Entry) []*ReihenBandLink {
	links := make([]*ReihenBandLink, 0, len(preferredEntries)+len(rels))
	seen := make(map[string]struct{}, len(preferredEntries)+len(rels))
	for _, entry := range preferredEntries {
		if entry == nil || entry.Id == "" {
			continue
		}
		if _, dup := seen[entry.Id]; dup {
			continue
		}
		seen[entry.Id] = struct{}{}
		links = append(links, &ReihenBandLink{Entry: entry})
	}
	for _, rel := range rels {
		if rel == nil || rel.Entry() == "" {
			continue
		}
		if _, dup := seen[rel.Entry()]; dup {
			continue
		}
		entry := entries[rel.Entry()]
		if entry == nil {
			continue
		}
		seen[entry.Id] = struct{}{}
		links = append(links, &ReihenBandLink{
			Entry:    entry,
			Relation: rel,
		})
	}
	var entryOrder []string
	if series != nil {
		entryOrder = series.EntryOrder()
	}
	dbmodels.SortSeriesItems(links, entryOrder, func(link *ReihenBandLink) dbmodels.SeriesEntrySortKey {
		if link == nil || link.Entry == nil {
			return dbmodels.SeriesEntrySortKey{}
		}
		return dbmodels.SeriesEntrySortKey{
			EntryID:        link.Entry.Id,
			Year:           link.Entry.Year(),
			PreferredTitle: link.Entry.PreferredTitle(),
			MusenalmID:     link.Entry.MusenalmID(),
		}
	})
	return links
}

func (p *ReihenAdminPage) buildSingleSeriesRowData(app core.App, id string, req *templating.Request) (map[string]any, error) {
	series, err := dbmodels.Series_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	preferredEntries, err := dbmodels.Entries_Series(app, series.Id)
	if err != nil {
		return nil, err
	}

	relations, err := dbmodels.REntriesSeries_Seriess(app, []any{series.Id})
	if err != nil {
		return nil, err
	}

	entriesMap := make(map[string]*dbmodels.Entry, len(preferredEntries)+len(relations))
	for _, entry := range preferredEntries {
		if entry != nil {
			entriesMap[entry.Id] = entry
		}
	}
	missingRelEntryIDs := make([]any, 0)
	for _, rel := range relations {
		if rel == nil || rel.Entry() == "" {
			continue
		}
		if _, ok := entriesMap[rel.Entry()]; !ok {
			missingRelEntryIDs = append(missingRelEntryIDs, rel.Entry())
		}
	}
	if len(missingRelEntryIDs) > 0 {
		relEntries, err := dbmodels.Entries_IDs(app, missingRelEntryIDs)
		if err != nil {
			return nil, err
		}
		for _, entry := range relEntries {
			if entry != nil {
				entriesMap[entry.Id] = entry
			}
		}
	}

	var editorUser *dbmodels.User
	if editorID := series.Editor(); editorID != "" {
		user, err := dbmodels.Users_ID(app, editorID)
		if err == nil {
			editorUser = user
		} else {
			app.Logger().Error("Failed to get editor user for series", "error", err)
		}
	}

	bandLinks := buildReihenBandLinks(series, entriesMap, relations, preferredEntries)
	data := map[string]any{
		"series":       series,
		"editor_user":  editorUser,
		"band_links":   bandLinks,
		"band_count":   len(bandLinks),
		"can_edit":     req.IsAdmin() || req.IsEditor(),
		"expanded":     false,
		"details_open": false,
	}

	return data, nil
}
