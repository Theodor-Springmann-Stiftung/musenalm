package controllers

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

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
	BAENDE_PAGE_SIZE = 80
)

func init() {
	bp := &BaendePage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_BAENDE_NAME,
			URL:      URL_BAENDE,
			Template: TEMPLATE_BAENDE,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	}
	musapp.Register(bp)
}

type BaendePage struct {
	pagemodels.StaticPage
}

type BaendeResult struct {
	Entries       []*dbmodels.Entry
	Series        map[string]*dbmodels.Series
	EntriesSeries map[string][]*dbmodels.REntriesSeries
	SeriesLinks   map[string][]*BaendeSeriesLink
	Places        map[string]*dbmodels.Place
	PlaceLabels   map[string][]string
	PlaceLinks    map[string][]*BaendeRelationLink
	Agents        map[string]*dbmodels.Agent
	EntriesAgents map[string][]*dbmodels.REntriesAgents
	AgentLabels   map[string][]string
	AgentLinks    map[string][]*BaendeRelationLink
	Items         map[string][]*dbmodels.Item
	Users         map[string]*dbmodels.User
	ContentsCount map[string]int
}

type BaendeSeriesLink struct {
	Series      *musapp.SeriesDisplay
	Relation    *dbmodels.REntriesSeries
	IsPreferred bool
}

type BaendeRelationLink struct {
	ID    string
	Label string
}

type baendeFilterData struct {
	Statuses     []map[string]string
	StatusLabels map[string]string
	Agents       []baendeLazyFilterOption
	AgentLabels  map[string]string
	Users        []baendeLazyFilterOption
	UserLabels   map[string]string
	Places       []baendeLazyFilterOption
	PlaceLabels  map[string]string
	Years        []int
	YearLabels   map[string]string
	Series       []baendeLazyFilterOption
	SeriesLabels map[string]string
}

type baendeLazyFilterOption struct {
	Value       string
	Label       string
	Meta        string
	MetaIsBadge bool
}

type baendeLazyFilterData struct {
	Kind        string
	Title       string
	Placeholder string
	SpinnerID   string
	Options     []baendeLazyFilterOption
}

func (p *BaendePage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	rg := router.Group(URL_BAENDE)
	rg.GET("", p.handlePage(engine, app, ia))
	rg.GET("results/", p.handleResults(engine, app, ia))
	rg.GET("more/", p.handleMore(engine, app, ia))
	rg.GET("filters/{kind}/", p.handleFilterOptions(engine, app, ia))
	rg.GET("delete-info/{id}", p.handleDeleteInfo(engine, app))
	return nil
}

func (p *BaendePage) handlePage(engine *templating.Engine, app core.App, ma pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_BAENDE_LOGIN_REDIRECT+redirectTo)
		}

		data, err := p.buildResultData(app, ma, e, req, true, true)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		return engine.Response200(e, p.Template, data, adminPageLayout(e, p.Layout))
	}
}

