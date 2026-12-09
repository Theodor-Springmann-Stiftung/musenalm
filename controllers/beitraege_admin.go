package controllers

import (
	"fmt"
	"html"
	"regexp"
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
)

const (
	BEITRAEGE_ADMIN_PAGE_SIZE = 240
)

var adminBeitraegeAnnotationTags = regexp.MustCompile(`<[^>]+>`)

type BeitraegeAdminPage struct {
	pagemodels.StaticPage
}

type BeitraegeAdminResult struct {
	Groups []*BeitraegeAdminGroup
}

type BeitraegeAdminGroup struct {
	Entry *dbmodels.Entry
	Rows  []*BeitraegeAdminRow
}

type BeitraegeAdminRow struct {
	Content           *dbmodels.Content
	AgentDisplays     []*ContentAgentDisplay
	AnnotationPreview string
	EditorName        string
}

func init() {
	musapp.Register(&BeitraegeAdminPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_BEITRAEGE_NAME,
			URL:      URL_BEITRAEGE_ADMIN,
			Template: TEMPLATE_BEITRAEGE_ADMIN,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	})
}

func (p *BeitraegeAdminPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	rg := router.Group(URL_BEITRAEGE_ADMIN)
	bindAdminListRoutes(rg, engine, adminListRouteSpec{
		PageTemplate:    p.Template,
		PageLayout:      p.Layout,
		ResultsTemplate: URL_BEITRAEGE_RESULTS,
		MoreTemplate:    TEMPLATE_BEITRAEGE_MORE,
		FilterTemplate:  TEMPLATE_BEITRAEGE_FILTERS,
		IncludeCountOOB: true,
		BuildData: func(e *core.RequestEvent, req *templating.Request, showAggregated, includePageMeta bool) (map[string]any, error) {
			return p.buildResultData(app, ia, e, req, showAggregated, includePageMeta)
		},
		BuildFilter: func(kind string) (*adminLazyFilterData, error) {
			return buildBeitraegeLazyFilterData(app, ia, kind)
		},
	})
	return nil
}

