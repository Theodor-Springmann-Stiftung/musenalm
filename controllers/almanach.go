package controllers

import (
	"sort"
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

// getSortedEntries returns cached sorted entries or loads and caches them
func getSortedEntries(pbApp core.App) ([]*dbmodels.Entry, error) {
	return musapp.GetSortedEntries(pbApp)
}

func init() {
	rp := &AlmanachPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_REIHEN_NAME,
			URL:      URL_ALMANACH,
			Template: TEMPLATE_ALMANACH,
			Layout:   templating.DEFAULT_LAYOUT_NAME,
		},
	}
	musapp.Register(rp)
}

type AlmanachPage struct {
	pagemodels.StaticPage
}

func (p *AlmanachPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	router.GET(p.URL, p.GET(engine, app))
	router.GET(URL_ALMANACH_CONTENTS, p.GETContents(engine, app))
	return nil
}

func (p *AlmanachPage) GET(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		data := make(map[string]any)
		filters := NewBeitraegeFilterParameters(e)
		result, err := NewAlmanachPublicResult(app, id, filters)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		data["result"] = result
		data["filters"] = filters

		return engine.Response200(e, p.Template, data)
	}
}

func (p *AlmanachPage) GETContents(engine *templating.Engine, app core.App) HandleFunc {
	return func(e *core.RequestEvent) error {
		id := e.Request.PathValue("id")
		data := make(map[string]any)
		filters := NewBeitraegeFilterParameters(e)
		result, err := NewAlmanachContentsResult(app, id, filters)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		data["result"] = result
		data["filters"] = filters

		return engine.Response200(e, TEMPLATE_ALMANACH_CONTENTS, data, pagemodels.LAYOUT_FRAGMENT)
	}
}

type AlmanachResult struct {
	Entry                          *dbmodels.Entry
	SeriesRelations                []*dbmodels.REntriesSeries
	Contents                       []*dbmodels.Content
	Items                          []*dbmodels.Item
	PublicItems                    []*dbmodels.Item
	NonPublicItems                 []*dbmodels.Item
	EntriesSeries                  map[string]*dbmodels.REntriesSeries // <- Key is series id
	EntriesAgents                  []*dbmodels.REntriesAgents
	ContentsAgents                 map[string][]*dbmodels.RContentsAgents // <- Key is content id
	ContentAgentDisplays           map[string][]*ContentAgentDisplay      // <- Key is content id
	ActiveContentNumberReservation *dbmodels.ContentNumberReservation

	Types       []string
	HasScans    bool
	HasContents bool

	PrevByTitle *dbmodels.Entry
	NextByTitle *dbmodels.Entry
}

type ContentAgentDisplay struct {
	ID        string
	Name      string
	LifeDates string
}

func buildContentAgentDisplays(contents []*dbmodels.Content, contentAgents map[string][]*dbmodels.RContentsAgents, displayApp *musapp.App) map[string][]*ContentAgentDisplay {
	displaysByContent := make(map[string][]*ContentAgentDisplay, len(contents))
	if displayApp == nil {
		return displaysByContent
	}

	collator := collate.New(language.German)
	for _, content := range contents {
		if content == nil {
			continue
		}

		rels := contentAgents[content.Id]
		displays := make([]*ContentAgentDisplay, 0, len(rels))
		seen := make(map[string]struct{}, len(rels))
		for _, rel := range rels {
			if rel == nil || rel.Agent() == "" {
				continue
			}

			display := displayApp.GetAgentDisplay(rel.Agent())
			if display == nil {
				continue
			}
			if display.EditState == "ToDo" {
				continue
			}

			name := strings.TrimSpace(display.Name)
			if name == "" {
				continue
			}

			displayID := strings.TrimSpace(display.ID)
			if displayID == "" {
				displayID = rel.Agent()
			}
			if _, ok := seen[displayID]; ok {
				continue
			}
			seen[displayID] = struct{}{}

			displays = append(displays, &ContentAgentDisplay{
				ID:        displayID,
				Name:      name,
				LifeDates: strings.TrimSpace(display.LifeDates),
			})
		}

		sort.Slice(displays, func(i, j int) bool {
			return collator.CompareString(displays[i].Name, displays[j].Name) < 0
		})
		displaysByContent[content.Id] = displays
	}

	return displaysByContent
}

