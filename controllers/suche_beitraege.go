package controllers

import (
	"database/sql"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strconv"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/datatypes"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	DEFAULT_PAGESIZE = 80

	FILTER_PARAM_BEIAEGE_AGENT     = "agentfilter"
	FILTER_PARAM_BEIAEGE_TYPE      = "typefilter"
	FILTER_PARAM_BEIAEGE_ONLYSCANS = "onlyscans"
	FILTER_PARAM_BEIAEGE_YEAR      = "yearfilter"
)

type BeitraegeFilterParameters struct {
	Agent     string
	Type      string
	Year      string
	OnlyScans bool
}

func NewBeitraegeFilterParameters(ev *core.RequestEvent) BeitraegeFilterParameters {
	agent := ev.Request.URL.Query().Get(FILTER_PARAM_BEIAEGE_AGENT)
	typ := ev.Request.URL.Query().Get(FILTER_PARAM_BEIAEGE_TYPE)
	year := ev.Request.URL.Query().Get(FILTER_PARAM_BEIAEGE_YEAR)
	onlyscans := ev.Request.URL.Query().Get(FILTER_PARAM_BEIAEGE_ONLYSCANS) == "on"
	return BeitraegeFilterParameters{
		Agent:     agent,
		Type:      typ,
		Year:      year,
		OnlyScans: onlyscans,
	}
}

func (p *BeitraegeFilterParameters) FieldSetBeitraege() []dbmodels.FTS5QueryRequest {
	ret := []dbmodels.FTS5QueryRequest{}

	if p.Agent != "" {
		q := "\"" + p.Agent + "\""
		que := dbmodels.NormalizeQuery(q)
		req := dbmodels.IntoQueryRequests([]string{dbmodels.AGENTS_TABLE}, que)
		ret = append(ret, req...)
	}

	if p.Type != "" {
		q := "\"" + p.Type + "\""
		que := dbmodels.NormalizeQuery(q)
		req := dbmodels.IntoQueryRequests([]string{dbmodels.MUSENALM_INHALTE_TYPE_FIELD}, que)
		ret = append(ret, req...)
	}

	if p.Year != "" {
		q := "\"" + p.Year + "\""
		que := dbmodels.NormalizeQuery(q)
		req := dbmodels.IntoQueryRequests([]string{dbmodels.ENTRIES_TABLE}, que)
		ret = append(ret, req...)
	}

	return ret
}

func (p BeitraegeFilterParameters) ToQueryParams() string {
	r := ""
	if p.Agent != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_AGENT + "=" + url.QueryEscape(p.Agent)
	}
	if p.Type != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_TYPE + "=" + url.QueryEscape(p.Type)
	}
	if p.Year != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_YEAR + "=" + url.QueryEscape(p.Year)
	}
	if p.OnlyScans {
		r += "&" + FILTER_PARAM_BEIAEGE_ONLYSCANS + "=on"
	}

	return r
}

func (p BeitraegeFilterParameters) ToQueryParamsWOScans() string {
	r := ""
	if p.Agent != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_AGENT + "=" + url.QueryEscape(p.Agent)
	}
	if p.Type != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_TYPE + "=" + url.QueryEscape(p.Type)
	}
	if p.Year != "" {
		r += "&" + FILTER_PARAM_BEIAEGE_YEAR + "=" + url.QueryEscape(p.Year)
	}

	return r
}

type SearchResultBeitraege struct {
	Queries []dbmodels.FTS5QueryRequest

	// these are the sorted IDs for hits
	Hits     []string
	Entries  map[string]*dbmodels.Entry     // <- Key: Entry ID
	Contents map[string][]*dbmodels.Content // <- Key: Entry ID, or year

	ContentsAgents map[string][]*dbmodels.RContentsAgents // <- Key: Content ID
	Pages          []int

	AgentsList []*dbmodels.Agent
	TypesList  []string
	YearList   []int
}

func EmptyResultBeitraege() *SearchResultBeitraege {
	return &SearchResultBeitraege{
		Hits:           []string{},
		Entries:        make(map[string]*dbmodels.Entry),
		Contents:       make(map[string][]*dbmodels.Content),
		ContentsAgents: make(map[string][]*dbmodels.RContentsAgents),
	}
}