func (p *BaendePage) handleResults(engine *templating.Engine, app core.App, ma pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_BAENDE_LOGIN_REDIRECT+redirectTo)
		}

		data, err := p.buildResultData(app, ma, e, req, true, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		return engine.Response200(e, URL_BAENDE_RESULTS, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *BaendePage) handleFilterOptions(engine *templating.Engine, app core.App, ma pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_BAENDE_LOGIN)
		}

		data, err := buildBaendeLazyFilterData(ma, e.Request.PathValue("kind"))
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		return engine.Response200(e, TEMPLATE_BAENDE_FILTERS, map[string]any{
			"Kind":        data.Kind,
			"Title":       data.Title,
			"Placeholder": data.Placeholder,
			"SpinnerID":   data.SpinnerID,
			"Options":     data.Options,
		}, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *BaendePage) handleDeleteInfo(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_BAENDE_LOGIN)
		}

		id := e.Request.PathValue("id")
		if id == "" {
			return engine.Response404(e, nil, nil)
		}

		entry, err := dbmodels.Entries_MusenalmID(app, id)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		items, err := dbmodels.Items_Entry(app, entry.Id)
		if err != nil {
			app.Logger().Error("Failed to get items for delete dialog", "error", err)
		}

		contents, err := dbmodels.Contents_Entry(app, entry.Id)
		if err != nil {
			app.Logger().Error("Failed to get contents for delete dialog", "error", err)
		}

		dbmodels.Sort_Contents_Numbering(contents)

		data := map[string]any{
			"entry":    entry,
			"items":    items,
			"contents": contents,
		}

		return engine.Response200(e, TEMPLATE_BAENDE_DELETE_INFO, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *BaendePage) buildResultData(app core.App, ma pagemodels.IApp, e *core.RequestEvent, req *templating.Request, showAggregated bool, includePageMeta bool) (data map[string]any, err error) {
	data = map[string]any{}
	timer := newAdminRequestTimer(app, e, "baende", showAggregated)
	defer func() {
		timer.Finish(err)
	}()

	displayApp, ok := ma.(*musapp.App)
	if !ok {
		return data, fmt.Errorf("unexpected app type %T", ma)
	}

	// Get offset from query params (default 0)
	offset := 0
	if offsetStr := e.Request.URL.Query().Get("offset"); offsetStr != "" {
		if val, err := strconv.Atoi(offsetStr); err == nil && val >= 0 {
			offset = val
		}
	}

	// Get filters from query params
	search := strings.TrimSpace(e.Request.URL.Query().Get("search"))
	letter := normalizeAdminLetter(e.Request.URL.Query().Get("letter"))
	status := strings.TrimSpace(e.Request.URL.Query().Get("status"))
	person := strings.TrimSpace(e.Request.URL.Query().Get("person"))
	user := strings.TrimSpace(e.Request.URL.Query().Get("user"))
	yearStr := strings.TrimSpace(e.Request.URL.Query().Get("year"))
	place := strings.TrimSpace(e.Request.URL.Query().Get("place"))
	series := strings.TrimSpace(e.Request.URL.Query().Get("series"))

	// Validate letter
	if letter != "" {
		if letter < "A" || letter > "Z" {
			letter = ""
		}
	}

	// Get sort parameters
	sort := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("sort")))
	order := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("order")))

	// Validate sort field - whitelist approach for security
	validSorts := map[string]bool{
		"title":          true,
		"alm":            true,
		"year":           true,
		"signatur":       true,
		"responsibility": true,
		"place":          true,
		"linked_places":  true,
		"linked_persons": true,
		"updated":        true,
	}
	if !validSorts[sort] {
		sort = "title" // default
	}

	// Validate order
	if order != "asc" && order != "desc" {
		order = "asc" // default
	}
	timer.Mark("params")

	// Load from cache
	cacheInterface, err := ma.GetBaendeCache()
	if err != nil {
		return data, err
	}
	timer.Mark("cache_load")

	// Extract data from cache using interface methods
	allEntries, ok := cacheInterface.GetEntries().([]*dbmodels.Entry)
	if !ok {
		return data, fmt.Errorf("failed to get entries from cache")
	}

	sortedEntries, ok := cacheInterface.GetSortedEntries().(map[string][]*dbmodels.Entry)
	if !ok {
		return data, fmt.Errorf("failed to get sorted entries from cache")
	}

	usersMap, ok := cacheInterface.GetUsers().(map[string]*dbmodels.User)
	if !ok {
		return data, fmt.Errorf("failed to get users from cache")
	}
	timer.Mark("cache_extract")

	// Apply search/letter/filters
	filteredEntries := selectBaendeSortedEntries(sortedEntries, sort)
	if filteredEntries == nil {
		filteredEntries = allEntries
	}
	if search != "" {
		trimmedSearch := strings.TrimSpace(search)
		matchedIDs, searchErr := searchBaendeEntryIDs(app, trimmedSearch)
		if searchErr != nil {
			return data, searchErr
		}
		filteredEntries = filterEntriesByIDSet(filteredEntries, matchedIDs)
		data["search"] = trimmedSearch
	}
	if letter != "" {
		filteredEntries = filterEntriesByLetter(filteredEntries, letter)
	}

	if status != "" {
		filteredEntries = filterEntriesByStatus(filteredEntries, status)
	}
	if person != "" {
		filteredEntries, err = filterEntriesByAgent(app, filteredEntries, person)
		if err != nil {
			return data, err
		}
	}
	if user != "" {
		filteredEntries = filterEntriesByEditor(filteredEntries, user)
	}
	if yearStr != "" {
		yearVal, err := strconv.Atoi(yearStr)
		if err != nil {
			filteredEntries = []*dbmodels.Entry{}
		} else {
			filteredEntries = filterEntriesByYear(filteredEntries, yearVal)
		}
	}
	if place != "" {
		filteredEntries = filterEntriesByPlace(filteredEntries, place)
	}
	if series != "" {
		filteredEntries, err = filterEntriesBySeries(app, filteredEntries, series)
		if err != nil {
			return data, err
		}
	}
	timer.Mark("filters")

	var itemsMap map[string][]*dbmodels.Item
	var entryAgentsMap map[string][]*dbmodels.REntriesAgents
	var entryPlaceLabels map[string][]string
	var entryAgentLabels map[string][]string
	if sort == "linked_places" {
		entryPlaceLabels = buildBaendePlaceLabelsDisplayMap(filteredEntries, displayApp)
	}
	if sort == "signatur" {
		itemsMap, err = loadBaendeItemsMap(app, filteredEntries)
		if err != nil {
			return data, err
		}
	}
	if sort == "linked_persons" {
		entryAgentsMap, err = loadBaendeEntryAgentsMap(app, filteredEntries)
		if err != nil {
			return data, err
		}
		entryAgentLabels = buildBaendeAgentLabelsDisplayMap(filteredEntries, entryAgentsMap, displayApp)
	}

	clonedForSort := false
	if requiresBaendeRuntimeSort(sort) || sort == "signatur" {
		filteredEntries = cloneBaendeEntrySlice(filteredEntries)
		clonedForSort = true
		sortBaendeEntries(filteredEntries, sort, itemsMap, entryPlaceLabels, entryAgentLabels)
	}

	// Reverse for descending order
	if order == "desc" {
		if clonedForSort {
			slices.Reverse(filteredEntries)
		} else {
			filteredEntries = reverseBaendeEntries(filteredEntries)
		}
	}
	timer.Mark("sort")

	// Calculate pagination
	totalCount := len(filteredEntries)
	var pageEntries []*dbmodels.Entry
	nextOffset := offset
	hasMore := false
	currentCount := 0

	if showAggregated {
		displayLimit := aggregatedDisplayLimit(offset, BAENDE_PAGE_SIZE)
		if displayLimit > totalCount {
			displayLimit = totalCount
		}
		if displayLimit < 0 {
			displayLimit = 0
		}
		pageEntries = filteredEntries[:displayLimit]
		nextOffset = displayLimit
		currentCount = len(pageEntries)
		hasMore = displayLimit < totalCount
	} else {
		start, endIndex := paginatedSliceBounds(offset, totalCount, BAENDE_PAGE_SIZE)
		pageEntries = filteredEntries[start:endIndex]
		nextOffset = endIndex
		currentCount = start + len(pageEntries)
		hasMore = endIndex < totalCount
	}
	timer.Mark("pagination")

	pageItemsMap := itemsMap
	if pageItemsMap == nil {
		pageItemsMap, err = loadBaendeItemsMap(app, pageEntries)
		if err != nil {
			return data, err
		}
	}

	pageEntryAgentsMap := entryAgentsMap
	if pageEntryAgentsMap == nil {
		pageEntryAgentsMap, err = loadBaendeEntryAgentsMap(app, pageEntries)
		if err != nil {
			return data, err
		}
	}

	pageEntrySeriesMap, err := loadBaendeEntrySeriesMap(app, pageEntries)
	if err != nil {
		return data, err
	}

	contentsCount, err := loadBaendeContentsCount(displayApp, pageEntries)
	if err != nil {
		return data, err
	}

	// Build result with cached associated data
	data["result"] = &BaendeResult{
		Entries:       pageEntries,
		EntriesSeries: pageEntrySeriesMap,
		SeriesLinks:   buildBaendeSeriesLinksDisplayMap(pageEntries, pageEntrySeriesMap, displayApp),
		EntriesAgents: pageEntryAgentsMap,
		Items:         pageItemsMap,
		Users:         usersMap,
		ContentsCount: contentsCount,
	}
	data["offset"] = offset
	data["total_count"] = totalCount
	data["current_count"] = currentCount
	data["has_more"] = hasMore
	data["next_offset"] = nextOffset
	data["letter"] = letter
	data["status"] = status
	data["person"] = person
	data["user"] = user
	data["year"] = yearStr
	data["place"] = place
	data["series"] = series
	data["sort_field"] = sort
	data["sort_order"] = order
	data["csrf_token"] = req.Session().Token
	timer.Mark("result")

	if includePageMeta {
		data["letters"] = adminAlphabet
		data["filter_statuses"] = buildStatusFilters()
		data["filter_status_labels"] = buildStatusLabelMap()
		data["selected_filter_labels"] = buildBaendeSelectedFilterLabelsDirect(displayApp, usersMap, status, person, user, yearStr, place, series)
	}
	timer.Mark("filter_data")

	return data, nil
}

