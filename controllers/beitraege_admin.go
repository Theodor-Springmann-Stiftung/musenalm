package controllers

import (
	"fmt"
	"html"
	"net/url"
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

type beitraegeFilterData struct {
	Entries      []beitraegeLazyFilterOption
	EntryLabels  map[string]string
	Agents       []beitraegeLazyFilterOption
	AgentLabels  map[string]string
	Years        []int
	YearLabels   map[string]string
	Types        []string
	TypeLabels   map[string]string
	Statuses     []string
	StatusLabels map[string]string
	ScansLabels  map[string]string
}

type beitraegeLazyFilterOption struct {
	Value       string
	Label       string
	Meta        string
	MetaIsBadge bool
}

type beitraegeLazyFilterData struct {
	Kind        string
	Title       string
	Placeholder string
	SpinnerID   string
	Options     []beitraegeLazyFilterOption
}

func init() {
	bp := &BeitraegeAdminPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_BEITRAEGE_NAME,
			URL:      URL_BEITRAEGE_ADMIN,
			Template: TEMPLATE_BEITRAEGE_ADMIN,
			Layout:   pagemodels.LAYOUT_LOGIN_PAGES,
		},
	}
	musapp.Register(bp)
}

func (p *BeitraegeAdminPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	rg := router.Group(URL_BEITRAEGE_ADMIN)
	rg.GET("", p.handlePage(engine, app, ia))
	rg.GET("results/", p.handleResults(engine, app, ia))
	rg.GET("more/", p.handleMore(engine, app, ia))
	rg.GET("filters/{kind}/", p.handleFilterOptions(engine, app, ia))
	return nil
}

func (p *BeitraegeAdminPage) handlePage(engine *templating.Engine, app core.App, ia pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, ia, e, req, true, true)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		data["include_count_oob"] = false
		return engine.Response200(e, p.Template, data, adminPageLayout(e, p.Layout))
	}
}

