package controllers

import (
	"encoding/json"
	"fmt"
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

func (p *BaendePage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	rg := router.Group(URL_BAENDE)
	bindAdminListRoutes(rg, engine, adminListRouteSpec{
		PageTemplate:    p.Template,
		PageLayout:      p.Layout,
		ResultsTemplate: URL_BAENDE_RESULTS,
		MoreTemplate:    TEMPLATE_BAENDE_MORE,
		FilterTemplate:  TEMPLATE_BAENDE_FILTERS,
		BuildData: func(e *core.RequestEvent, req *templating.Request, showAggregated, includePageMeta bool) (map[string]any, error) {
			return p.buildResultData(app, ia, e, req, showAggregated, includePageMeta)
		},
		BuildFilter: func(kind string) (*adminLazyFilterData, error) {
			return buildBaendeLazyFilterData(ia, kind)
		},
	})
	rg.GET("delete-info/{id}", p.handleDeleteInfo(engine, app))
	return nil
}

func (p *BaendePage) handleDeleteInfo(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		if _, redir := requireAdminUserRedirect(e, false); redir != nil {
			return redir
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

	offset := parseAdminOffsetParam(e)

	// Get filters from query params
	search := strings.TrimSpace(e.Request.URL.Query().Get("search"))
	letter := parseAdminLetterParam(e)
	status := strings.TrimSpace(e.Request.URL.Query().Get("status"))
	person := strings.TrimSpace(e.Request.URL.Query().Get("person"))
	user := strings.TrimSpace(e.Request.URL.Query().Get("user"))
	yearStr := strings.TrimSpace(e.Request.URL.Query().Get("year"))
	place := strings.TrimSpace(e.Request.URL.Query().Get("place"))
	series := strings.TrimSpace(e.Request.URL.Query().Get("series"))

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
		normLetter := normalizeAdminLetter(letter)
		filteredEntries = filterEntries(filteredEntries, func(e *dbmodels.Entry) bool {
			return normalizedAdminInitial(e.PreferredTitle()) == normLetter
		})
	}
	if status != "" {
		filteredEntries = filterEntries(filteredEntries, func(e *dbmodels.Entry) bool {
			return e.EditState() == status
		})
	}
	if person != "" {
		filteredEntries, err = filterEntriesByAgent(app, filteredEntries, person)
		if err != nil {
			return data, err
		}
	}
	if user != "" {
		filteredEntries = filterEntries(filteredEntries, func(e *dbmodels.Entry) bool {
			return e.Editor() == user
		})
	}
	if yearStr != "" {
		if yearVal, err := strconv.Atoi(yearStr); err != nil {
			filteredEntries = []*dbmodels.Entry{}
		} else {
			filteredEntries = filterEntries(filteredEntries, func(e *dbmodels.Entry) bool {
				return e.Year() == yearVal
			})
		}
	}
	if place != "" {
		filteredEntries = filterEntries(filteredEntries, func(e *dbmodels.Entry) bool {
			return slices.Contains(e.Places(), place)
		})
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

func entryIDsFromRelations[T interface {
	comparable
	Entry() string
}](rels []T) map[string]struct{} {
	var zero T
	ids := make(map[string]struct{}, len(rels))
	for _, rel := range rels {
		if rel != zero && rel.Entry() != "" {
			ids[rel.Entry()] = struct{}{}
		}
	}
	return ids
}

func buildBaendeAgentOptions(app core.App, displayApp *musapp.App, agentIDs []string) ([]adminLazyFilterOption, map[string]string, error) {
	options := make([]adminLazyFilterOption, 0, len(agentIDs))
	labels := make(map[string]string, len(agentIDs))
	if len(agentIDs) == 0 {
		return options, labels, nil
	}

	for _, agentID := range agentIDs {
		display := displayApp.GetAgentDisplay(agentID)
		label := agentID
		option := adminLazyFilterOption{Value: agentID, Label: label}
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

func buildDisplayFilterOptions(ids []string, nameOf func(string) string) ([]adminLazyFilterOption, map[string]string) {
	options := make([]adminLazyFilterOption, 0, len(ids))
	labels := make(map[string]string, len(ids))
	for _, id := range ids {
		label := id
		if name := strings.TrimSpace(nameOf(id)); name != "" {
			label = name
		}
		labels[id] = label
		options = append(options, adminLazyFilterOption{Value: id, Label: label})
	}
	return options, labels
}

func buildBaendePlaceOptions(displayApp *musapp.App, placeIDs []string) ([]adminLazyFilterOption, map[string]string) {
	return buildDisplayFilterOptions(placeIDs, func(id string) string {
		if d := displayApp.GetPlaceDisplay(id); d != nil {
			return d.Name
		}
		return ""
	})
}

func buildBaendeSeriesOptions(displayApp *musapp.App, seriesIDs []string) ([]adminLazyFilterOption, map[string]string) {
	return buildDisplayFilterOptions(seriesIDs, func(id string) string {
		if d := displayApp.GetSeriesDisplay(id); d != nil {
			return d.Name
		}
		return ""
	})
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

func buildBaendeLazyFilterData(ma pagemodels.IApp, kind string) (*adminLazyFilterData, error) {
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
		return &adminLazyFilterData{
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
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Benutzer",
			Placeholder: "Benutzer filtern...",
			SpinnerID:   "baende-user-spinner",
			Options:     buildUserFilters(cache.Users),
		}, nil
	case "year":
		return buildAdminYearLazyFilter(displayApp, "baende-year-spinner")
	case "place":
		placeCache, err := displayApp.EnsurePlaceOrderCache()
		if err != nil {
			return nil, err
		}
		options, _ := buildBaendePlaceOptions(displayApp, placeCache.IDs)
		return &adminLazyFilterData{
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
		return &adminLazyFilterData{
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

func filterEntries(entries []*dbmodels.Entry, keep func(*dbmodels.Entry) bool) []*dbmodels.Entry {
	results := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry != nil && keep(entry) {
			results = append(results, entry)
		}
	}
	return results
}

func filterEntriesByIDSet(entries []*dbmodels.Entry, ids map[string]struct{}) []*dbmodels.Entry {
	if len(ids) == 0 {
		return []*dbmodels.Entry{}
	}
	return filterEntries(entries, func(e *dbmodels.Entry) bool {
		_, ok := ids[e.Id]
		return ok
	})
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

func filterEntriesByAgent(app core.App, entries []*dbmodels.Entry, agentID string) ([]*dbmodels.Entry, error) {
	if agentID == "" {
		return entries, nil
	}
	rels, err := dbmodels.REntriesAgents_Agent(app, agentID)
	if err != nil {
		return nil, err
	}
	return filterEntriesByIDSet(entries, entryIDsFromRelations(rels)), nil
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
	for id := range entryIDsFromRelations(rels) {
		matchIDs[id] = struct{}{}
	}
	return filterEntriesByIDSet(entries, matchIDs), nil
}

func buildStatusFilterList(allowed []string, labels map[string]string) []map[string]string {
	filters := make([]map[string]string, 0, len(allowed))
	for _, val := range allowed {
		label := val
		if mapped, ok := labels[val]; ok {
			label = mapped
		}
		filters = append(filters, map[string]string{"value": val, "label": label})
	}
	return filters
}

func buildStatusFilters() []map[string]string {
	return buildStatusFilterList([]string{"Unknown", "ToDo", "Review", "Seen", "Edited"}, buildStatusLabelMap())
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
	return buildStatusFilterList([]string{"Unknown", "ToDo", "Review", "Edited"}, buildNonEntryStatusLabelMap())
}

func buildNonEntryStatusLabelMap() map[string]string {
	return map[string]string{
		"Unknown": "Unbekannt",
		"ToDo":    "Zu erledigen",
		"Review":  "Überprüfen",
		"Edited":  "Erfasst",
	}
}

func buildUserFilters(usersMap map[string]*dbmodels.User) []adminLazyFilterOption {
	users := make([]*dbmodels.User, 0, len(usersMap))
	for _, user := range usersMap {
		users = append(users, user)
	}
	dbmodels.Sort_Users_Name(users)
	options := make([]adminLazyFilterOption, 0, len(users))
	for _, user := range users {
		if user == nil {
			continue
		}
		options = append(options, adminLazyFilterOption{
			Value: user.Id,
			Label: user.Name(),
		})
	}
	return options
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

func buildBaendeLabelsDisplayMap(entries []*dbmodels.Entry, collect func(*dbmodels.Entry, func(id, name string))) map[string][]string {
	labelsByEntry := make(map[string][]string, len(entries))
	collator := collate.New(language.German)
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		var labels []string
		seen := map[string]struct{}{}
		collect(entry, func(id, name string) {
			if strings.TrimSpace(name) == "" {
				return
			}
			if _, ok := seen[id]; ok {
				return
			}
			seen[id] = struct{}{}
			labels = append(labels, name)
		})
		if len(labels) > 1 {
			slices.SortFunc(labels, collator.CompareString)
		}
		labelsByEntry[entry.Id] = labels
	}
	return labelsByEntry
}

func buildBaendePlaceLabelsDisplayMap(entries []*dbmodels.Entry, displayApp *musapp.App) map[string][]string {
	return buildBaendeLabelsDisplayMap(entries, func(entry *dbmodels.Entry, add func(id, name string)) {
		for _, placeID := range entry.Places() {
			if placeID != "" {
				if d := displayApp.GetPlaceDisplay(placeID); d != nil {
					add(d.ID, d.Name)
				}
			}
		}
	})
}

func buildBaendeAgentLabelsDisplayMap(entries []*dbmodels.Entry, entryAgentsMap map[string][]*dbmodels.REntriesAgents, displayApp *musapp.App) map[string][]string {
	return buildBaendeLabelsDisplayMap(entries, func(entry *dbmodels.Entry, add func(id, name string)) {
		for _, rel := range entryAgentsMap[entry.Id] {
			if rel != nil {
				if d := displayApp.GetAgentDisplay(rel.Agent()); d != nil {
					add(d.ID, d.Name)
				}
			}
		}
	})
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