func entryHasContents(app core.App, entryID string) (bool, error) {
	if entryID == "" {
		return false, nil
	}

	var ret []struct {
		Id string `db:"id"`
	}
	err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
		Select("id").
		Where(dbx.HashExp{dbmodels.ENTRIES_TABLE: entryID}).
		Limit(1).
		All(&ret)
	if err != nil {
		return false, err
	}

	return len(ret) > 0, nil
}

func NewAlmanachEntryResult(app core.App, id string) (*AlmanachResult, error) {
	entry, err := dbmodels.Entries_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	srelations, err := dbmodels.REntriesSeries_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}

	sids := []any{}
	srelationsMap := map[string]*dbmodels.REntriesSeries{}
	for _, r := range srelations {
		sids = append(sids, r.Series())
		srelationsMap[r.Series()] = r
	}

	entriesagents, err := dbmodels.REntriesAgents_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	entriesagents = filterEntriesAgentsByPublicIDs(app, entriesagents)

	prevByTitle, nextByTitle, err := entryNeighborsByPreferredTitle(app, entry.Id)
	if err != nil {
		return nil, err
	}

	hasContents, err := entryHasContents(app, entry.Id)
	if err != nil {
		return nil, err
	}

	items, err := dbmodels.Items_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}

	publicItems := []*dbmodels.Item{}
	nonPublicItems := []*dbmodels.Item{}
	for _, item := range items {
		if item.Public() {
			publicItems = append(publicItems, item)
		} else {
			nonPublicItems = append(nonPublicItems, item)
		}
	}

	ret := &AlmanachResult{
		Entry:           entry,
		SeriesRelations: srelations,
		EntriesSeries:   srelationsMap,
		EntriesAgents:   entriesagents,
		HasContents:     hasContents,
		PublicItems:     publicItems,
		NonPublicItems:  nonPublicItems,
		PrevByTitle:     prevByTitle,
		NextByTitle:     nextByTitle,
	}

	return ret, nil
}

func loadPublicEntryContents(app core.App, entryID string, params BeitraegeFilterParameters) ([]*dbmodels.Content, map[string][]*dbmodels.RContentsAgents, []string, bool, bool, error) {
	contents := []*dbmodels.Content{}
	err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
		Where(dbx.HashExp{dbmodels.ENTRIES_TABLE: entryID}).
		AndWhere(dbx.Not(dbx.HashExp{dbmodels.EDITSTATE_FIELD: "ToDo"})).
		All(&contents)
	if err != nil {
		return nil, nil, nil, false, false, err
	}

	hasContents := len(contents) > 0
	if !hasContents {
		return contents, map[string][]*dbmodels.RContentsAgents{}, nil, false, false, nil
	}

	types := Types_Contents(contents)
	hs := HasScans(contents)

	if params.OnlyScans {
		cscans := contents[:0]
		for _, c := range contents {
			if len(c.Scans()) > 0 {
				cscans = append(cscans, c)
			}
		}
		contents = cscans
	}

	if params.Type != "" {
		cfiltered := contents[:0]
	outer:
		for _, c := range contents {
			for _, t := range c.MusenalmType() {
				if t == params.Type {
					cfiltered = append(cfiltered, c)
					continue outer
				}
			}
		}
		contents = cfiltered
	}

	dbmodels.Sort_Contents_Numbering(contents)

	caMap := map[string][]*dbmodels.RContentsAgents{}
	if len(contents) > 0 {
		contentsagents, err := dbmodels.RContentsAgents_Contents(app, dbmodels.Ids(contents))
		if err != nil {
			return nil, nil, nil, false, false, err
		}
		for _, r := range contentsagents {
			caMap[r.Content()] = append(caMap[r.Content()], r)
		}
		filterContentsAgentMapByPublicIDs(app, caMap)
	}

	return contents, caMap, types, hs, hasContents, nil
}

func NewAlmanachPublicResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	entry, err := dbmodels.Entries_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	srelations, err := dbmodels.REntriesSeries_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	srelationsMap := make(map[string]*dbmodels.REntriesSeries, len(srelations))
	for _, r := range srelations {
		srelationsMap[r.Series()] = r
	}

	entriesagents, err := dbmodels.REntriesAgents_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	entriesagents = filterEntriesAgentsByPublicIDs(app, entriesagents)

	prevByTitle, nextByTitle, err := entryNeighborsByPreferredTitle(app, entry.Id)
	if err != nil {
		return nil, err
	}

	items, err := dbmodels.Items_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	publicItems := make([]*dbmodels.Item, 0, len(items))
	nonPublicItems := make([]*dbmodels.Item, 0)
	for _, item := range items {
		if item.Public() {
			publicItems = append(publicItems, item)
		} else {
			nonPublicItems = append(nonPublicItems, item)
		}
	}

	contents, caMap, types, hs, hasContents, err := loadPublicEntryContents(app, entry.Id, params)
	if err != nil {
		return nil, err
	}

	return &AlmanachResult{
		Entry:           entry,
		SeriesRelations: srelations,
		Contents:        contents,
		PublicItems:     publicItems,
		NonPublicItems:  nonPublicItems,
		EntriesSeries:   srelationsMap,
		EntriesAgents:   entriesagents,
		ContentsAgents:  caMap,
		Types:           types,
		HasScans:        hs,
		HasContents:     hasContents,
		PrevByTitle:     prevByTitle,
		NextByTitle:     nextByTitle,
	}, nil
}

func NewAlmanachContentsResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	entry, err := dbmodels.Entries_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	contents, caMap, types, hs, hasContents, err := loadPublicEntryContents(app, entry.Id, params)
	if err != nil {
		return nil, err
	}

	return &AlmanachResult{
		Entry:          entry,
		Contents:       contents,
		ContentsAgents: caMap,
		Types:          types,
		HasScans:       hs,
		HasContents:    hasContents,
	}, nil
}

func NewAlmanachResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	// INFO: what about sql.ErrNoRows?
	// We don't get sql.ErrNoRows here, since dbx converts every empty slice or
	// empty id to a WHERE 0=1 query, which will not error.
	entry, err := dbmodels.Entries_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}

	srelations, err := dbmodels.REntriesSeries_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}

	sids := []any{}
	srelationsMap := map[string]*dbmodels.REntriesSeries{}
	for _, r := range srelations {
		sids = append(sids, r.Series())
		srelationsMap[r.Series()] = r
	}

	contents, err := dbmodels.Contents_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	hasContents := len(contents) > 0

	items, err := dbmodels.Items_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}

	publicItems := []*dbmodels.Item{}
	nonPublicItems := []*dbmodels.Item{}
	for _, item := range items {
		if item.Public() {
			publicItems = append(publicItems, item)
		} else {
			nonPublicItems = append(nonPublicItems, item)
		}
	}

	types := Types_Contents(contents)

	hs := HasScans(contents)

	if params.OnlyScans {
		cscans := []*dbmodels.Content{}
		for _, c := range contents {
			if len(c.Scans()) > 0 {
				cscans = append(cscans, c)
			}
		}
		contents = cscans
	}

	if params.Type != "" {
		cfiltered := []*dbmodels.Content{}
	outer:
		for _, c := range contents {
			for _, t := range c.MusenalmType() {
				if t == params.Type {
					cfiltered = append(cfiltered, c)
					continue outer
				}
			}
		}
		contents = cfiltered
	}

	dbmodels.Sort_Contents_Numbering(contents)

	contentsagents, err := dbmodels.RContentsAgents_Contents(app, dbmodels.Ids(contents))
	if err != nil {
		return nil, err
	}
	caMap := map[string][]*dbmodels.RContentsAgents{}
	for _, r := range contentsagents {
		caMap[r.Content()] = append(caMap[r.Content()], r)
	}
	filterContentsAgentMapByPublicIDs(app, caMap)

	entriesagents, err := dbmodels.REntriesAgents_Entry(app, entry.Id)
	if err != nil {
		return nil, err
	}
	entriesagents = filterEntriesAgentsByPublicIDs(app, entriesagents)

	prevByTitle, nextByTitle, err := entryNeighborsByPreferredTitle(app, entry.Id)
	if err != nil {
		return nil, err
	}

	ret := &AlmanachResult{
		Entry:           entry,
		SeriesRelations: srelations,
		Contents:        contents,
		Items:           items,
		PublicItems:     publicItems,
		NonPublicItems:  nonPublicItems,
		EntriesSeries:   srelationsMap,
		EntriesAgents:   entriesagents,
		ContentsAgents:  caMap,
		Types:           types,
		HasScans:        hs,
		HasContents:     hasContents,
		PrevByTitle:     prevByTitle,
		NextByTitle:     nextByTitle,
	}

	return ret, nil

}