func NewSearchBeitraege(app core.App, params SearchParameters, filters BeitraegeFilterParameters) (*SearchResultBeitraege, error) {
	contents := []*dbmodels.Content{}
	queries := params.FieldSetBeitraege()

	if params.AlmString != "" {
		e, err := dbmodels.Contents_MusenalmID(app, params.AlmString)
		if err != nil && err == sql.ErrNoRows {
			return EmptyResultBeitraege(), nil
		} else if err != nil {
			return nil, err
		}

		contents = filterPublicContents([]*dbmodels.Content{e})
		if len(contents) == 0 {
			return EmptyResultBeitraege(), nil
		}
	} else {
		var cs []*dbmodels.Content
		if len(queries) > 0 {
			hits, err := dbmodels.FTS5Search(app, dbmodels.CONTENTS_TABLE, queries...)
			if err != nil {
				return nil, err
			} else if len(hits) == 0 {
				return EmptyResultBeitraege(), nil
			}

			ids := make([]any, 0, len(hits))
			for _, hit := range hits {
				ids = append(ids, hit.ID)
			}

			loaded, err := dbmodels.Contents_IDs(app, ids)
			if err != nil {
				return nil, err
			}
			cs = loaded
		} else if params.TypeString != "" {
			loaded := []*dbmodels.Content{}
			if err := app.RecordQuery(dbmodels.CONTENTS_TABLE).
				Where(dbx.NewExp(
					dbmodels.EDITSTATE_FIELD+" != {:todo} AND (json_valid("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") = 1 AND EXISTS (SELECT 1 FROM json_each("+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+") WHERE value = {:type}) OR "+dbmodels.MUSENALM_INHALTE_TYPE_FIELD+" = {:type})",
					dbx.Params{"todo": "ToDo", "type": params.TypeString},
				)).
				All(&loaded); err != nil {
				return nil, err
			}
			cs = loaded
		} else {
			return EmptyResultBeitraege(), nil
		}

		cs = filterPublicContents(cs)
		if params.TypeString != "" {
			filtered := make([]*dbmodels.Content, 0, len(cs))
			for _, c := range cs {
				if slices.Contains(c.MusenalmType(), params.TypeString) {
					filtered = append(filtered, c)
				}
			}
			cs = filtered
		}
		if filters.Type != "" {
			filtered := make([]*dbmodels.Content, 0, len(cs))
			for _, c := range cs {
				if slices.Contains(c.MusenalmType(), filters.Type) {
					filtered = append(filtered, c)
				}
			}
			cs = filtered
		}
		if filters.OnlyScans {
			scans := make([]*dbmodels.Content, 0, len(cs))
			for _, c := range cs {
				if len(c.Scans()) > 0 {
					scans = append(scans, c)
				}
			}
			cs = scans
		}

		contents = cs
	}

	if len(contents) == 0 {
		return EmptyResultBeitraege(), nil
	}

	uniqueresultentryids := make(map[string]bool, len(contents))
	for _, content := range contents {
		uniqueresultentryids[content.Entry()] = true
	}

	resultentryids := make([]any, 0, len(uniqueresultentryids))
	for entryid := range uniqueresultentryids {
		resultentryids = append(resultentryids, entryid)
	}

	entries, err := dbmodels.Entries_IDs(app, datatypes.ToAny(resultentryids))
	if err != nil {
		return nil, err
	}

	filteredEntries := entries[:0]
	for _, e := range entries {
		if e.EditState() != "ToDo" {
			if filters.Year != "" && strconv.Itoa(e.Year()) != filters.Year {
				continue
			}
			filteredEntries = append(filteredEntries, e)
		}
	}
	entries = filterEntriesByPublicPreferredSeries(app, filteredEntries)
	if len(entries) == 0 {
		return EmptyResultBeitraege(), nil
	}

	validEntryIDs := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		validEntryIDs[e.Id] = struct{}{}
	}

	visibleContents := make([]*dbmodels.Content, 0, len(contents))
	resultids := make([]any, 0, len(contents))
	for _, c := range contents {
		if _, ok := validEntryIDs[c.Entry()]; ok {
			visibleContents = append(visibleContents, c)
			resultids = append(resultids, c.Id)
		}
	}
	contents = visibleContents
	if len(contents) == 0 {
		return EmptyResultBeitraege(), nil
	}

	arels, err := dbmodels.RContentsAgents_Contents(app, resultids)
	if err != nil {
		return nil, err
	}

	uniqueaids := map[string]bool{}
	for _, a := range arels {
		uniqueaids[a.Agent()] = true
	}

	aids := make([]any, 0, len(uniqueaids))
	for aid := range uniqueaids {
		aids = append(aids, aid)
	}

	agents, err := dbmodels.PublicAgents_IDs(app, aids)
	if err != nil {
		return nil, err
	}

	publicAgentsByID := make(map[string]*dbmodels.Agent, len(agents))
	for _, a := range agents {
		publicAgentsByID[a.Id] = a
	}
	filteredArels := arels[:0]
	for _, r := range arels {
		if _, ok := publicAgentsByID[r.Agent()]; ok {
			filteredArels = append(filteredArels, r)
		}
	}
	arels = filteredArels

	contentsagents := make(map[string][]*dbmodels.RContentsAgents, len(contents))
	for _, a := range arels {
		contentsagents[a.Content()] = append(contentsagents[a.Content()], a)
	}

	// Exact agent filter (matches public agent name or ID rather than FTS5 substring).
	if filters.Agent != "" {
		matchedContents := make([]*dbmodels.Content, 0, len(contents))
		matchedAgentIDs := make(map[string]struct{})
		for _, c := range contents {
			matched := false
			for _, rel := range contentsagents[c.Id] {
				if ag := publicAgentsByID[rel.Agent()]; ag != nil && (ag.Name() == filters.Agent || ag.Id == filters.Agent) {
					matched = true
					break
				}
			}
			if matched {
				matchedContents = append(matchedContents, c)
				for _, rel := range contentsagents[c.Id] {
					matchedAgentIDs[rel.Agent()] = struct{}{}
				}
			} else {
				delete(contentsagents, c.Id)
			}
		}
		contents = matchedContents
		if len(contents) == 0 {
			return EmptyResultBeitraege(), nil
		}
		prunedAgents := make([]*dbmodels.Agent, 0, len(matchedAgentIDs))
		for _, a := range agents {
			if _, ok := matchedAgentIDs[a.Id]; ok {
				prunedAgents = append(prunedAgents, a)
			}
		}
		agents = prunedAgents
	}

	contentsmap := make(map[string][]*dbmodels.Content)
	types := make(map[string]bool)
	for _, c := range contents {
		contentsmap[c.Entry()] = append(contentsmap[c.Entry()], c)
		for _, typ := range c.MusenalmType() {
			types[typ] = true
		}
	}
	for _, c := range contentsmap {
		dbmodels.Sort_Contents_Numbering(c)
	}

	finalEntries := make([]*dbmodels.Entry, 0, len(contentsmap))
	for _, e := range entries {
		if len(contentsmap[e.Id]) > 0 {
			finalEntries = append(finalEntries, e)
		}
	}
	entries = finalEntries

	if params.Sort == "year" {
		dbmodels.Sort_Entries_Year_Title(entries)
	} else {
		dbmodels.Sort_Entries_Title_Year(entries)
	}

	entriesmap := make(map[string]*dbmodels.Entry, len(entries))
	years := make(map[int]bool)
	hits := make([]string, 0, len(entries))
	for _, e := range entries {
		entriesmap[e.Id] = e
		years[e.Year()] = true
		hits = append(hits, e.Id)
	}

	pages := PagesMap(hits, contentsmap, DEFAULT_PAGESIZE)
	pageCount := len(pages) - 1
	if pageCount > 0 {
		if params.Page < 1 || params.Page > pageCount {
			params.Page = 1
		}
		hits = hits[pages[params.Page-1]:pages[params.Page]]
	} else {
		hits = []string{}
	}

	tL := slices.Collect(maps.Keys(types))
	sort.Strings(tL)

	yL := slices.Collect(maps.Keys(years))
	sort.Ints(yL)

	dbmodels.Sort_Agents_Name(agents)

	return &SearchResultBeitraege{
		Queries:        queries,
		Hits:           hits,
		Entries:        entriesmap,
		Contents:       contentsmap,
		ContentsAgents: contentsagents,
		Pages:          pages,
		AgentsList:     agents,
		TypesList:      tL,
		YearList:       yL,
	}, nil
}

