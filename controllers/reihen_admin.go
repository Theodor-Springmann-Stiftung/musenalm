package controllers

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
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

type adminReihenLazyFilterOption struct {
	Value string
	Label string
}

type adminReihenLazyFilterData struct {
	Kind        string
	Title       string
	Placeholder string
	SpinnerID   string
	Options     []adminReihenLazyFilterOption
}

func (p *ReihenAdminPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	musenalmApp, ok := ia.(*musapp.App)
	if !ok {
		return fmt.Errorf("unexpected app type %T", ia)
	}
	rg := router.Group(URL_REIHEN_ADMIN)
	rg.GET("", p.handlePage(engine, app, musenalmApp))
	rg.GET("results/", p.handleResults(engine, app, musenalmApp))
	rg.GET("more/", p.handleMore(engine, app, musenalmApp))
	rg.GET("filters/{kind}/", p.handleFilterOptions(engine, app, musenalmApp))
	rg.GET("row/{id}", p.handleRow(engine, app))
	rg.GET("details/{id}", p.handleDetails(engine, app))
	rg.GET("delete-info/{id}", p.handleDeleteInfo(engine, app))
	return nil
}

func (p *ReihenAdminPage) handlePage(engine *templating.Engine, app core.App, musenalmApp *musapp.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, musenalmApp, e, req, true, true)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		return engine.Response200(e, p.Template, data, adminPageLayout(e, p.Layout))
	}
}