func (p *BeitraegeAdminPage) buildResultData(app core.App, ia pagemodels.IApp, e *core.RequestEvent, req *templating.Request, showAggregated bool, includePageMeta bool) (data map[string]any, err error) {
	data = map[string]any{}
	timer := newAdminRequestTimer(app, e, "beitraege", showAggregated)
	defer func() {
		timer.Finish(err)
	}()

	displayApp, ok := ia.(*musapp.App)
	if !ok {
		return data, fmt.Errorf("unexpected app type %T", ia)
	}

	offset := parseAdminOffsetParam(e)
	sortField := strings.ToLower(strings.TrimSpace(e.Request.URL.Query().Get("sort")))
	switch sortField {
	case "title", "year":
	default:
		sortField = "title"
	}

	search := strings.TrimSpace(e.Request.URL.Query().Get("search"))
	entryFilter := strings.TrimSpace(e.Request.URL.Query().Get("entry"))
	year := strings.TrimSpace(e.Request.URL.Query().Get("year"))
	person := strings.TrimSpace(e.Request.URL.Query().Get("person"))
	contentType := strings.TrimSpace(e.Request.URL.Query().Get("type"))
	status := strings.TrimSpace(e.Request.URL.Query().Get("status"))
	scans := strings.TrimSpace(e.Request.URL.Query().Get("scans"))
	if scans != "" && scans != "with" && scans != "without" {
		scans = ""
	}
	timer.Mark("params")

	baendeCache, err := displayApp.EnsureBaendeCache()
	if err != nil {
		return data, err
	}

	allEntries := baendeCache.Entries
	sortedEntriesMap := baendeCache.SortedEntries
	entriesMap := baendeCache.EntriesByID
	if entriesMap == nil {
		entriesMap = make(map[string]*dbmodels.Entry, len(allEntries))
		for _, entry := range allEntries {
			if entry != nil {
				entriesMap[entry.Id] = entry
			}
		}
	}

	orderedEntries := selectBeitraegeOrderedEntries(sortedEntriesMap, allEntries, sortField)
	if entryFilter != "" {
		if entry := entriesMap[entryFilter]; entry != nil {
			orderedEntries = []*dbmodels.Entry{entry}
		} else {
			orderedEntries = []*dbmodels.Entry{}
		}
	}
	timer.Mark("cache")

	yearInt, hasYearFilter := parseAdminBeitraegeYear(year)
	hasContentFilters := search != "" || person != "" || contentType != "" || status != "" || scans != ""

	var searchIDs []any
	searchWasFTS := false
	emptySearchResult := false
	if search != "" {
		idSet, wasFTS, searchErr := searchAdminContentIDs(app, search)
		if searchErr != nil {
			return data, searchErr
		}
		searchWasFTS = wasFTS
		if len(idSet) == 0 {
			emptySearchResult = true
		} else {
			searchIDs = anySliceFromStringSet(idSet)
		}
	}
	timer.Mark("matching_ids")

	totalCount := 0
	orderedEntryIDs := []string{}
	contentsCountMap := map[string]int{}

	if !hasContentFilters {
		summaryCache, summaryErr := displayApp.EnsureEntrySummaryCache()
		if summaryErr != nil {
			return data, summaryErr
		}
		orderedEntryIDs = make([]string, 0, len(orderedEntries))
		contentsCountMap = make(map[string]int, len(orderedEntries))
		for _, entry := range orderedEntries {
			if entry == nil {
				continue
			}
			if hasYearFilter && entry.Year() != yearInt {
				continue
			}
			count := summaryCache.Entries[entry.Id].ContentCount
			if count <= 0 {
				continue
			}
			contentsCountMap[entry.Id] = count
			orderedEntryIDs = append(orderedEntryIDs, entry.Id)
			totalCount += count
		}
	} else if !emptySearchResult && len(orderedEntries) > 0 {
		var restrictEntries []any
		if entryFilter != "" {
			restrictEntries = []any{entryFilter}
		}
		countsByEntry, countErr := countFilteredAdminBeitraegeByEntry(app, restrictEntries, searchIDs, person, contentType, status, scans)
		if countErr != nil {
			return data, countErr
		}
		contentsCountMap = countsByEntry
		orderedEntryIDs, totalCount = adminBeitraegeOrderedEntryIDsFromCounts(orderedEntries, contentsCountMap, yearInt, hasYearFilter)
	}
	timer.Mark("grouping")

	bounds := adminBeitraegeCountBounds(orderedEntryIDs, contentsCountMap, BEITRAEGE_ADMIN_PAGE_SIZE)
	pageCount := 0
	if len(bounds) > 1 {
		pageCount = len(bounds) - 1
	}

	pageEntryIDs := []string{}
	currentCount := 0
	nextOffset := 0
	hasMore := false
	if pageCount > 0 {
		if showAggregated {
			loadedPages := offset + 1
			if loadedPages < 1 {
				loadedPages = 1
			}
			if loadedPages > pageCount {
				loadedPages = pageCount
			}
			pageEntryIDs = orderedEntryIDs[:bounds[loadedPages]]
			currentCount = adminBeitraegeCountEntries(pageEntryIDs, contentsCountMap)
			nextOffset = loadedPages
			hasMore = loadedPages < pageCount
		} else if offset >= 0 && offset < pageCount {
			start := bounds[offset]
			end := bounds[offset+1]
			pageEntryIDs = orderedEntryIDs[start:end]
			currentCount = adminBeitraegeCountEntries(orderedEntryIDs[:end], contentsCountMap)
			nextOffset = offset + 1
			hasMore = nextOffset < pageCount
		}
	}
	timer.Mark("pagination")

	contentGroups := make(map[string][]*dbmodels.Content, len(pageEntryIDs))
	pageContents, err := loadFilteredAdminBeitraegeForEntries(app, pageEntryIDs, searchIDs, person, contentType, status, scans)
	if err != nil {
		return data, err
	}
	for _, content := range pageContents {
		if content == nil || content.Entry() == "" {
			continue
		}
		contentGroups[content.Entry()] = append(contentGroups[content.Entry()], content)
	}
	for _, entryID := range pageEntryIDs {
		if group := contentGroups[entryID]; len(group) > 1 {
			dbmodels.Sort_Contents_Numbering(group)
		}
	}
	timer.Mark("contents")

	contentRelations := map[string][]*dbmodels.RContentsAgents{}
	if len(pageContents) > 0 {
		rels, relErr := dbmodels.RContentsAgents_Contents(app, dbmodels.Ids(pageContents))
		if relErr != nil {
			return data, relErr
		}
		for _, rel := range rels {
			if rel == nil || rel.Content() == "" {
				continue
			}
			contentRelations[rel.Content()] = append(contentRelations[rel.Content()], rel)
		}
	}

	pageDisplays := buildContentAgentDisplays(pageContents, contentRelations, displayApp)
	groups := make([]*BeitraegeAdminGroup, 0, len(pageEntryIDs))
	for _, entryID := range pageEntryIDs {
		entry := entriesMap[entryID]
		if entry == nil {
			continue
		}

		rows := make([]*BeitraegeAdminRow, 0, len(contentGroups[entryID]))
		for _, content := range contentGroups[entryID] {
			if content == nil {
				continue
			}
			rows = append(rows, &BeitraegeAdminRow{
				Content:           content,
				AgentDisplays:     pageDisplays[content.Id],
				AnnotationPreview: adminBeitraegeAnnotationPreview(content.Annotation()),
			})
		}

		if len(rows) == 0 {
			continue
		}

		groups = append(groups, &BeitraegeAdminGroup{
			Entry: entry,
			Rows:  rows,
		})
	}
	timer.Mark("page_groups")

	data["result"] = &BeitraegeAdminResult{Groups: groups}
	data["search"] = search
	data["search_fts"] = searchWasFTS
	data["entry"] = entryFilter
	data["year"] = year
	data["person"] = person
	data["type"] = contentType
	data["status"] = status
	data["scans"] = scans
	data["sort_field"] = sortField
	data["offset"] = offset
	data["next_offset"] = nextOffset
	data["has_more"] = hasMore
	data["total_count"] = totalCount
	data["current_count"] = currentCount
	data["total_groups"] = len(orderedEntryIDs)
	data["csrf_token"] = req.Session().Token

	if includePageMeta {
		data["selected_filter_labels"] = buildBeitraegeSelectedFilterLabelsCached(displayApp, entriesMap, entryFilter, year, person, contentType, status, scans)
		data["filter_types"] = dbmodels.MUSENALM_TYPE_VALUES
		data["filter_statuses"] = adminBeitraegeStatuses
		data["filter_status_labels"] = adminBeitraegeStatusLabels
	}
	timer.Mark("result")

	return data, nil
}

