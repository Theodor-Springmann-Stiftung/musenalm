package controllers

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var ErrNoQuery = errors.New("no query")

const (
	SEARCH_PARAM_ALM_NR      = "alm"
	SEARCH_PARAM_TITLE       = "title"
	SEARCH_PARAM_PERSONS     = "persons"
	SEARCH_PARAM_ANNOTATIONS = "annotations"
	SEARCH_PARAM_YEAR        = "year"
	BAENDE_PARAM_PLACES      = "places"
	BAENDE_PARAM_SERIES      = "series"
	BAENDE_PARAM_REFS        = "references"
	BEITRAEGE_PARAM_ENTRY    = "entry"
	BEITRAEGE_PARAM_INCIPT   = "incipit"
	BEITRAEGE_PARAM_TYPE     = "type"
)

type SearchParameters struct {
	Parameters
	Sort string // year, entry, series

	Annotations bool
	Persons     bool
	Title       bool
	Series      bool
	Places      bool
	Refs        bool
	Year        bool
	Entry       bool
	Incipit     bool

	AnnotationsString string
	PersonsString     string
	TitleString       string
	AlmString         string
	SeriesString      string
	PlacesString      string
	RefsString        string
	YearString        string
	EntryString       string
	IncipitString     string
	TypeString        string

	Page int
}

func NewSearchParameters(e *core.RequestEvent, p Parameters) (*SearchParameters, error) {
	q := e.Request.URL.Query()
	flag := func(name string) bool { return q.Get(name) == "on" }
	str := func(name string) string { return q.Get(name + "string") }

	refsStr := strings.TrimSpace(q.Get("refsstring"))
	if refsStr == "" {
		refsStr = strings.TrimSpace(str(BAENDE_PARAM_REFS))
	}

	sortBy := q.Get("sort")
	if sortBy == "" {
		sortBy = "year"
	}

	page := 1
	if parsed, err := strconv.Atoi(q.Get("page")); err == nil && parsed >= 1 {
		page = parsed
	}

	return &SearchParameters{
		Parameters: p,
		Sort:       sortBy,
		Page:       page,

		Title:       flag(SEARCH_PARAM_TITLE),
		Persons:     flag(SEARCH_PARAM_PERSONS),
		Annotations: flag(SEARCH_PARAM_ANNOTATIONS),
		Year:        flag(SEARCH_PARAM_YEAR),
		Places:      flag(BAENDE_PARAM_PLACES),
		Refs:        flag(BAENDE_PARAM_REFS),
		Series:      flag(BAENDE_PARAM_SERIES),
		Entry:       flag(BEITRAEGE_PARAM_ENTRY),
		Incipit:     flag(BEITRAEGE_PARAM_INCIPT),

		AlmString:         str(SEARCH_PARAM_ALM_NR),
		TitleString:       str(SEARCH_PARAM_TITLE),
		SeriesString:      str(BAENDE_PARAM_SERIES),
		PersonsString:     str(SEARCH_PARAM_PERSONS),
		PlacesString:      str(BAENDE_PARAM_PLACES),
		RefsString:        refsStr,
		AnnotationsString: str(SEARCH_PARAM_ANNOTATIONS),
		YearString:        str(SEARCH_PARAM_YEAR),
		EntryString:       str(BEITRAEGE_PARAM_ENTRY),
		IncipitString:     str(BEITRAEGE_PARAM_INCIPT),
		TypeString:        str(BEITRAEGE_PARAM_TYPE),
	}, nil
}

func (p SearchParameters) collectTerms(parts ...string) string {
	res := []string{}
	for _, part := range parts {
		que := dbmodels.NormalizeQuery(part)
		res = append(res, que.Include...)
		res = append(res, que.UnsafeI...)
	}
	return strings.Join(res, " ")
}

func (p SearchParameters) AllSearchTermsBaende() string {
	terms := p.collectTerms(p.Query, p.AnnotationsString, p.PersonsString, p.TitleString, p.SeriesString, p.PlacesString, p.RefsString, p.YearString)
	if terms == "" {
		return p.AlmString
	}
	return terms + " " + p.AlmString
}

func (p SearchParameters) AllSearchTermsBeitraege() string {
	return p.collectTerms(p.Query, p.AnnotationsString, p.PersonsString, p.TitleString, p.YearString, p.EntryString, p.IncipitString, p.TypeString)
}

func (p SearchParameters) SortToQueryParams() string {
	return fmt.Sprintf("&sort=%s", p.Sort)
}

type queryFlagSpec struct {
	name string
	on   bool
}

type queryStringSpec struct {
	name string
	val  string
}

func (p SearchParameters) encodeSearchQuery(flags []queryFlagSpec, strs []queryStringSpec) string {
	vals := url.Values{}
	if p.Extended {
		vals.Set("extended", "true")
	}
	if p.AlmString != "" {
		vals.Set(SEARCH_PARAM_ALM_NR+"string", p.AlmString)
	}
	if p.Query != "" {
		vals.Set("q", p.Query)
		for _, f := range flags {
			if f.on {
				vals.Set(f.name, "on")
			}
		}
	}
	for _, s := range strs {
		if s.val != "" {
			vals.Set(s.name, s.val)
		}
	}
	return "?" + vals.Encode()
}

func (p SearchParameters) ToQueryParamsBeitraege() string {
	return p.encodeSearchQuery(
		[]queryFlagSpec{
			{"title", p.Title}, {"persons", p.Persons}, {"annotations", p.Annotations},
			{"year", p.Year}, {"entry", p.Entry}, {"incipit", p.Incipit},
		},
		[]queryStringSpec{
			{"yearstring", p.YearString}, {"annotationsstring", p.AnnotationsString},
			{"personsstring", p.PersonsString}, {"titlestring", p.TitleString},
			{"entrystring", p.EntryString}, {"incipitstring", p.IncipitString},
			{"typestring", p.TypeString},
		},
	)
}