func buildBaendeSelectedFilterLabelsDirect(displayApp *musapp.App, usersMap map[string]*dbmodels.User, status, person, user, year, place, series string) map[string]string {
	statusLabels := buildStatusLabelMap()
	labels := map[string]string{
		"status": statusLabels[status],
		"person": "",
		"user":   "",
		"year":   "",
		"place":  "",
		"series": "",
	}
	if person != "" && displayApp != nil {
		if d := displayApp.GetAgentDisplay(person); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["person"] = d.Name
		} else {
			labels["person"] = person
		}
	}
	if user != "" {
		if u := usersMap[user]; u != nil {
			name := strings.TrimSpace(u.Name())
			if name == "" {
				name = strings.TrimSpace(u.Email())
			}
			if name == "" {
				name = u.Id
			}
			labels["user"] = name
		} else {
			labels["user"] = user
		}
	}
	if year != "" {
		if year == "0" {
			labels["year"] = "ohne Jahr"
		} else {
			labels["year"] = year
		}
	}
	if place != "" && displayApp != nil {
		if d := displayApp.GetPlaceDisplay(place); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["place"] = d.Name
		} else {
			labels["place"] = place
		}
	}
	if series != "" && displayApp != nil {
		if d := displayApp.GetSeriesDisplay(series); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["series"] = d.Name
		} else {
			labels["series"] = series
		}
	}
	return labels
}

func buildBaendeSelectedFilterLabels(filterData *baendeFilterData, status, person, user, year, place, series string) map[string]string {
	labels := map[string]string{
		"status": "",
		"person": "",
		"user":   "",
		"year":   "",
		"place":  "",
		"series": "",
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
	if user != "" {
		if label, ok := filterData.UserLabels[user]; ok && label != "" {
			labels["user"] = label
		} else {
			labels["user"] = user
		}
	}
	if year != "" {
		if label, ok := filterData.YearLabels[year]; ok && label != "" {
			labels["year"] = label
		} else {
			labels["year"] = year
		}
	}
	if place != "" {
		if label, ok := filterData.PlaceLabels[place]; ok && label != "" {
			labels["place"] = label
		} else {
			labels["place"] = place
		}
	}
	if series != "" {
		if label, ok := filterData.SeriesLabels[series]; ok && label != "" {
			labels["series"] = label
		} else {
			labels["series"] = series
		}
	}

	return labels
}

func selectBaendeSortedEntries(sortedEntries map[string][]*dbmodels.Entry, sort string) []*dbmodels.Entry {
	if sortedEntries == nil {
		return nil
	}
	if entries, ok := sortedEntries[sort]; ok && entries != nil {
		return entries
	}
	return sortedEntries["title"]
}

func requiresBaendeRuntimeSort(sort string) bool {
	switch sort {
	case "linked_places", "linked_persons":
		return true
	default:
		return false
	}
}

func sortBaendeEntries(entries []*dbmodels.Entry, sort string, itemsMap map[string][]*dbmodels.Item, entryPlaceLabels map[string][]string, entryAgentLabels map[string][]string) {
	switch sort {
	case "alm":
		dbmodels.Sort_Entries_MusenalmID(entries)
	case "year":
		dbmodels.Sort_Entries_Year_Title(entries)
	case "signatur":
		dbmodels.Sort_Entries_Signatur(entries, itemsMap)
	case "responsibility":
		dbmodels.Sort_Entries_Responsibility_Title(entries)
	case "place":
		dbmodels.Sort_Entries_Place_Title(entries)
	case "linked_places":
		sortBaendeEntriesByLabels(entries, entryPlaceLabels)
	case "linked_persons":
		sortBaendeEntriesByLabels(entries, entryAgentLabels)
	case "updated":
		dbmodels.Sort_Entries_Updated(entries)
	default:
		dbmodels.Sort_Entries_Title_Year(entries)
	}
}

func reverseBaendeEntries(entries []*dbmodels.Entry) []*dbmodels.Entry {
	reversed := cloneBaendeEntrySlice(entries)
	slices.Reverse(reversed)
	return reversed
}

func cloneBaendeEntrySlice(entries []*dbmodels.Entry) []*dbmodels.Entry {
	cloned := make([]*dbmodels.Entry, len(entries))
	copy(cloned, entries)
	return cloned
}

func toAnyStrings(values []string) []any {
	res := make([]any, len(values))
	for i, value := range values {
		res[i] = value
	}
	return res
}

func entryIDsFromAgentRelations(rels []*dbmodels.REntriesAgents) map[string]struct{} {
	ids := make(map[string]struct{}, len(rels))
	for _, rel := range rels {
		if rel != nil && rel.Entry() != "" {
			ids[rel.Entry()] = struct{}{}
		}
	}
	return ids
}

func entryIDsFromSeriesRelations(rels []*dbmodels.REntriesSeries) map[string]struct{} {
	ids := make(map[string]struct{}, len(rels))
	for _, rel := range rels {
		if rel != nil && rel.Entry() != "" {
			ids[rel.Entry()] = struct{}{}
		}
	}
	return ids
}

func buildBaendeAgentOptions(app core.App, displayApp *musapp.App, agentIDs []string) ([]baendeLazyFilterOption, map[string]string, error) {
	options := make([]baendeLazyFilterOption, 0, len(agentIDs))
	labels := make(map[string]string, len(agentIDs))
	if len(agentIDs) == 0 {
		return options, labels, nil
	}

	for _, agentID := range agentIDs {
		display := displayApp.GetAgentDisplay(agentID)
		label := agentID
		option := baendeLazyFilterOption{Value: agentID, Label: label}
		if display != nil {
			if name := strings.TrimSpace(display.Name); name != "" {
				label = name
				option.Label = name
			}
			if display.CorporateBody {
				option.Meta = "ORG"
				option.MetaIsBadge = true
			} else if bio := strings.TrimSpace(display.LifeDates); bio != "" {
				option.Meta = bio
			}
		}
		labels[agentID] = label
		options = append(options, option)
	}

	return options, labels, nil
}

func buildBaendePlaceOptions(displayApp *musapp.App, placeIDs []string) ([]baendeLazyFilterOption, map[string]string) {
	options := make([]baendeLazyFilterOption, 0, len(placeIDs))
	labels := make(map[string]string, len(placeIDs))
	for _, placeID := range placeIDs {
		display := displayApp.GetPlaceDisplay(placeID)
		label := placeID
		if display != nil && strings.TrimSpace(display.Name) != "" {
			label = display.Name
		}
		labels[placeID] = label
		options = append(options, baendeLazyFilterOption{Value: placeID, Label: label})
	}
	return options, labels
}

func buildBaendeSeriesOptions(displayApp *musapp.App, seriesIDs []string) ([]baendeLazyFilterOption, map[string]string) {
	options := make([]baendeLazyFilterOption, 0, len(seriesIDs))
	labels := make(map[string]string, len(seriesIDs))
	for _, seriesID := range seriesIDs {
		display := displayApp.GetSeriesDisplay(seriesID)
		label := seriesID
		if display != nil && strings.TrimSpace(display.Name) != "" {
			label = display.Name
		}
		labels[seriesID] = label
		options = append(options, baendeLazyFilterOption{Value: seriesID, Label: label})
	}
	return options, labels
}

func loadBaendeItemsMap(app core.App, entries []*dbmodels.Entry) (map[string][]*dbmodels.Item, error) {
	itemsMap := map[string][]*dbmodels.Item{}
	if len(entries) == 0 {
		return itemsMap, nil
	}
	entryIDs := dbmodels.Ids(entries)
	allItems, err := dbmodels.Items_Entries(app, entryIDs)
	if err != nil {
		return nil, err
	}
	interestedEntries := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry != nil {
			interestedEntries[entry.Id] = struct{}{}
		}
	}
	for _, item := range allItems {
		if item == nil {
			continue
		}
		for _, entryID := range item.Entries() {
			if _, ok := interestedEntries[entryID]; ok {
				itemsMap[entryID] = append(itemsMap[entryID], item)
			}
		}
	}
	return itemsMap, nil
}