var (
	adminBeitraegeStatuses     = []string{"Unknown", "ToDo", "Review", "Edited"}
	adminBeitraegeStatusLabels = map[string]string{
		"Unknown": "Unbekannt",
		"ToDo":    "Zu erledigen",
		"Review":  "Überprüfen",
		"Edited":  "Erfasst",
	}
)

func buildAdminBeitraegeContentPredicates(person, contentType, status, scans string) []dbx.Expression {
	preds := make([]dbx.Expression, 0, 4)
	if person != "" {
		relTable := dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE)
		preds = append(preds, dbx.NewExp(
			"EXISTS (SELECT 1 FROM "+relTable+" r WHERE r."+dbmodels.CONTENTS_TABLE+" = "+dbmodels.CONTENTS_TABLE+"."+dbmodels.ID_FIELD+" AND r."+dbmodels.AGENTS_TABLE+" = {:person})",
			dbx.Params{"person": person},
		))
	}
	if contentType != "" {
		preds = append(preds, dbx.NewExp(
			"("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+" = {:ctype} OR (json_valid("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") = 1 AND EXISTS (SELECT 1 FROM json_each("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") WHERE value = {:ctype})))",
			dbx.Params{"ctype": contentType},
		))
	}
	if status != "" {
		preds = append(preds, dbx.HashExp{dbmodels.EDITSTATE_FIELD: status})
	}
	switch scans {
	case "with":
		preds = append(preds, dbx.NewExp(
			"json_valid("+dbmodels.SCAN_FIELD+") = 1 AND json_array_length("+dbmodels.SCAN_FIELD+") > 0",
		))
	case "without":
		preds = append(preds, dbx.NewExp(
			"("+dbmodels.SCAN_FIELD+" = '' OR "+dbmodels.SCAN_FIELD+" = '[]' OR (json_valid("+dbmodels.SCAN_FIELD+") = 1 AND json_array_length("+dbmodels.SCAN_FIELD+") = 0))",
		))
	}
	return preds
}