func (p *BeitraegeAdminPage) handleResults(engine *templating.Engine, app core.App, ia pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, ia, e, req, true, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		data["include_count_oob"] = true
		return engine.Response200(e, URL_BEITRAEGE_RESULTS, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *BeitraegeAdminPage) handleMore(engine *templating.Engine, app core.App, ia pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			redirectTo := url.QueryEscape(req.FullURL())
			return e.Redirect(303, URL_LOGIN+"?redirectTo="+redirectTo)
		}

		data, err := p.buildResultData(app, ia, e, req, false, false)
		if err != nil {
			return engine.Response404(e, err, data)
		}
		data["include_count_oob"] = false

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

		return engine.Response200(e, TEMPLATE_BEITRAEGE_MORE, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

func (p *BeitraegeAdminPage) handleFilterOptions(engine *templating.Engine, app core.App, ia pagemodels.IApp) HandleFunc {
	return func(e *core.RequestEvent) error {
		req := templating.NewRequest(e)
		if req.User() == nil {
			return e.Redirect(303, URL_LOGIN)
		}

		data, err := buildBeitraegeLazyFilterData(app, ia, e.Request.PathValue("kind"))
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		return engine.Response200(e, TEMPLATE_BEITRAEGE_FILTERS, map[string]any{
			"Kind":        data.Kind,
			"Title":       data.Title,
			"Placeholder": data.Placeholder,
			"SpinnerID":   data.SpinnerID,
			"Options":     data.Options,
		}, pagemodels.LAYOUT_FRAGMENT)
	}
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

	offset := 0
	if offsetStr := strings.TrimSpace(e.Request.URL.Query().Get("offset")); offsetStr != "" {
		if value, convErr := strconv.Atoi(offsetStr); convErr == nil && value >= 0 {
			offset = value
		}
	}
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

func loadAdminBeitraegeContents(app core.App, contentIDs map[string]struct{}) ([]*dbmodels.Content, error) {
	switch {
	case contentIDs != nil && len(contentIDs) == 0:
		return []*dbmodels.Content{}, nil
	case contentIDs != nil:
		return dbmodels.Contents_IDs(app, anySliceFromStringSet(contentIDs))
	default:
		contents := []*dbmodels.Content{}
		if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).All(&contents); err != nil {
			return nil, err
		}
		return contents, nil
	}
}

func loadAdminBeitraegeContentsForEntries(app core.App, entryIDs []string) ([]*dbmodels.Content, error) {
	if len(entryIDs) == 0 {
		return []*dbmodels.Content{}, nil
	}

	contents := []*dbmodels.Content{}
	ids := make([]any, 0, len(entryIDs))
	for _, entryID := range entryIDs {
		if entryID != "" {
			ids = append(ids, entryID)
		}
	}
	if len(ids) == 0 {
		return []*dbmodels.Content{}, nil
	}

	if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
		Where(dbx.HashExp{dbmodels.ENTRIES_TABLE: ids}).
		All(&contents); err != nil {
		return nil, err
	}
	return contents, nil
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

func loadBeitraegeFilterData(app core.App, ia pagemodels.IApp) (*beitraegeFilterData, error) {
	cacheInterface, err := ia.GetBaendeCache()
	if err != nil {
		return nil, err
	}

	displayApp, ok := ia.(*musapp.App)
	if !ok {
		return nil, fmt.Errorf("unexpected app type %T", ia)
	}
	summaryCache, err := displayApp.EnsureEntrySummaryCache()
	if err != nil {
		return nil, err
	}
	agentCache, err := displayApp.EnsureContentAgentOrderCache()
	if err != nil {
		return nil, err
	}

	allEntries, ok := cacheInterface.GetEntries().([]*dbmodels.Entry)
	if !ok {
		return nil, fmt.Errorf("failed to get entries from cache")
	}
	sortedEntriesMap, ok := cacheInterface.GetSortedEntries().(map[string][]*dbmodels.Entry)
	if !ok {
		return nil, fmt.Errorf("failed to get sorted entries from cache")
	}
	agentOptions, agentLabels, err := buildBaendeAgentOptions(app, displayApp, agentCache.IDs)
	if err != nil {
		return nil, err
	}

	types := append([]string(nil), dbmodels.MUSENALM_TYPE_VALUES...)

	typeLabels := make(map[string]string, len(types))
	for _, typ := range types {
		typeLabels[typ] = typ
	}

	data := &beitraegeFilterData{
		Entries:     buildBeitraegeEntryOptions(filterEntriesWithContents(selectBaendeSortedEntries(sortedEntriesMap, "title"), summaryCache)),
		EntryLabels: buildBeitraegeEntryLabelMap(allEntries),
		Agents:      toBeitraegeFilterOptions(agentOptions),
		AgentLabels: agentLabels,
		Years:       buildYearFilters(allEntries),
		YearLabels:  buildYearLabelMap(allEntries),
		Types:       types,
		TypeLabels:  typeLabels,
		Statuses:    []string{"Unknown", "ToDo", "Review", "Edited"},
		StatusLabels: map[string]string{
			"Unknown": "Unbekannt",
			"ToDo":    "Zu erledigen",
			"Review":  "Überprüfen",
			"Edited":  "Erfasst",
		},
		ScansLabels: map[string]string{"with": "Mit Scans", "without": "Ohne Scans"},
	}

	return data, nil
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

func buildBeitraegeLazyFilterData(app core.App, ia pagemodels.IApp, kind string) (*beitraegeLazyFilterData, error) {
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
		return &beitraegeLazyFilterData{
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
		return &beitraegeLazyFilterData{
			Kind:        kind,
			Title:       "Person",
			Placeholder: "Personen filtern...",
			SpinnerID:   "beitraege-person-spinner",
			Options:     toBeitraegeFilterOptions(agentOptions),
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
		options := make([]beitraegeLazyFilterOption, 0, len(years))
		for _, year := range years {
			label := strconv.Itoa(year)
			if year == 0 {
				label = "ohne Jahr"
			}
			options = append(options, beitraegeLazyFilterOption{
				Value: strconv.Itoa(year),
				Label: label,
			})
		}
		return &beitraegeLazyFilterData{
			Kind:        kind,
			Title:       "Jahr",
			Placeholder: "Jahre filtern...",
			SpinnerID:   "beitraege-year-spinner",
			Options:     options,
		}, nil
	case "type":
		options := make([]beitraegeLazyFilterOption, 0, len(dbmodels.MUSENALM_TYPE_VALUES))
		for _, typ := range dbmodels.MUSENALM_TYPE_VALUES {
			options = append(options, beitraegeLazyFilterOption{
				Value: typ,
				Label: typ,
			})
		}
		return &beitraegeLazyFilterData{
			Kind:        kind,
			Title:       "Typ",
			Placeholder: "Typen filtern...",
			SpinnerID:   "beitraege-type-spinner",
			Options:     options,
		}, nil
	case "status":
		options := make([]beitraegeLazyFilterOption, 0, len(adminBeitraegeStatuses))
		for _, status := range adminBeitraegeStatuses {
			options = append(options, beitraegeLazyFilterOption{
				Value: status,
				Label: adminBeitraegeStatusLabels[status],
			})
		}
		return &beitraegeLazyFilterData{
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

func mapByAgentID(agents []*dbmodels.Agent) map[string]*dbmodels.Agent {
	result := make(map[string]*dbmodels.Agent, len(agents))
	for _, agent := range agents {
		if agent != nil {
			result[agent.Id] = agent
		}
	}
	return result
}

func buildBeitraegeEntryOptions(entries []*dbmodels.Entry) []beitraegeLazyFilterOption {
	options := make([]beitraegeLazyFilterOption, 0, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		label := strings.TrimSpace(entry.PreferredTitle())
		if label == "" {
			label = fmt.Sprintf("Band %d", entry.MusenalmID())
		}
		options = append(options, beitraegeLazyFilterOption{
			Value: entry.Id,
			Label: label,
			Meta:  fmt.Sprintf("Alm %d", entry.MusenalmID()),
		})
	}
	return options
}

func toBeitraegeFilterOptions(options []baendeLazyFilterOption) []beitraegeLazyFilterOption {
	converted := make([]beitraegeLazyFilterOption, 0, len(options))
	for _, option := range options {
		converted = append(converted, beitraegeLazyFilterOption{
			Value:       option.Value,
			Label:       option.Label,
			Meta:        option.Meta,
			MetaIsBadge: option.MetaIsBadge,
		})
	}
	return converted
}

func buildBeitraegeEntryLabelMap(entries []*dbmodels.Entry) map[string]string {
	result := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry == nil {
			continue
		}
		label := strings.TrimSpace(entry.PreferredTitle())
		if label == "" {
			label = fmt.Sprintf("Band %d", entry.MusenalmID())
		}
		result[entry.Id] = label
	}
	return result
}

func buildBeitraegeSelectedFilterLabels(app core.App, entryFilter, year, person, contentType, status, scans string) map[string]string {
	labels := map[string]string{
		"entry":  "",
		"year":   "",
		"person": "",
		"type":   "",
		"status": "",
		"scans":  "",
	}

	if entryFilter != "" {
		if entry, err := dbmodels.Entries_ID(app, entryFilter); err == nil && entry != nil {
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
	if person != "" {
		if agent, err := dbmodels.Agents_ID(app, person); err == nil && agent != nil {
			labels["person"] = agent.Name()
		} else {
			labels["person"] = person
		}
	}
	if contentType != "" {
		labels["type"] = contentType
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

func adminBeitraegeMatchingContentIDs(app core.App, search, person, contentType, status string) (map[string]struct{}, bool, error) {
	allowedIDs := []map[string]struct{}{}
	searchWasFTS := false

	if search != "" {
		searchIDs, wasFTS, err := searchAdminContentIDs(app, search)
		if err != nil {
			return nil, false, err
		}
		allowedIDs = append(allowedIDs, searchIDs)
		searchWasFTS = wasFTS
	}

	if person != "" {
		rels, err := dbmodels.RContentsAgents_Agent(app, person)
		if err != nil {
			return nil, false, err
		}
		personIDs := make(map[string]struct{}, len(rels))
		for _, rel := range rels {
			if rel == nil || rel.Content() == "" {
				continue
			}
			personIDs[rel.Content()] = struct{}{}
		}
		allowedIDs = append(allowedIDs, personIDs)
	}

	if contentType != "" {
		typeIDs, err := adminBeitraegeContentIDsByType(app, contentType)
		if err != nil {
			return nil, false, err
		}
		allowedIDs = append(allowedIDs, typeIDs)
	}

	if status != "" {
		statusIDs, err := adminBeitraegeContentIDsByStatus(app, status)
		if err != nil {
			return nil, false, err
		}
		allowedIDs = append(allowedIDs, statusIDs)
	}

	return applyAllowedIDs(allowedIDs...), searchWasFTS, nil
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

func adminBeitraegeContentIDsByType(app core.App, contentType string) (map[string]struct{}, error) {
	rows := []struct {
		ID string `db:"id"`
	}{}
	if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
		Select(dbmodels.ID_FIELD).
		Where(dbx.NewExp(
			dbmodels.MUSENALM_INHALTE_TYPE_FIELD+" = {:type} OR (json_valid("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") = 1 AND EXISTS (SELECT 1 FROM json_each("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") WHERE value = {:type}))",
			dbx.Params{"type": strings.TrimSpace(contentType)},
		)).
		All(&rows); err != nil {
		return nil, err
	}

	result := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.ID == "" {
			continue
		}
		result[row.ID] = struct{}{}
	}
	return result, nil
}

func adminBeitraegeContentIDsByStatus(app core.App, status string) (map[string]struct{}, error) {
	rows := []struct {
		ID string `db:"id"`
	}{}
	if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
		Select(dbmodels.ID_FIELD).
		Where(dbx.HashExp{dbmodels.EDITSTATE_FIELD: strings.TrimSpace(status)}).
		All(&rows); err != nil {
		return nil, err
	}

	result := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.ID == "" {
			continue
		}
		result[row.ID] = struct{}{}
	}
	return result, nil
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

func adminBeitraegePageBounds(hits []string, groupedContents map[string][]*dbmodels.Content, pageSize int) []int {
	if len(hits) == 0 {
		return []int{0}
	}

	bounds := []int{0}
	currentCount := 0
	for i, hit := range hits {
		groupSize := len(groupedContents[hit])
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

func adminBeitraegeCountContents(hits []string, groupedContents map[string][]*dbmodels.Content) int {
	count := 0
	for _, hit := range hits {
		count += len(groupedContents[hit])
	}
	return count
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