func loadBaendeEntryAgentsMap(app core.App, entries []*dbmodels.Entry) (map[string][]*dbmodels.REntriesAgents, error) {
	entryAgentsMap := map[string][]*dbmodels.REntriesAgents{}
	if len(entries) == 0 {
		return entryAgentsMap, nil
	}
	rels, err := dbmodels.REntriesAgents_Entries(app, dbmodels.Ids(entries))
	if err != nil {
		return nil, err
	}
	for _, rel := range rels {
		if rel != nil && rel.Entry() != "" {
			entryAgentsMap[rel.Entry()] = append(entryAgentsMap[rel.Entry()], rel)
		}
	}
	return entryAgentsMap, nil
}

func loadBaendeSeriesData(app core.App, entries []*dbmodels.Entry) (map[string]*dbmodels.Series, map[string][]*dbmodels.REntriesSeries, error) {
	seriesMap := map[string]*dbmodels.Series{}
	entrySeriesMap := map[string][]*dbmodels.REntriesSeries{}
	if len(entries) == 0 {
		return seriesMap, entrySeriesMap, nil
	}

	seenSeries := map[string]struct{}{}
	seriesIDs := []string{}

	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if sid := entry.Series(); sid != "" {
			if _, ok := seenSeries[sid]; !ok {
				seenSeries[sid] = struct{}{}
				seriesIDs = append(seriesIDs, sid)
			}
		}
	}

	rels, err := dbmodels.REntriesSeries_Entries(app, dbmodels.Ids(entries))
	if err != nil {
		return nil, nil, err
	}
	for _, rel := range rels {
		if rel == nil {
			continue
		}
		entrySeriesMap[rel.Entry()] = append(entrySeriesMap[rel.Entry()], rel)
		if rel.Series() != "" {
			if _, ok := seenSeries[rel.Series()]; !ok {
				seenSeries[rel.Series()] = struct{}{}
				seriesIDs = append(seriesIDs, rel.Series())
			}
		}
	}
	if len(seriesIDs) == 0 {
		return seriesMap, entrySeriesMap, nil
	}
	series, err := dbmodels.Series_IDs(app, toAnyStrings(seriesIDs))
	if err != nil {
		return nil, nil, err
	}
	for _, item := range series {
		if item != nil {
			seriesMap[item.Id] = item
		}
	}
	return seriesMap, entrySeriesMap, nil
}

func loadBaendeContentsCount(musenalmApp *musapp.App, entries []*dbmodels.Entry) (map[string]int, error) {
	summaryCache, err := musenalmApp.EnsureEntrySummaryCache()
	if err != nil {
		return nil, err
	}

	counts := make(map[string]int, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		counts[entry.Id] = summaryCache.Entries[entry.Id].ContentCount
	}
	return counts, nil
}

func buildBaendeFilterData(entries []*dbmodels.Entry, usersMap map[string]*dbmodels.User, agentOptions []baendeLazyFilterOption, placeOptions []baendeLazyFilterOption, seriesOptions []baendeLazyFilterOption, agentLabels map[string]string, placeLabels map[string]string, seriesLabels map[string]string) *baendeFilterData {
	return &baendeFilterData{
		Statuses:     buildStatusFilters(),
		StatusLabels: buildStatusLabelMap(),
		Agents:       agentOptions,
		AgentLabels:  agentLabels,
		Users:        buildUserFilters(usersMap),
		UserLabels:   buildUserLabelMap(usersMap),
		Places:       placeOptions,
		PlaceLabels:  placeLabels,
		Years:        buildYearFilters(entries),
		YearLabels:   buildYearLabelMap(entries),
		Series:       seriesOptions,
		SeriesLabels: seriesLabels,
	}
}