func countFilteredAdminBeitraegeByEntry(app core.App, entryIDs []any, searchIDs []any, person, contentType, status, scans string) (map[string]int, error) {
	counts := map[string]int{}
	basePreds := buildAdminBeitraegeContentPredicates(person, contentType, status, scans)

	runBatch := func(idChunk []any) error {
		q := app.DB().
			Select(dbmodels.ENTRIES_TABLE+" AS entry_id", "COUNT(*) AS count").
			From(dbmodels.CONTENTS_TABLE)
		if len(entryIDs) > 0 {
			q = q.AndWhere(dbx.In(dbmodels.ENTRIES_TABLE, entryIDs...))
		}
		if len(idChunk) > 0 {
			q = q.AndWhere(dbx.In(dbmodels.ID_FIELD, idChunk...))
		}
		for _, pred := range basePreds {
			q = q.AndWhere(pred)
		}
		rows := []struct {
			EntryID string `db:"entry_id"`
			Count   int    `db:"count"`
		}{}
		if err := q.GroupBy(dbmodels.ENTRIES_TABLE).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			if row.EntryID != "" {
				counts[row.EntryID] += row.Count
			}
		}
		return nil
	}

	if len(searchIDs) == 0 {
		if err := runBatch(nil); err != nil {
			return nil, err
		}
		return counts, nil
	}

	const chunkSize = 500
	for start := 0; start < len(searchIDs); start += chunkSize {
		end := min(start+chunkSize, len(searchIDs))
		if err := runBatch(searchIDs[start:end]); err != nil {
			return nil, err
		}
	}
	return counts, nil
}

func loadFilteredAdminBeitraegeForEntries(app core.App, entryIDs []string, searchIDs []any, person, contentType, status, scans string) ([]*dbmodels.Content, error) {
	if len(entryIDs) == 0 {
		return []*dbmodels.Content{}, nil
	}
	entryAny := make([]any, 0, len(entryIDs))
	for _, eid := range entryIDs {
		if eid != "" {
			entryAny = append(entryAny, eid)
		}
	}
	if len(entryAny) == 0 {
		return []*dbmodels.Content{}, nil
	}

	basePreds := buildAdminBeitraegeContentPredicates(person, contentType, status, scans)
	loadBatch := func(idChunk []any) ([]*dbmodels.Content, error) {
		q := app.RecordQuery(dbmodels.CONTENTS_TABLE).
			Where(dbx.In(dbmodels.ENTRIES_TABLE, entryAny...))
		if len(idChunk) > 0 {
			q = q.AndWhere(dbx.In(dbmodels.ID_FIELD, idChunk...))
		}
		for _, pred := range basePreds {
			q = q.AndWhere(pred)
		}
		rows := []*dbmodels.Content{}
		if err := q.All(&rows); err != nil {
			return nil, err
		}
		return rows, nil
	}

	if len(searchIDs) == 0 {
		return loadBatch(nil)
	}

	all := []*dbmodels.Content{}
	const chunkSize = 500
	for start := 0; start < len(searchIDs); start += chunkSize {
		end := min(start+chunkSize, len(searchIDs))
		rows, err := loadBatch(searchIDs[start:end])
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	return all, nil
}

func buildBeitraegeSelectedFilterLabelsCached(displayApp *musapp.App, entriesMap map[string]*dbmodels.Entry, entryFilter, year, person, contentType, status, scans string) map[string]string {
	labels := map[string]string{
		"entry":  "",
		"year":   "",
		"person": "",
		"type":   contentType,
		"status": "",
		"scans":  "",
	}

	if entryFilter != "" {
		if entry := entriesMap[entryFilter]; entry != nil {
			if title := strings.TrimSpace(entry.PreferredTitle()); title != "" {
				labels["entry"] = title
			} else {
				labels["entry"] = fmt.Sprintf("Band %d", entry.MusenalmID())
			}
		} else {
			labels["entry"] = entryFilter
		}
	}
	if year != "" {
		if year == "0" {
			labels["year"] = "ohne Jahr"
		} else {
			labels["year"] = year
		}
	}
	if person != "" && displayApp != nil {
		if d := displayApp.GetAgentDisplay(person); d != nil && strings.TrimSpace(d.Name) != "" {
			labels["person"] = d.Name
		} else {
			labels["person"] = person
		}
	}
	if status != "" {
		labels["status"] = adminBeitraegeStatusLabel(status)
	}
	if scans != "" {
		switch scans {
		case "with":
			labels["scans"] = "Mit Scans"
		case "without":
			labels["scans"] = "Ohne Scans"
		default:
			labels["scans"] = scans
		}
	}
	return labels
}

func parseAdminBeitraegeYear(year string) (int, bool) {
	trimmed := strings.TrimSpace(year)
	if trimmed == "" {
		return 0, false
	}
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false
	}
	return value, true
}