func (p *ReihenAdminPage) handleResults(engine *templating.Engine, app core.App, musenalmApp *musapp.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, musenalmApp, e, req, true, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		return engine.Response200(e, URL_REIHEN_ADMIN_RESULTS, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleMore(engine *templating.Engine, app core.App, musenalmApp *musapp.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, musenalmApp, e, req, false, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}

		hasMore := "false"
		if hasMoreVal, ok := data["has_more"].(bool); ok && hasMoreVal {
			hasMore = "true"
		}
		e.Response.Header().Set("X-Has-More", hasMore)
		if nextOffsetVal, ok := data["next_offset"].(int); ok {
			e.Response.Header().Set("X-Next-Offset", strconv.Itoa(nextOffsetVal))
		} else {
			e.Response.Header().Set("X-Next-Offset", "0")
		}
		if currentCountVal, ok := data["current_count"].(int); ok {
			e.Response.Header().Set("X-Current-Count", strconv.Itoa(currentCountVal))
		} else {
			e.Response.Header().Set("X-Current-Count", "0")
		}
		if totalCountVal, ok := data["total_count"].(int); ok {
			e.Response.Header().Set("X-Total-Count", strconv.Itoa(totalCountVal))
		} else {
			e.Response.Header().Set("X-Total-Count", "0")
		}

		return engine.Response200(e, TEMPLATE_REIHEN_ADMIN_MORE, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleFilterOptions(engine *templating.Engine, app core.App, musenalmApp *musapp.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_LOGIN)
		}

		data, err := buildAdminReihenLazyFilterData(app, musenalmApp, e.Request.PathValue("kind"))
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		return engine.Response200(e, TEMPLATE_REIHEN_ADMIN_FILTERS, map[string]any{
			"Kind":        data.Kind,
			"Title":       data.Title,
			"Placeholder": data.Placeholder,
			"SpinnerID":   data.SpinnerID,
			"Options":     data.Options,
		}, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleDeleteInfo(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_LOGIN)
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

		data := map[string]any{
			"series":  series,
			"entries": entries,
		}

		return engine.Response200(e, TEMPLATE_REIHEN_ADMIN_DELETE_INFO, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *ReihenAdminPage) handleRow(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_LOGIN)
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
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_LOGIN)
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

	offset := 0
	if offsetStr := strings.TrimSpace(e.Request.URL.Query().Get("offset")); offsetStr != "" {
		if val, err := strconv.Atoi(offsetStr); err == nil && val >= 0 {
			offset = val
		}
	}

	search := strings.TrimSpace(e.Request.URL.Query().Get("search"))
	letter := strings.ToUpper(strings.TrimSpace(e.Request.URL.Query().Get("letter")))
	status := strings.TrimSpace(e.Request.URL.Query().Get("status"))
	person := strings.TrimSpace(e.Request.URL.Query().Get("person"))
	place := strings.TrimSpace(e.Request.URL.Query().Get("place"))
	yearStr := strings.TrimSpace(e.Request.URL.Query().Get("year"))
	entry := strings.TrimSpace(e.Request.URL.Query().Get("entry"))
	sortField := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("sort")))
	sortOrder := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("order")))

	if sortField != "title" && sortField != "nr" && sortField != "updated" {
		sortField = "title"
	}
	if sortOrder != "asc" && sortOrder != "desc" {
		sortOrder = "asc"
	}

	if letter != "" {
		letter = normalizeAdminLetter(letter)
		if !validAdminLetters[letter] {
			letter = ""
		}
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
	if filteredIDs != nil && len(filteredIDs) == 0 {
		data["result"] = &ReihenAdminResult{
			Series:     []*dbmodels.Series{},
			BandCounts: map[string]int{},
			Users:      map[string]*dbmodels.User{},
		}
		data["offset"] = offset
		data["total_count"] = 0
		data["current_count"] = 0
		data["has_more"] = false
		data["next_offset"] = 0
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
		timer.Mark("filter_data")
		return data, nil
	}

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
	totalCount := int(totalCount64)
	timer.Mark("count_query")

	queryOffset, limit, currentCount, nextOffset, hasMore := paginatedQueryWindow(offset, totalCount, REIHEN_ADMIN_PAGE_SIZE, showAggregated)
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

	result, err := loadAdminReihenPageResult(app, musenalmApp, pageSeries)
	if err != nil {
		return data, err
	}
	timer.Mark("page_result")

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

type adminReihenFilterData struct {
	Statuses     []map[string]string
	StatusLabels map[string]string
	Agents       []adminReihenLazyFilterOption
	AgentLabels  map[string]string
	Places       []*dbmodels.Place
	PlaceLabels  map[string]string
	Years        []int
	YearLabels   map[string]string
}

func buildAdminReihenSelectedFilterLabels(filterData *adminReihenFilterData, status, person, place, year string) map[string]string {
	labels := map[string]string{
		"status": "",
		"person": "",
		"place":  "",
		"year":   "",
	}
	if filterData == nil {
		return labels
	}

	if status != "" {
		if label, ok := filterData.StatusLabels[status]; ok && label != "" {
			labels["status"] = label
		} else {
			labels["status"] = status
		}
	}
	if person != "" {
		if label, ok := filterData.AgentLabels[person]; ok && label != "" {
			labels["person"] = label
		} else {
			labels["person"] = person
		}
	}
	if place != "" {
		if label, ok := filterData.PlaceLabels[place]; ok && label != "" {
			labels["place"] = label
		} else {
			labels["place"] = place
		}
	}
	if year != "" {
		if label, ok := filterData.YearLabels[year]; ok && label != "" {
			labels["year"] = label
		} else {
			labels["year"] = year
		}
	}

	return labels
}

func buildAdminReihenFilterData(app core.App, musenalmApp *musapp.App) (*adminReihenFilterData, error) {
	entryAgentIDs, err := musenalmApp.GetEntryAgentOrderIDs()
	if err != nil {
		return nil, err
	}
	agentOptions, agentLabels, err := buildBaendeAgentOptions(app, musenalmApp, entryAgentIDs)
	if err != nil {
		return nil, err
	}

	places := []*dbmodels.Place{}
	if err := app.RecordQuery(dbmodels.PLACES_TABLE).All(&places); err != nil {
		return nil, err
	}
	placeMap := make(map[string]*dbmodels.Place, len(places))
	for _, place := range places {
		if place != nil {
			placeMap[place.Id] = place
		}
	}

	yearRows := []struct {
		Year int `db:"year"`
	}{}
	if err := app.DB().
		NewQuery("SELECT DISTINCT " + dbmodels.YEAR_FIELD + " AS year FROM " + dbmodels.ENTRIES_TABLE + " ORDER BY " + dbmodels.YEAR_FIELD).
		All(&yearRows); err != nil {
		return nil, err
	}
	years := make(map[int]struct{}, len(yearRows))
	for _, row := range yearRows {
		years[row.Year] = struct{}{}
	}

	return &adminReihenFilterData{
		Statuses:     buildNonEntryStatusFilters(),
		StatusLabels: buildNonEntryStatusLabelMap(),
		Agents:       toAdminReihenFilterOptions(agentOptions),
		AgentLabels:  agentLabels,
		Places:       buildAdminReihenPlaceFilters(placeMap),
		PlaceLabels:  buildAdminReihenPlaceLabelMap(placeMap),
		Years:        buildAdminReihenYearFilters(years),
		YearLabels:   buildAdminReihenYearLabelMap(years),
	}, nil
}

func buildAdminReihenLazyFilterData(app core.App, musenalmApp *musapp.App, kind string) (*adminReihenLazyFilterData, error) {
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
		return &adminReihenLazyFilterData{
			Kind:        kind,
			Title:       "Person",
			Placeholder: "Personen filtern...",
			SpinnerID:   "reihen-person-spinner",
			Options:     toAdminReihenFilterOptions(agentOptions),
		}, nil
	case "place":
		placeIDs, err := musenalmApp.GetPlaceOrderIDs()
		if err != nil {
			return nil, err
		}
		placeOptions, _ := buildBaendePlaceOptions(musenalmApp, placeIDs)
		return &adminReihenLazyFilterData{
			Kind:        kind,
			Title:       "Ort",
			Placeholder: "Orte filtern...",
			SpinnerID:   "reihen-place-spinner",
			Options:     toAdminReihenFilterOptions(placeOptions),
		}, nil
	case "year":
		cache, err := musenalmApp.EnsureBaendeCache()
		if err != nil {
			return nil, err
		}
		years := cache.Years
		if len(years) == 0 && len(cache.Entries) > 0 {
			years = buildYearFilters(cache.Entries)
		}
		options := make([]adminReihenLazyFilterOption, 0, len(years))
		for _, year := range years {
			label := strconv.Itoa(year)
			if year == 0 {
				label = "ohne Jahr"
			}
			options = append(options, adminReihenLazyFilterOption{
				Value: strconv.Itoa(year),
				Label: label,
			})
		}
		return &adminReihenLazyFilterData{
			Kind:        kind,
			Title:       "Jahr",
			Placeholder: "Jahre filtern...",
			SpinnerID:   "reihen-year-spinner",
			Options:     options,
		}, nil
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

func toAdminReihenFilterOptions(options []baendeLazyFilterOption) []adminReihenLazyFilterOption {
	converted := make([]adminReihenLazyFilterOption, 0, len(options))
	for _, option := range options {
		converted = append(converted, adminReihenLazyFilterOption{
			Value: option.Value,
			Label: option.Label,
		})
	}
	return converted
}

func buildAdminReihenPlaceFilters(placeMap map[string]*dbmodels.Place) []*dbmodels.Place {
	places := make([]*dbmodels.Place, 0, len(placeMap))
	for _, place := range placeMap {
		places = append(places, place)
	}
	dbmodels.Sort_Places_Name(places)
	return places
}

func buildAdminReihenPlaceLabelMap(placeMap map[string]*dbmodels.Place) map[string]string {
	labels := map[string]string{}
	for id, place := range placeMap {
		if place != nil {
			labels[id] = place.Name()
		}
	}
	return labels
}

func buildAdminReihenYearFilters(years map[int]struct{}) []int {
	result := make([]int, 0, len(years))
	for year := range years {
		result = append(result, year)
	}
	slices.Sort(result)
	return result
}

func buildAdminReihenYearLabelMap(years map[int]struct{}) map[string]string {
	labels := map[string]string{}
	for year := range years {
		if year == 0 {
			labels["0"] = "ohne Jahr"
			continue
		}
		labels[strconv.Itoa(year)] = strconv.Itoa(year)
	}
	return labels
}

func buildReihenBandLinksMap(series []*dbmodels.Series, entries map[string]*dbmodels.Entry, seriesEntries map[string][]*dbmodels.REntriesSeries, preferredSeriesEntries map[string][]*dbmodels.Entry) map[string][]*ReihenBandLink {
	result := make(map[string][]*ReihenBandLink, len(series))
	for _, item := range series {
		if item == nil {
			continue
		}
		result[item.Id] = buildReihenBandLinks(item, entries, seriesEntries[item.Id], preferredSeriesEntries[item.Id])
	}
	return result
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

func sortSeriesRelationsForAdmin(rels []*dbmodels.REntriesSeries, entries map[string]*dbmodels.Entry) []*dbmodels.REntriesSeries {
	sorted := make([]*dbmodels.REntriesSeries, 0, len(rels))
	for _, rel := range rels {
		if rel != nil {
			sorted = append(sorted, rel)
		}
	}
	collator := collate.New(language.German)
	slices.SortFunc(sorted, func(i, j *dbmodels.REntriesSeries) int {
		iEntry := entries[i.Entry()]
		jEntry := entries[j.Entry()]
		if iEntry == nil && jEntry == nil {
			return 0
		}
		if iEntry == nil {
			return 1
		}
		if jEntry == nil {
			return -1
		}
		if iEntry.Year() == jEntry.Year() {
			return collator.CompareString(iEntry.PreferredTitle(), jEntry.PreferredTitle())
		}
		return iEntry.Year() - jEntry.Year()
	})
	return sorted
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