func (p SearchParameters) ToQueryParamsBaende() string {
	return p.encodeSearchQuery(
		[]queryFlagSpec{
			{"title", p.Title}, {"persons", p.Persons}, {"annotations", p.Annotations},
			{"series", p.Series}, {"places", p.Places}, {"references", p.Refs}, {"year", p.Year},
		},
		[]queryStringSpec{
			{"yearstring", p.YearString}, {"annotationsstring", p.AnnotationsString},
			{"personsstring", p.PersonsString}, {"titlestring", p.TitleString},
			{"seriesstring", p.SeriesString}, {"placesstring", p.PlacesString},
			{"refsstring", p.RefsString},
		},
	)
}

func anyNonEmpty(values ...string) bool {
	for _, v := range values {
		if v != "" {
			return true
		}
	}
	return false
}

func (p SearchParameters) IsBeitraegeSearch() bool {
	return p.Collection == "beitraege" && anyNonEmpty(
		p.Query, p.TypeString, p.AlmString, p.AnnotationsString, p.PersonsString,
		p.TitleString, p.YearString, p.EntryString, p.IncipitString,
	)
}

func (p SearchParameters) IsBaendeSearch() bool {
	return p.Collection == "baende" && anyNonEmpty(
		p.Query, p.AlmString, p.AnnotationsString, p.PersonsString, p.TitleString,
		p.SeriesString, p.PlacesString, p.RefsString, p.YearString,
	)
}

type ftsFieldGroup struct {
	flag   bool
	strVal string
	fields []string
}

func buildFTSFieldSet(query string, groups []ftsFieldGroup) []dbmodels.FTS5QueryRequest {
	ret := []dbmodels.FTS5QueryRequest{}
	if query != "" {
		anyFlag := false
		for _, g := range groups {
			if g.flag {
				anyFlag = true
				break
			}
		}
		fields := []string{}
		for _, g := range groups {
			if !anyFlag || g.flag {
				fields = append(fields, g.fields...)
			}
		}
		ret = append(ret, dbmodels.IntoQueryRequests(fields, dbmodels.NormalizeQuery(query))...)
	}
	for _, g := range groups {
		if g.strVal != "" {
			ret = append(ret, dbmodels.IntoQueryRequests(g.fields, dbmodels.NormalizeQuery(g.strVal))...)
		}
	}
	return ret
}

func (p SearchParameters) FieldSetBeitraege() []dbmodels.FTS5QueryRequest {
	return buildFTSFieldSet(p.Query, []ftsFieldGroup{
		{p.Title, p.TitleString, []string{dbmodels.PREFERRED_TITLE_FIELD, dbmodels.TITLE_STMT_FIELD, dbmodels.SUBTITLE_STMT_FIELD, dbmodels.VARIANT_TITLE_FIELD, dbmodels.PARALLEL_TITLE_FIELD}},
		{p.Persons, p.PersonsString, []string{dbmodels.RESPONSIBILITY_STMT_FIELD, dbmodels.PUBLIC_AGENTS_FTS5_FIELD}},
		{p.Annotations, p.AnnotationsString, []string{dbmodels.ANNOTATION_FIELD}},
		{p.Year, p.YearString, []string{dbmodels.YEAR_FIELD}},
		{p.Entry, p.EntryString, []string{dbmodels.ENTRIES_TABLE}},
		{p.Incipit, p.IncipitString, []string{dbmodels.INCIPIT_STMT_FIELD}},
	})
}

func (p SearchParameters) FieldSetBaende() []dbmodels.FTS5QueryRequest {
	refsQuery := p.RefsString
	if refsQuery != "" && !strings.Contains(refsQuery, "\"") {
		refsQuery = "\"" + refsQuery + "\""
	}
	return buildFTSFieldSet(p.Query, []ftsFieldGroup{
		// Preferred Title is excluded to avoid hitting the Reihentitel.
		{p.Title, p.TitleString, []string{dbmodels.TITLE_STMT_FIELD, dbmodels.SUBTITLE_STMT_FIELD, dbmodels.INCIPIT_STMT_FIELD, dbmodels.VARIANT_TITLE_FIELD, dbmodels.PARALLEL_TITLE_FIELD}},
		{p.Series, p.SeriesString, []string{dbmodels.PUBLIC_SERIES_FTS5_FIELD}},
		{p.Persons, p.PersonsString, []string{dbmodels.RESPONSIBILITY_STMT_FIELD, dbmodels.PUBLIC_AGENTS_FTS5_FIELD}},
		{p.Places, p.PlacesString, []string{dbmodels.PUBLIC_PLACES_FTS5_FIELD, dbmodels.PLACE_STMT_FIELD}},
		{p.Refs, refsQuery, []string{dbmodels.REFERENCES_FIELD}},
		{p.Annotations, p.AnnotationsString, []string{dbmodels.ANNOTATION_FIELD}},
		{p.Year, p.YearString, []string{dbmodels.YEAR_FIELD}},
	})
}

func (p SearchParameters) IsExtendedSearch() bool {
	return anyNonEmpty(
		p.AnnotationsString, p.PersonsString, p.TitleString, p.AlmString, p.SeriesString,
		p.PlacesString, p.RefsString, p.YearString, p.EntryString, p.IncipitString, p.TypeString,
	)
}

func (p SearchParameters) NormalizeQuery() dbmodels.Query {
	return dbmodels.NormalizeQuery(p.Query)
}

func (p SearchParameters) Prev() int {
	if p.Page > 1 {
		return p.Page - 1
	}
	return 1
}

func (p SearchParameters) Next() int {
	return p.Page + 1
}