func adminBeitraegeOrderedEntryIDsFromCounts(entries []*dbmodels.Entry, counts map[string]int, year int, hasYear bool) ([]string, int) {
	orderedEntryIDs := make([]string, 0, len(entries))
	totalCount := 0
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if hasYear && entry.Year() != year {
			continue
		}
		count := counts[entry.Id]
		if count <= 0 {
			continue
		}
		orderedEntryIDs = append(orderedEntryIDs, entry.Id)
		totalCount += count
	}
	return orderedEntryIDs, totalCount
}

func selectBeitraegeOrderedEntries(sortedEntries map[string][]*dbmodels.Entry, allEntries []*dbmodels.Entry, sortField string) []*dbmodels.Entry {
	switch sortField {
	case "year":
		if sortedEntries != nil {
			if entries, ok := sortedEntries["year"]; ok && entries != nil {
				return entries
			}
		}
		fallback := make([]*dbmodels.Entry, len(allEntries))
		copy(fallback, allEntries)
		dbmodels.Sort_Entries_Year_Title(fallback)
		return fallback
	default:
		if sortedEntries != nil {
			if entries, ok := sortedEntries["title"]; ok && entries != nil {
				return entries
			}
		}
		fallback := make([]*dbmodels.Entry, len(allEntries))
		copy(fallback, allEntries)
		dbmodels.Sort_Entries_Title_Year(fallback)
		return fallback
	}
}