func (p *SearchResultBeitraege) CountEntries() int {
	return len(p.Entries)
}

func (p *SearchResultBeitraege) Count() int {
	cnt := 0
	for _, c := range p.Contents {
		cnt += len(c)
	}
	return cnt
}

func (p *SearchResultBeitraege) PagesCount() int {
	return len(p.Pages) - 1
}

func PagesMapCounts(hits []string, counts map[string]int, pagesize int) []int {
	ret := []int{0}
	if len(hits) == 0 || pagesize <= 0 {
		return ret
	}
	m := 0
	for i, hit := range hits {
		c := counts[hit]
		if m > 0 && m+c > pagesize {
			ret = append(ret, i)
			m = c
		} else {
			m += c
		}
	}
	ret = append(ret, len(hits))
	return ret
}

func PagesMap[T any](hits []string, hitmap map[string][]*T, pagesize int) []int {
	ret := []int{0}
	if len(hits) == 0 || pagesize <= 0 {
		return ret
	}
	m := 0
	for i, hit := range hits {
		c := len(hitmap[hit])
		if m > 0 && m+c > pagesize {
			ret = append(ret, i)
			m = c
		} else {
			m += c
		}
	}
	ret = append(ret, len(hits))
	return ret
}

func PagesArray[T any](hits []T, pagesize int) []int {
	ret := []int{0}
	if len(hits) == 0 || pagesize <= 0 {
		return ret
	}
	for start := pagesize; start < len(hits); start += pagesize {
		ret = append(ret, start)
	}
	ret = append(ret, len(hits))
	return ret
}