func loadBaendeEntrySeriesMap(app core.App, entries []*dbmodels.Entry) (map[string][]*dbmodels.REntriesSeries, error) {
	entrySeriesMap := map[string][]*dbmodels.REntriesSeries{}
	if len(entries) == 0 {
		return entrySeriesMap, nil
	}
	rels, err := dbmodels.REntriesSeries_Entries(app, dbmodels.Ids(entries))
	if err != nil {
		return nil, err
	}
	for _, rel := range rels {
		if rel != nil && rel.Entry() != "" {
			entrySeriesMap[rel.Entry()] = append(entrySeriesMap[rel.Entry()], rel)
		}
	}
	return entrySeriesMap, nil
}

func buildBaendeLazyFilterData(ma pagemodels.IApp, kind string) (*baendeLazyFilterData, error) {
	displayApp, ok := ma.(*musapp.App)
	if !ok {
		return nil, fmt.Errorf("unexpected app type %T", ma)
	}

	switch kind {
	case "person":
		agentCache, err := displayApp.EnsureEntryAgentOrderCache()
		if err != nil {
			return nil, err
		}
		options, _, err := buildBaendeAgentOptions(displayApp.Core(), displayApp, agentCache.IDs)
		if err != nil {
			return nil, err
		}
		return &baendeLazyFilterData{
			Kind:        kind,
			Title:       "Person",
			Placeholder: "Personen filtern...",
			SpinnerID:   "baende-person-spinner",
			Options:     options,
		}, nil
	case "user":
		cache, err := displayApp.EnsureBaendeCache()
		if err != nil {
			return nil, err
		}
		return &baendeLazyFilterData{
			Kind:        kind,
			Title:       "Benutzer",
			Placeholder: "Benutzer filtern...",
			SpinnerID:   "baende-user-spinner",
			Options:     buildUserFilters(cache.Users),
		}, nil
	case "year":
		cache, err := displayApp.EnsureBaendeCache()
		if err != nil {
			return nil, err
		}
		years := cache.Years
		if len(years) == 0 && len(cache.Entries) > 0 {
			years = buildYearFilters(cache.Entries)
		}
		options := make([]baendeLazyFilterOption, 0, len(years))
		for _, year := range years {
			label := strconv.Itoa(year)
			if year == 0 {
				label = "ohne Jahr"
			}
			options = append(options, baendeLazyFilterOption{
				Value: strconv.Itoa(year),
				Label: label,
			})
		}
		return &baendeLazyFilterData{
			Kind:        kind,
			Title:       "Jahr",
			Placeholder: "Jahre filtern...",
			SpinnerID:   "baende-year-spinner",
			Options:     options,
		}, nil
	case "place":
		placeCache, err := displayApp.EnsurePlaceOrderCache()
		if err != nil {
			return nil, err
		}
		options, _ := buildBaendePlaceOptions(displayApp, placeCache.IDs)
		return &baendeLazyFilterData{
			Kind:        kind,
			Title:       "Ort",
			Placeholder: "Orte filtern...",
			SpinnerID:   "baende-place-spinner",
			Options:     options,
		}, nil
	case "series":
		seriesCache, err := displayApp.EnsureSeriesOrderCache()
		if err != nil {
			return nil, err
		}
		options, _ := buildBaendeSeriesOptions(displayApp, seriesCache.IDs)
		return &baendeLazyFilterData{
			Kind:        kind,
			Title:       "Reihentitel",
			Placeholder: "Reihentitel filtern...",
			SpinnerID:   "baende-series-spinner",
			Options:     options,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported baende filter kind %q", kind)
	}
}

func loadBaendeFilterData(ma pagemodels.IApp) (*baendeFilterData, error) {
	cacheInterface, err := ma.GetBaendeCache()
	if err != nil {
		return nil, err
	}

	allEntries, ok := cacheInterface.GetEntries().([]*dbmodels.Entry)
	if !ok {
		return nil, fmt.Errorf("failed to get entries from cache")
	}
	usersMap, ok := cacheInterface.GetUsers().(map[string]*dbmodels.User)
	if !ok {
		return nil, fmt.Errorf("failed to get users from cache")
	}

	displayApp, ok := ma.(*musapp.App)
	if !ok {
		return nil, fmt.Errorf("unexpected app type %T", ma)
	}

	agentCache, err := displayApp.EnsureEntryAgentOrderCache()
	if err != nil {
		return nil, err
	}
	placeCache, err := displayApp.EnsurePlaceOrderCache()
	if err != nil {
		return nil, err
	}
	seriesCache, err := displayApp.EnsureSeriesOrderCache()
	if err != nil {
		return nil, err
	}

	agentOptions, agentLabels, err := buildBaendeAgentOptions(displayApp.Core(), displayApp, agentCache.IDs)
	if err != nil {
		return nil, err
	}
	placeOptions, placeLabels := buildBaendePlaceOptions(displayApp, placeCache.IDs)
	seriesOptions, seriesLabels := buildBaendeSeriesOptions(displayApp, seriesCache.IDs)

	return buildBaendeFilterData(allEntries, usersMap, agentOptions, placeOptions, seriesOptions, agentLabels, placeLabels, seriesLabels), nil
}

func (p *BaendePage) handleMore(engine *templating.Engine, app core.App, ma pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_BAENDE_LOGIN)
		}

		data, err := p.buildResultData(app, ma, e, req, false, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}

		// Add header to indicate if more results exist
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

		return engine.Response200(e, TEMPLATE_BAENDE_MORE, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

// filterEntriesByLetter performs in-memory filtering of entries by first letter
func filterEntriesByLetter(entries []*dbmodels.Entry, letter string) []*dbmodels.Entry {
	letter = normalizeAdminLetter(letter)
	var results []*dbmodels.Entry
	for _, entry := range entries {
		preferredTitle := entry.PreferredTitle()
		if normalizedAdminInitial(preferredTitle) == letter {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesByIDSet(entries []*dbmodels.Entry, ids map[string]struct{}) []*dbmodels.Entry {
	if len(ids) == 0 {
		return []*dbmodels.Entry{}
	}
	results := make([]*dbmodels.Entry, 0, min(len(entries), len(ids)))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if _, ok := ids[entry.Id]; ok {
			results = append(results, entry)
		}
	}
	return results
}

func searchBaendeEntryIDs(app core.App, search string) (map[string]struct{}, error) {
	query := strings.TrimSpace(search)
	if query == "" {
		return map[string]struct{}{}, nil
	}
	if utf8.RuneCountInString(query) < 3 {
		return searchBaendeEntryIDsQuick(app, query)
	}
	return searchBaendeEntryIDsFTS(app, query)
}

func searchBaendeEntryIDsFTS(app core.App, query string) (map[string]struct{}, error) {
	entryIDs := map[string]struct{}{}
	terms := dbmodels.NormalizeQuery(query)

	entryRequests := dbmodels.IntoQueryRequests(dbmodels.ENTRIES_FTS5_FIELDS, terms)
	if len(entryRequests) > 0 {
		ids, err := dbmodels.FTS5Search(app, dbmodels.ENTRIES_TABLE, entryRequests...)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			entryIDs[id.ID] = struct{}{}
		}
	}

	itemRequests := dbmodels.IntoQueryRequests([]string{dbmodels.ITEMS_IDENTIFIER_FIELD}, terms)
	if len(itemRequests) > 0 {
		ids, err := dbmodels.FTS5Search(app, dbmodels.ITEMS_TABLE, itemRequests...)
		if err != nil {
			return nil, err
		}
		if len(ids) > 0 {
			itemIDs := make([]any, 0, len(ids))
			for _, id := range ids {
				itemIDs = append(itemIDs, id.ID)
			}
			rows := []struct {
				Entries string `db:"entries"`
			}{}
			if err := app.DB().
				Select(dbmodels.ENTRIES_TABLE).
				From(dbmodels.ITEMS_TABLE).
				Where(dbx.In(dbmodels.ID_FIELD, itemIDs...)).
				All(&rows); err != nil {
				return nil, err
			}
			for _, row := range rows {
				for _, eid := range parseJSONOrSingleString(row.Entries) {
					entryIDs[eid] = struct{}{}
				}
			}
		}
	}

	return entryIDs, nil
}

func searchBaendeEntryIDsQuick(app core.App, query string) (map[string]struct{}, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" || utf8.RuneCountInString(trimmed) == 1 {
		return map[string]struct{}{}, nil
	}

	entryIDs := map[string]struct{}{}
	entryRows := []struct {
		ID string `db:"id"`
	}{}
	if err := app.DB().
		Select(dbmodels.ID_FIELD).
		From(dbmodels.ENTRIES_TABLE).
		Where(dbx.Or(
			dbx.Like(dbmodels.PREFERRED_TITLE_FIELD, trimmed).Match(true, true),
			dbx.Like(dbmodels.MUSENALMID_FIELD, trimmed).Match(true, true),
		)).
		All(&entryRows); err != nil {
		return nil, err
	}
	for _, row := range entryRows {
		if row.ID != "" {
			entryIDs[row.ID] = struct{}{}
		}
	}

	itemRows := []struct {
		Entries string `db:"entries"`
	}{}
	if err := app.DB().
		Select(dbmodels.ENTRIES_TABLE).
		From(dbmodels.ITEMS_TABLE).
		Where(dbx.Like(dbmodels.ITEMS_IDENTIFIER_FIELD, trimmed).Match(true, true)).
		All(&itemRows); err != nil {
		return nil, err
	}
	for _, row := range itemRows {
		for _, eid := range parseJSONOrSingleString(row.Entries) {
			entryIDs[eid] = struct{}{}
		}
	}

	return entryIDs, nil
}

func parseJSONOrSingleString(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var values []string
		if err := json.Unmarshal([]byte(trimmed), &values); err == nil {
			out := values[:0]
			for _, v := range values {
				if v = strings.TrimSpace(v); v != "" {
					out = append(out, v)
				}
			}
			return out
		}
	}
	return []string{trimmed}
}