func filterEntriesWithContents(entries []*dbmodels.Entry, summaryCache *musapp.EntrySummaryCache) []*dbmodels.Entry {
	if len(entries) == 0 || summaryCache == nil {
		return entries
	}

	filtered := make([]*dbmodels.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		if summaryCache.Entries[entry.Id].ContentCount > 0 {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func buildBeitraegeLazyFilterData(app core.App, ia pagemodels.IApp, kind string) (*adminLazyFilterData, error) {
	displayApp, ok := ia.(*musapp.App)
	if !ok {
		return nil, fmt.Errorf("unexpected app type %T", ia)
	}

	switch kind {
	case "entry":
		cache, err := displayApp.EnsureBaendeCache()
		if err != nil {
			return nil, err
		}
		summaryCache, err := displayApp.EnsureEntrySummaryCache()
		if err != nil {
			return nil, err
		}
		options := buildBeitraegeEntryOptions(filterEntriesWithContents(selectBaendeSortedEntries(cache.SortedEntries, "title"), summaryCache))
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Almanach",
			Placeholder: "Almanache filtern...",
			SpinnerID:   "beitraege-entry-spinner",
			Options:     options,
		}, nil
	case "person":
		agentCache, err := displayApp.EnsureContentAgentOrderCache()
		if err != nil {
			return nil, err
		}
		agentOptions, _, err := buildBaendeAgentOptions(app, displayApp, agentCache.IDs)
		if err != nil {
			return nil, err
		}
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Person",
			Placeholder: "Personen filtern...",
			SpinnerID:   "beitraege-person-spinner",
			Options:     agentOptions,
		}, nil
	case "year":
		return buildAdminYearLazyFilter(displayApp, "beitraege-year-spinner")
	case "type":
		options := make([]adminLazyFilterOption, 0, len(dbmodels.MUSENALM_TYPE_VALUES))
		for _, typ := range dbmodels.MUSENALM_TYPE_VALUES {
			options = append(options, adminLazyFilterOption{Value: typ, Label: typ})
		}
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Typ",
			Placeholder: "Typen filtern...",
			SpinnerID:   "beitraege-type-spinner",
			Options:     options,
		}, nil
	case "status":
		options := make([]adminLazyFilterOption, 0, len(adminBeitraegeStatuses))
		for _, status := range adminBeitraegeStatuses {
			options = append(options, adminLazyFilterOption{Value: status, Label: adminBeitraegeStatusLabels[status]})
		}
		return &adminLazyFilterData{
			Kind:        kind,
			Title:       "Status",
			Placeholder: "Status filtern...",
			SpinnerID:   "beitraege-status-spinner",
			Options:     options,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported beitraege filter kind %q", kind)
	}
}

func buildBeitraegeEntryOptions(entries []*dbmodels.Entry) []adminLazyFilterOption {
	options := make([]adminLazyFilterOption, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		label := strings.TrimSpace(entry.PreferredTitle())
		if label == "" {
			label = fmt.Sprintf("Band %d", entry.MusenalmID())
		}
		options = append(options, adminLazyFilterOption{
			Value: entry.Id,
			Label: label,
			Meta:  fmt.Sprintf("Alm %d", entry.MusenalmID()),
		})
	}
	return options
}

func searchAdminContentIDs(app core.App, search string) (map[string]struct{}, bool, error) {
	result := map[string]struct{}{}
	query := strings.TrimSpace(search)
	if query == "" {
		return nil, false, nil
	}

	fields := []string{
		dbmodels.TITLE_STMT_FIELD,
		dbmodels.SUBTITLE_STMT_FIELD,
		dbmodels.VARIANT_TITLE_FIELD,
		dbmodels.PARALLEL_TITLE_FIELD,
		dbmodels.RESPONSIBILITY_STMT_FIELD,
		dbmodels.AGENTS_TABLE,
		dbmodels.ANNOTATION_FIELD,
		dbmodels.YEAR_FIELD,
		dbmodels.ENTRIES_TABLE,
		dbmodels.INCIPIT_STMT_FIELD,
		dbmodels.MUSENALM_INHALTE_TYPE_FIELD,
	}
	requests := dbmodels.IntoQueryRequests(fields, dbmodels.NormalizeQuery(query))
	hits, err := dbmodels.FTS5Search(app, dbmodels.CONTENTS_TABLE, requests...)
	if err != nil {
		return nil, false, err
	}
	for _, hit := range hits {
		if hit == nil || hit.ID == "" {
			continue
		}
		result[hit.ID] = struct{}{}
	}

	if musenalmID, convErr := strconv.Atoi(query); convErr == nil && musenalmID > 0 {
		rows := []struct {
			ID string `db:"id"`
		}{}
		if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
			Select(dbmodels.ID_FIELD).
			Where(dbx.HashExp{dbmodels.MUSENALMID_FIELD: musenalmID}).
			All(&rows); err != nil {
			return nil, false, err
		}
		for _, row := range rows {
			if row.ID != "" {
				result[row.ID] = struct{}{}
			}
		}
	}

	return result, len(hits) > 0, nil
}

func adminBeitraegeStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case "Unknown":
		return "Unbekannt"
	case "ToDo":
		return "Zu erledigen"
	case "Review":
		return "Überprüfen"
	case "Seen":
		return "Gesichtet"
	case "Edited":
		return "Erfasst"
	default:
		return strings.TrimSpace(status)
	}
}

func adminBeitraegeCountBounds(hits []string, counts map[string]int, pageSize int) []int {
	if len(hits) == 0 {
		return []int{0}
	}

	bounds := []int{0}
	currentCount := 0
	for i, hit := range hits {
		groupSize := counts[hit]
		if groupSize <= 0 {
			continue
		}
		if currentCount > 0 && currentCount+groupSize > pageSize {
			bounds = append(bounds, i)
			currentCount = 0
		}
		currentCount += groupSize
		if groupSize >= pageSize {
			if bounds[len(bounds)-1] != i+1 {
				bounds = append(bounds, i+1)
			}
			currentCount = 0
		}
	}
	if bounds[len(bounds)-1] != len(hits) {
		bounds = append(bounds, len(hits))
	}
	return bounds
}

func adminBeitraegeCountEntries(hits []string, counts map[string]int) int {
	count := 0
	for _, hit := range hits {
		count += counts[hit]
	}
	return count
}

func adminBeitraegeAnnotationPreview(annotation string) string {
	trimmed := strings.TrimSpace(annotation)
	if trimmed == "" {
		return ""
	}

	plain := adminBeitraegeAnnotationTags.ReplaceAllString(trimmed, " ")
	plain = html.UnescapeString(plain)
	plain = strings.Join(strings.Fields(plain), " ")
	if plain == "" {
		return ""
	}

	const maxRunes = 180
	if utf8.RuneCountInString(plain) <= maxRunes {
		return plain
	}

	runes := []rune(plain)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}