func entryNeighborsByPreferredTitle(app core.App, entryID string) (*dbmodels.Entry, *dbmodels.Entry, error) {
	return musapp.GetEntryNeighborsByTitle(app, entryID)
}

func Types_Contents(contents []*dbmodels.Content) []string {
	types := map[string]bool{}
	for _, c := range contents {
		for _, t := range c.MusenalmType() {
			types[t] = true
		}
	}

	ret := make([]string, 0, len(types))
	for t := range types {
		ret = append(ret, t)
	}

	sort.Strings(ret)

	return ret
}

func HasScans(contents []*dbmodels.Content) bool {
	for _, c := range contents {
		if len(c.Scans()) > 0 {
			return true
		}
	}
	return false
}

func filterPublicContents(contents []*dbmodels.Content) []*dbmodels.Content {
	out := contents[:0]
	for _, c := range contents {
		if c.EditState() != "ToDo" {
			out = append(out, c)
		}
	}
	return out
}

func filterPublicEntries(entries []*dbmodels.Entry) []*dbmodels.Entry {
	out := entries[:0]
	for _, e := range entries {
		if e.EditState() != "ToDo" {
			out = append(out, e)
		}
	}
	return out
}

func filterPublicSeries(series []*dbmodels.Series) []*dbmodels.Series {
	out := series[:0]
	for _, s := range series {
		if s.EditState() != "ToDo" {
			out = append(out, s)
		}
	}
	return out
}

func filterEntriesByPublicPreferredSeries(app core.App, entries []*dbmodels.Entry) []*dbmodels.Entry {
	ids := []any{}
	seen := map[string]struct{}{}
	for _, e := range entries {
		if sid := e.Series(); sid != "" {
			if _, ok := seen[sid]; !ok {
				seen[sid] = struct{}{}
				ids = append(ids, sid)
			}
		}
	}
	if len(ids) == 0 {
		return entries
	}
	publicIDs, err := dbmodels.PublicSeriesIDSet(app, ids)
	if err != nil {
		return entries
	}
	out := entries[:0]
	for _, e := range entries {
		sid := e.Series()
		if sid == "" {
			out = append(out, e)
		} else if _, ok := publicIDs[sid]; ok {
			out = append(out, e)
		}
	}
	return out
}

func filterEntriesAgentsByPublicIDs(app core.App, rels []*dbmodels.REntriesAgents) []*dbmodels.REntriesAgents {
	ids := make([]any, 0, len(rels))
	for _, r := range rels {
		ids = append(ids, r.Agent())
	}
	publicIDs, err := dbmodels.PublicAgentIDSet(app, ids)
	if err != nil {
		return rels
	}
	out := rels[:0]
	for _, r := range rels {
		if _, ok := publicIDs[r.Agent()]; ok {
			out = append(out, r)
		}
	}
	return out
}

func filterContentsAgentMapByPublicIDs(app core.App, caMap map[string][]*dbmodels.RContentsAgents) {
	ids := []any{}
	seen := map[string]struct{}{}
	for _, rels := range caMap {
		for _, r := range rels {
			if _, ok := seen[r.Agent()]; !ok {
				seen[r.Agent()] = struct{}{}
				ids = append(ids, r.Agent())
			}
		}
	}
	publicIDs, err := dbmodels.PublicAgentIDSet(app, ids)
	if err != nil {
		return
	}
	for cid, rels := range caMap {
		filtered := rels[:0]
		for _, r := range rels {
			if _, ok := publicIDs[r.Agent()]; ok {
				filtered = append(filtered, r)
			}
		}
		caMap[cid] = filtered
	}
}
