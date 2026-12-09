package controllers

import (
	"slices"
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

func init() {
	musapp.Register(&AlmanachPage{
		StaticPage: pagemodels.StaticPage{
			Name:     pagemodels.P_REIHEN_NAME,
			URL:      URL_ALMANACH,
			Template: TEMPLATE_ALMANACH,
			Layout:   templating.DEFAULT_LAYOUT_NAME,
		},
	})
}

type AlmanachPage struct {
	pagemodels.StaticPage
}

func (p *AlmanachPage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	app := ia.Core()
	router.GET(p.URL, p.renderHandler(engine, app, p.Template, "", NewAlmanachPublicResult))
	router.GET(URL_ALMANACH_CONTENTS, p.renderHandler(engine, app, TEMPLATE_ALMANACH_CONTENTS, pagemodels.LAYOUT_FRAGMENT, NewAlmanachContentsResult))
	return nil
}

func (p *AlmanachPage) renderHandler(
	engine *templating.Engine,
	app core.App,
	template, layout string,
	loader func(core.App, string, BeitraegeFilterParameters) (*AlmanachResult, error),
) HandleFunc {
	return func(e *core.RequestEvent) error {
		filters := NewBeitraegeFilterParameters(e)
		result, err := loader(app, e.Request.PathValue("id"), filters)
		if err != nil {
			return engine.Response404(e, err, nil)
		}
		data := map[string]any{"result": result, "filters": filters}
		if layout != "" {
			return engine.Response200(e, template, data, layout)
		}
		return engine.Response200(e, template, data)
	}
}

type AlmanachResult struct {
	Entry                          *dbmodels.Entry
	SeriesRelations                []*dbmodels.REntriesSeries
	Contents                       []*dbmodels.Content
	Items                          []*dbmodels.Item
	PublicItems                    []*dbmodels.Item
	NonPublicItems                 []*dbmodels.Item
	EntriesSeries                  map[string]*dbmodels.REntriesSeries // Key is series id
	EntriesAgents                  []*dbmodels.REntriesAgents
	ContentsAgents                 map[string][]*dbmodels.RContentsAgents // Key is content id
	ContentAgentDisplays           map[string][]*ContentAgentDisplay      // Key is content id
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
			if display == nil || display.EditState == "ToDo" {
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

func loadAlmanachEntryMeta(app core.App, id string, includeAllItems bool) (*AlmanachResult, error) {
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

	res := &AlmanachResult{
		Entry:           entry,
		SeriesRelations: srelations,
		EntriesSeries:   srelationsMap,
		EntriesAgents:   entriesagents,
		PublicItems:     publicItems,
		NonPublicItems:  nonPublicItems,
		PrevByTitle:     prevByTitle,
		NextByTitle:     nextByTitle,
	}
	if includeAllItems {
		res.Items = items
	}
	return res, nil
}

func loadEntryContents(app core.App, entryID string, params BeitraegeFilterParameters, publicOnly bool) ([]*dbmodels.Content, map[string][]*dbmodels.RContentsAgents, []string, bool, bool, error) {
	var contents []*dbmodels.Content
	var err error
	if publicOnly {
		err = app.RecordQuery(dbmodels.CONTENTS_TABLE).
			Where(dbx.HashExp{dbmodels.ENTRIES_TABLE: entryID}).
			AndWhere(dbx.Not(dbx.HashExp{dbmodels.EDITSTATE_FIELD: "ToDo"})).
			All(&contents)
	} else {
		contents, err = dbmodels.Contents_Entry(app, entryID)
	}
	if err != nil {
		return nil, nil, nil, false, false, err
	}

	hasContents := len(contents) > 0
	if !hasContents {
		return contents, map[string][]*dbmodels.RContentsAgents{}, nil, false, false, nil
	}

	types := Types_Contents(contents)
	hasScans := HasScans(contents)

	if params.OnlyScans {
		filtered := contents[:0]
		for _, c := range contents {
			if len(c.Scans()) > 0 {
				filtered = append(filtered, c)
			}
		}
		contents = filtered
	}
	if params.Type != "" {
		filtered := contents[:0]
		for _, c := range contents {
			if slices.Contains(c.MusenalmType(), params.Type) {
				filtered = append(filtered, c)
			}
		}
		contents = filtered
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

	return contents, caMap, types, hasScans, hasContents, nil
}

func attachAlmanachContents(app core.App, res *AlmanachResult, params BeitraegeFilterParameters, publicOnly bool) error {
	contents, caMap, types, hasScans, hasContents, err := loadEntryContents(app, res.Entry.Id, params, publicOnly)
	if err != nil {
		return err
	}
	res.Contents = contents
	res.ContentsAgents = caMap
	res.Types = types
	res.HasScans = hasScans
	res.HasContents = hasContents
	return nil
}

func NewAlmanachPublicResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	res, err := loadAlmanachEntryMeta(app, id, false)
	if err != nil {
		return nil, err
	}
	if err := attachAlmanachContents(app, res, params, true); err != nil {
		return nil, err
	}
	return res, nil
}

func NewAlmanachContentsResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	entry, err := dbmodels.Entries_MusenalmID(app, id)
	if err != nil {
		return nil, err
	}
	res := &AlmanachResult{Entry: entry}
	if err := attachAlmanachContents(app, res, params, true); err != nil {
		return nil, err
	}
	return res, nil
}

func NewAlmanachResult(app core.App, id string, params BeitraegeFilterParameters) (*AlmanachResult, error) {
	res, err := loadAlmanachEntryMeta(app, id, true)
	if err != nil {
		return nil, err
	}
	if err := attachAlmanachContents(app, res, params, false); err != nil {
		return nil, err
	}
	return res, nil
}

func entryNeighborsByPreferredTitle(app core.App, entryID string) (*dbmodels.Entry, *dbmodels.Entry, error) {
	return musapp.GetEntryNeighborsByTitle(app, entryID)
}

func Types_Contents(contents []*dbmodels.Content) []string {
	types := map[string]struct{}{}
	for _, c := range contents {
		for _, t := range c.MusenalmType() {
			types[t] = struct{}{}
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

func filterNonTodo[T interface{ EditState() string }](items []T) []T {
	out := items[:0]
	for _, item := range items {
		if item.EditState() != "ToDo" {
			out = append(out, item)
		}
	}
	return out
}

func filterPublicContents(contents []*dbmodels.Content) []*dbmodels.Content {
	return filterNonTodo(contents)
}

func filterPublicEntries(entries []*dbmodels.Entry) []*dbmodels.Entry {
	return filterNonTodo(entries)
}

func filterPublicSeries(series []*dbmodels.Series) []*dbmodels.Series {
	return filterNonTodo(series)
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
		if sid := e.Series(); sid == "" {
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