func filterEntriesByStatus(entries []*dbmodels.Entry, status string) []*dbmodels.Entry {
	if status == "" {
		return entries
	}
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.EditState() == status {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesByAgent(app core.App, entries []*dbmodels.Entry, agentID string) ([]*dbmodels.Entry, error) {
	if agentID == "" {
		return entries, nil
	}
	rels, err := dbmodels.REntriesAgents_Agent(app, agentID)
	if err != nil {
		return nil, err
	}
	return filterEntriesByRelationSet(entries, entryIDsFromAgentRelations(rels)), nil
}

func filterEntriesByRelationSet(entries []*dbmodels.Entry, allowed map[string]struct{}) []*dbmodels.Entry {
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if _, ok := allowed[entry.Id]; ok {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesByYear(entries []*dbmodels.Entry, year int) []*dbmodels.Entry {
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Year() == year {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesByPlace(entries []*dbmodels.Entry, placeID string) []*dbmodels.Entry {
	if placeID == "" {
		return entries
	}
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		for _, pid := range entry.Places() {
			if pid == placeID {
				results = append(results, entry)
				break
			}
		}
	}
	return results
}

func filterEntriesByEditor(entries []*dbmodels.Entry, userID string) []*dbmodels.Entry {
	if userID == "" {
		return entries
	}
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Editor() == userID {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesBySeries(app core.App, entries []*dbmodels.Entry, seriesID string) ([]*dbmodels.Entry, error) {
	if seriesID == "" {
		return entries, nil
	}
	matchIDs := map[string]struct{}{}
	for _, entry := range entries {
		if entry != nil && entry.Series() == seriesID {
			matchIDs[entry.Id] = struct{}{}
		}
	}
	rels, err := dbmodels.REntriesSeries_Seriess(app, []any{seriesID})
	if err != nil {
		return nil, err
	}
	for id := range entryIDsFromSeriesRelations(rels) {
		matchIDs[id] = struct{}{}
	}
	return filterEntriesByRelationSet(entries, matchIDs), nil
}

func buildStatusFilters() []map[string]string {
	labels := buildStatusLabelMap()
	allowed := []string{"Unknown", "ToDo", "Review", "Seen", "Edited"}
	filters := make([]map[string]string, 0, len(allowed))
	for _, val := range allowed {
		label := val
		if mapped, ok := labels[val]; ok {
			label = mapped
		}
		filters = append(filters, map[string]string{
			"value": val,
			"label": label,
		})
	}
	return filters
}

func buildStatusLabelMap() map[string]string {
	return map[string]string{
		"Unknown": "Gesucht",
		"ToDo":    "Zu erledigen",
		"Review":  "Überprüfen",
		"Seen":    "Autopsiert",
		"Edited":  "Vollständig Erfasst",
	}
}

func buildNonEntryStatusFilters() []map[string]string {
	labels := buildNonEntryStatusLabelMap()
	allowed := []string{"Unknown", "ToDo", "Review", "Edited"}
	filters := make([]map[string]string, 0, len(allowed))
	for _, val := range allowed {
		label := val
		if mapped, ok := labels[val]; ok {
			label = mapped
		}
		filters = append(filters, map[string]string{
			"value": val,
			"label": label,
		})
	}
	return filters
}

func buildNonEntryStatusLabelMap() map[string]string {
	return map[string]string{
		"Unknown": "Unbekannt",
		"ToDo":    "Zu erledigen",
		"Review":  "Überprüfen",
		"Edited":  "Erfasst",
	}
}

func buildUserFilters(usersMap map[string]*dbmodels.User) []baendeLazyFilterOption {
	users := make([]*dbmodels.User, 0, len(usersMap))
	for _, user := range usersMap {
		users = append(users, user)
	}
	dbmodels.Sort_Users_Name(users)
	options := make([]baendeLazyFilterOption, 0, len(users))
	for _, user := range users {
		if user == nil {
			continue
		}
		options = append(options, baendeLazyFilterOption{
			Value: user.Id,
			Label: user.Name(),
		})
	}
	return options
}

func buildUserLabelMap(usersMap map[string]*dbmodels.User) map[string]string {
	labels := make(map[string]string, len(usersMap))
	for id, user := range usersMap {
		if user != nil {
			labels[id] = user.Name()
		}
	}
	return labels
}

func buildYearFilters(entries []*dbmodels.Entry) []int {
	yearSet := map[int]struct{}{}
	for _, entry := range entries {
		yearSet[entry.Year()] = struct{}{}
	}
	years := make([]int, 0, len(yearSet))
	for year := range yearSet {
		years = append(years, year)
	}
	slices.Sort(years)
	return years
}

func buildYearLabelMap(entries []*dbmodels.Entry) map[string]string {
	labels := map[string]string{}
	for _, entry := range entries {
		year := entry.Year()
		if _, ok := labels[strconv.Itoa(year)]; ok {
			continue
		}
		if year == 0 {
			labels[strconv.Itoa(year)] = "ohne Jahr"
		} else {
			labels[strconv.Itoa(year)] = strconv.Itoa(year)
		}
	}
	return labels
}

func buildBaendeSeriesLinksDisplayMap(entries []*dbmodels.Entry, entrySeriesMap map[string][]*dbmodels.REntriesSeries, displayApp *musapp.App) map[string][]*BaendeSeriesLink {
	linksMap := make(map[string][]*BaendeSeriesLink, len(entries))
	collator := collate.New(language.German)
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		rels := entrySeriesMap[entry.Id]
		links := make([]*BaendeSeriesLink, 0, len(rels)+1)
		for _, rel := range rels {
			if rel == nil || rel.Series() == "" {
				continue
			}
			display := displayApp.GetSeriesDisplay(rel.Series())
			if display == nil {
				continue
			}
			links = append(links, &BaendeSeriesLink{
				Series:   display,
				Relation: rel,
			})
		}
		if len(links) > 1 {
			slices.SortFunc(links, func(i, j *BaendeSeriesLink) int {
				return collator.CompareString(i.Series.Name, j.Series.Name)
			})
		}
		if sid := entry.Series(); sid != "" {
			if display := displayApp.GetSeriesDisplay(sid); display != nil {
				preferred := &BaendeSeriesLink{Series: display, IsPreferred: true}
				links = append([]*BaendeSeriesLink{preferred}, links...)
			}
		}
		linksMap[entry.Id] = links
	}
	return linksMap
}

func buildBaendePlaceLabelsMap(entries []*dbmodels.Entry, placesMap map[string]*dbmodels.Place) map[string][]string {
	labelsByEntry := make(map[string][]string, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		labelsByEntry[entry.Id] = collectBaendePlaceLabels(entry, placesMap)
	}
	return labelsByEntry
}

func buildBaendePlaceLabelsDisplayMap(entries []*dbmodels.Entry, displayApp *musapp.App) map[string][]string {
	labelsByEntry := make(map[string][]string, len(entries))
	collator := collate.New(language.German)
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		labels := make([]string, 0, len(entry.Places()))
		seen := make(map[string]struct{}, len(entry.Places()))
		for _, placeID := range entry.Places() {
			if placeID == "" {
				continue
			}
			display := displayApp.GetPlaceDisplay(placeID)
			if display == nil || strings.TrimSpace(display.Name) == "" {
				continue
			}
			if _, ok := seen[display.ID]; ok {
				continue
			}
			seen[display.ID] = struct{}{}
			labels = append(labels, display.Name)
		}
		if len(labels) > 1 {
			slices.SortFunc(labels, func(a, b string) int {
				return collator.CompareString(a, b)
			})
		}
		labelsByEntry[entry.Id] = labels
	}
	return labelsByEntry
}

func buildBaendePlaceLinksMap(entries []*dbmodels.Entry, placesMap map[string]*dbmodels.Place) map[string][]*BaendeRelationLink {
	linksByEntry := make(map[string][]*BaendeRelationLink, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		linksByEntry[entry.Id] = collectBaendePlaceLinks(entry, placesMap)
	}
	return linksByEntry
}

func collectBaendePlaceLabels(entry *dbmodels.Entry, placesMap map[string]*dbmodels.Place) []string {
	if entry == nil {
		return nil
	}
	labels := make([]string, 0, len(entry.Places()))
	seen := make(map[string]struct{}, len(entry.Places()))
	for _, placeID := range entry.Places() {
		if placeID == "" {
			continue
		}
		place := placesMap[placeID]
		if place == nil || place.Name() == "" {
			continue
		}
		label := place.Name()
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	sortGermanStrings(labels)
	return labels
}

func collectBaendePlaceLinks(entry *dbmodels.Entry, placesMap map[string]*dbmodels.Place) []*BaendeRelationLink {
	if entry == nil {
		return nil
	}
	links := make([]*BaendeRelationLink, 0, len(entry.Places()))
	seen := make(map[string]struct{}, len(entry.Places()))
	for _, placeID := range entry.Places() {
		if placeID == "" {
			continue
		}
		place := placesMap[placeID]
		if place == nil || place.Name() == "" {
			continue
		}
		if _, ok := seen[place.Id]; ok {
			continue
		}
		seen[place.Id] = struct{}{}
		links = append(links, &BaendeRelationLink{
			ID:    place.Id,
			Label: place.Name(),
		})
	}
	sortBaendeRelationLinks(links)
	return links
}

func buildBaendeAgentLabelsMap(entries []*dbmodels.Entry, entryAgentsMap map[string][]*dbmodels.REntriesAgents, agentsMap map[string]*dbmodels.Agent) map[string][]string {
	labelsByEntry := make(map[string][]string, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		labelsByEntry[entry.Id] = collectBaendeAgentLabels(entryAgentsMap[entry.Id], agentsMap)
	}
	return labelsByEntry
}

func buildBaendeAgentLabelsDisplayMap(entries []*dbmodels.Entry, entryAgentsMap map[string][]*dbmodels.REntriesAgents, displayApp *musapp.App) map[string][]string {
	labelsByEntry := make(map[string][]string, len(entries))
	collator := collate.New(language.German)
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		labels := make([]string, 0, len(entryAgentsMap[entry.Id]))
		seen := make(map[string]struct{}, len(entryAgentsMap[entry.Id]))
		for _, rel := range entryAgentsMap[entry.Id] {
			if rel == nil {
				continue
			}
			display := displayApp.GetAgentDisplay(rel.Agent())
			if display == nil || strings.TrimSpace(display.Name) == "" {
				continue
			}
			if _, ok := seen[display.ID]; ok {
				continue
			}
			seen[display.ID] = struct{}{}
			labels = append(labels, display.Name)
		}
		if len(labels) > 1 {
			slices.SortFunc(labels, func(a, b string) int {
				return collator.CompareString(a, b)
			})
		}
		labelsByEntry[entry.Id] = labels
	}
	return labelsByEntry
}

func buildBaendeAgentLinksMap(entries []*dbmodels.Entry, entryAgentsMap map[string][]*dbmodels.REntriesAgents, agentsMap map[string]*dbmodels.Agent) map[string][]*BaendeRelationLink {
	linksByEntry := make(map[string][]*BaendeRelationLink, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		linksByEntry[entry.Id] = collectBaendeAgentLinks(entryAgentsMap[entry.Id], agentsMap)
	}
	return linksByEntry
}

func collectBaendeAgentLabels(rels []*dbmodels.REntriesAgents, agentsMap map[string]*dbmodels.Agent) []string {
	labels := make([]string, 0, len(rels))
	seen := make(map[string]struct{}, len(rels))
	for _, rel := range rels {
		if rel == nil {
			continue
		}
		agent := agentsMap[rel.Agent()]
		if agent == nil || agent.Name() == "" {
			continue
		}
		label := agent.Name()
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	sortGermanStrings(labels)
	return labels
}

func collectBaendeAgentLinks(rels []*dbmodels.REntriesAgents, agentsMap map[string]*dbmodels.Agent) []*BaendeRelationLink {
	links := make([]*BaendeRelationLink, 0, len(rels))
	seen := make(map[string]struct{}, len(rels))
	for _, rel := range rels {
		if rel == nil {
			continue
		}
		agent := agentsMap[rel.Agent()]
		if agent == nil || agent.Name() == "" {
			continue
		}
		if _, ok := seen[agent.Id]; ok {
			continue
		}
		seen[agent.Id] = struct{}{}
		links = append(links, &BaendeRelationLink{
			ID:    agent.Id,
			Label: agent.Name(),
		})
	}
	sortBaendeRelationLinks(links)
	return links
}

func sortBaendeEntriesByLabels(entries []*dbmodels.Entry, labelsByEntry map[string][]string) {
	if len(entries) <= 1 {
		return
	}
	collator := collate.New(language.German)
	joined := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry != nil {
			joined[entry.Id] = baendeJoinedLabels(labelsByEntry[entry.Id])
		}
	}
	slices.SortFunc(entries, func(a, b *dbmodels.Entry) int {
		if cmp := collator.CompareString(joined[a.Id], joined[b.Id]); cmp != 0 {
			return cmp
		}
		return compareBaendeTitles(collator, a, b)
	})
}

func baendeJoinedLabels(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	return strings.Join(labels, " | ")
}

func compareBaendeTitles(collator *collate.Collator, a, b *dbmodels.Entry) int {
	aTitle := baendeSortTitle(a)
	bTitle := baendeSortTitle(b)
	if cmp := collator.CompareString(aTitle, bTitle); cmp != 0 {
		return cmp
	}
	if a.Year() != b.Year() {
		if a.Year() < b.Year() {
			return -1
		}
		return 1
	}
	return collator.CompareString(a.MusenalmIDString(), b.MusenalmIDString())
}

func baendeSortTitle(entry *dbmodels.Entry) string {
	if entry == nil {
		return ""
	}
	if title := strings.TrimSpace(entry.PreferredTitle()); title != "" {
		return title
	}
	if title := strings.TrimSpace(entry.TitleStmt()); title != "" {
		return title
	}
	return entry.MusenalmIDString()
}

func sortGermanStrings(values []string) {
	collator := collate.New(language.German)
	slices.SortFunc(values, func(a, b string) int {
		return collator.CompareString(a, b)
	})
}

func sortBaendeRelationLinks(links []*BaendeRelationLink) {
	collator := collate.New(language.German)
	slices.SortFunc(links, func(a, b *BaendeRelationLink) int {
		return collator.CompareString(a.Label, b.Label)
	})
}
