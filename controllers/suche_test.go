package controllers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/imports"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestPaginationBoundariesNeverDropOrEmptyPages(t *testing.T) {
	// Exact multiple: 40 items with pagesize 40 -> 1 page covering [0:40].
	hits40 := make([]string, 40)
	p40 := PagesArray(hits40, 40)
	if !slices.Equal(p40, []int{0, 40}) {
		t.Fatalf("PagesArray(40, 40) = %v, want [0 40]", p40)
	}

	// Exact multiple: 80 items with pagesize 40 -> 2 pages [0:40], [40:80].
	hits80 := make([]string, 80)
	p80 := PagesArray(hits80, 40)
	if !slices.Equal(p80, []int{0, 40, 80}) {
		t.Fatalf("PagesArray(80, 40) = %v, want [0 40 80]", p80)
	}

	// Oversized first group (150 items > pagesize 80): must NOT create empty page [0, 0, ...].
	counts := map[string]int{"e1": 150, "e2": 20, "e3": 60}
	pm := PagesMapCounts([]string{"e1", "e2", "e3"}, counts, 80)
	if !slices.Equal(pm, []int{0, 1, 3}) {
		t.Fatalf("PagesMapCounts oversized first = %v, want [0 1 3]", pm)
	}

	// Last group hits pagesize exactly: must include last group!
	countsExact := map[string]int{"e1": 50, "e2": 30}
	pmExact := PagesMapCounts([]string{"e1", "e2"}, countsExact, 80)
	if !slices.Equal(pmExact, []int{0, 2}) {
		t.Fatalf("PagesMapCounts exact = %v, want [0 2]", pmExact)
	}
}

func TestSearchParametersParsingAndEncoding(t *testing.T) {
	e := &core.RequestEvent{}
	e.Request = httptest.NewRequest(http.MethodGet, "/suche/baende?extended=true&q=Goethe+%26+Schiller&refsstring=Goedeke+123&page=abc", nil)
	params, err := NewSearchParameters(e, Parameters{Extended: true, Collection: "baende", Query: "Goethe & Schiller"})
	if err != nil {
		t.Fatalf("NewSearchParameters unexpected error: %v", err)
	}
	if params.Page != 1 {
		t.Fatalf("expected invalid page to default to 1, got %d", params.Page)
	}
	if params.RefsString != "Goedeke 123" {
		t.Fatalf("expected unquoted RefsString 'Goedeke 123', got %q", params.RefsString)
	}

	encoded := params.ToQueryParamsBaende()
	parsed, err := url.ParseQuery(encoded[1:])
	if err != nil {
		t.Fatalf("parse encoded query %q: %v", encoded, err)
	}
	if parsed.Get("extended") != "true" || parsed.Get("q") != "Goethe & Schiller" || parsed.Get("refsstring") != "Goedeke 123" {
		t.Fatalf("unexpected encoded params %q -> %v", encoded, parsed)
	}
}

func TestSucheBaendeAndBeitraegeFixes(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	makeCol := func(name string, fields ...core.Field) *core.Collection {
		col := core.NewBaseCollection(name)
		col.Fields = core.NewFieldsList(fields...)
		if err := pb.Save(col); err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
		return col
	}

	placesCol := makeCol(dbmodels.PLACES_TABLE,
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PLACES_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.PLACES_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	agentsCol := makeCol(dbmodels.AGENTS_TABLE,
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	seriesCol := makeCol(dbmodels.SERIES_TABLE,
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.SERIES_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	entriesCol := makeCol(dbmodels.ENTRIES_TABLE,
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.VARIANT_TITLE_FIELD},
		&core.TextField{Name: dbmodels.PARALLEL_TITLE_FIELD},
		&core.TextField{Name: dbmodels.TITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.SUBTITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.INCIPIT_STMT_FIELD},
		&core.TextField{Name: dbmodels.RESPONSIBILITY_STMT_FIELD},
		&core.TextField{Name: dbmodels.PUBLICATION_STMT_FIELD},
		&core.TextField{Name: dbmodels.PLACE_STMT_FIELD},
		&core.TextField{Name: dbmodels.EDITION_FIELD},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.TextField{Name: dbmodels.EXTENT_FIELD},
		&core.TextField{Name: dbmodels.DIMENSIONS_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.RelationField{Name: dbmodels.PLACES_TABLE, CollectionId: placesCol.Id, MaxSelect: 10},
		&core.RelationField{Name: dbmodels.SERIES_TABLE, CollectionId: seriesCol.Id, MaxSelect: 1},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	contentsCol := makeCol(dbmodels.CONTENTS_TABLE,
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.VARIANT_TITLE_FIELD},
		&core.TextField{Name: dbmodels.PARALLEL_TITLE_FIELD},
		&core.TextField{Name: dbmodels.TITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.SUBTITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.INCIPIT_STMT_FIELD},
		&core.TextField{Name: dbmodels.RESPONSIBILITY_STMT_FIELD},
		&core.TextField{Name: dbmodels.PUBLICATION_STMT_FIELD},
		&core.TextField{Name: dbmodels.PLACE_STMT_FIELD},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.NumberField{Name: dbmodels.NUMBERING_FIELD},
		&core.TextField{Name: dbmodels.EXTENT_FIELD},
		&core.TextField{Name: dbmodels.DIMENSIONS_FIELD},
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.SelectField{Name: dbmodels.MUSENALM_INHALTE_TYPE_FIELD, Values: dbmodels.MUSENALM_TYPE_VALUES, MaxSelect: 5},
		&core.FileField{Name: dbmodels.SCAN_FIELD, MaxSelect: 5},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	_ = makeCol(dbmodels.ITEMS_TABLE,
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.TextField{Name: dbmodels.ITEMS_LOCATION_FIELD},
		&core.TextField{Name: dbmodels.ITEMS_OWNER_FIELD},
		&core.SelectField{Name: dbmodels.ITEMS_MEDIA_FIELD, Values: dbmodels.ITEM_TYPE_VALUES, MaxSelect: 5},
		&core.TextField{Name: dbmodels.ITEMS_CONDITION_FIELD},
		&core.TextField{Name: dbmodels.ITEMS_IDENTIFIER_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
	)

	for _, pair := range [][2]string{
		{dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE},
		{dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE},
	} {
		relCol, err := dbmodels.BasicRelationCollection(pb, pair[0], pair[1], dbmodels.AGENT_RELATIONS)
		if err != nil {
			t.Fatalf("build relation %v: %v", pair, err)
		}
		if err := pb.Save(relCol); err != nil {
			t.Fatalf("save relation %v: %v", pair, err)
		}
	}
	esCol, err := dbmodels.EntriesSeriesRelationCollection(pb)
	if err != nil {
		t.Fatalf("build R_entries_series: %v", err)
	}
	if err := pb.Save(esCol); err != nil {
		t.Fatalf("save R_entries_series: %v", err)
	}

	save := func(r *core.Record) {
		t.Helper()
		if err := pb.Save(r); err != nil {
			t.Fatalf("save record: %v", err)
		}
	}

	// Series (1 public, 1 ToDo)
	sPub := core.NewRecord(seriesCol)
	sPub.Set(dbmodels.MUSENALMID_FIELD, 1)
	sPub.Set(dbmodels.SERIES_TITLE_FIELD, "Göttinger Musenalmanach")
	sPub.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(sPub)

	sTodo := core.NewRecord(seriesCol)
	sTodo.Set(dbmodels.MUSENALMID_FIELD, 2)
	sTodo.Set(dbmodels.SERIES_TITLE_FIELD, "Interne Reihe")
	sTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	save(sTodo)

	// Agents: substring pair + ToDo agent + pseudonym
	agShort := core.NewRecord(agentsCol)
	agShort.Set(dbmodels.MUSENALMID_FIELD, 10)
	agShort.Set(dbmodels.AGENTS_NAME_FIELD, "Müller, Johann")
	agShort.Set(dbmodels.AGENTS_PSEUDONYMS_FIELD, "Filidor")
	agShort.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(agShort)

	agLong := core.NewRecord(agentsCol)
	agLong.Set(dbmodels.MUSENALMID_FIELD, 11)
	agLong.Set(dbmodels.AGENTS_NAME_FIELD, "Müller, Johann Friedrich")
	agLong.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(agLong)

	agTodo := core.NewRecord(agentsCol)
	agTodo.Set(dbmodels.MUSENALMID_FIELD, 12)
	agTodo.Set(dbmodels.AGENTS_NAME_FIELD, "Versteckt, Person")
	agTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	save(agTodo)

	// Entries: e1 (1796, public series + secondary ToDo series), e2 (no year, no series), eTodo (ToDo)
	e1 := core.NewRecord(entriesCol)
	e1.Set(dbmodels.MUSENALMID_FIELD, 101)
	e1.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musenalmanach 1796")
	e1.Set(dbmodels.TITLE_STMT_FIELD, "Musen-Almanach für 1796")
	e1.Set(dbmodels.REFERENCES_FIELD, "Goedeke 123")
	e1.Set(dbmodels.YEAR_FIELD, 1796)
	e1.Set(dbmodels.SERIES_TABLE, sPub.Id)
	e1.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(e1)

	e2 := core.NewRecord(entriesCol)
	e2.Set(dbmodels.MUSENALMID_FIELD, 102)
	e2.Set(dbmodels.PREFERRED_TITLE_FIELD, "Einzelband ohne Reihe")
	e2.Set(dbmodels.TITLE_STMT_FIELD, "Musen-Almanach ohne Jahr")
	e2.Set(dbmodels.YEAR_FIELD, 0)
	e2.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(e2)

	eTodo := core.NewRecord(entriesCol)
	eTodo.Set(dbmodels.MUSENALMID_FIELD, 103)
	eTodo.Set(dbmodels.PREFERRED_TITLE_FIELD, "Entwurf 1796")
	eTodo.Set(dbmodels.TITLE_STMT_FIELD, "Musen-Almanach Entwurf")
	eTodo.Set(dbmodels.YEAR_FIELD, 1796)
	eTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	save(eTodo)

	// Secondary ToDo series relation on e1
	esRelCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE))
	esRel := core.NewRecord(esRelCol)
	esRel.Set(dbmodels.ENTRIES_TABLE, e1.Id)
	esRel.Set(dbmodels.SERIES_TABLE, sTodo.Id)
	esRel.Set(dbmodels.RELATION_TYPE_FIELD, "Band")
	save(esRel)

	// Entry-Agent relations (e1 -> agShort + agTodo, e2 -> agLong)
	eaCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE))
	for _, pair := range [][2]string{{e1.Id, agShort.Id}, {e1.Id, agTodo.Id}, {e2.Id, agLong.Id}} {
		r := core.NewRecord(eaCol)
		r.Set(dbmodels.ENTRIES_TABLE, pair[0])
		r.Set(dbmodels.AGENTS_TABLE, pair[1])
		r.Set(dbmodels.RELATION_TYPE_FIELD, "Herausgeber:in")
		save(r)
	}

	// Contents: Graphik vs Graphik-Verzeichnis, graph. Anleitung vs graph. Strickanleitung, ToDo content, content under ToDo entry
	cGraphik := core.NewRecord(contentsCol)
	cGraphik.Set(dbmodels.MUSENALMID_FIELD, 1001)
	cGraphik.Set(dbmodels.PREFERRED_TITLE_FIELD, "Kupferstich 1")
	cGraphik.Set(dbmodels.TITLE_STMT_FIELD, "Frühlingsbild")
	cGraphik.Set(dbmodels.ENTRIES_TABLE, e1.Id)
	cGraphik.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"Graphik"})
	cGraphik.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(cGraphik)

	cGraphikVerz := core.NewRecord(contentsCol)
	cGraphikVerz.Set(dbmodels.MUSENALMID_FIELD, 1002)
	cGraphikVerz.Set(dbmodels.PREFERRED_TITLE_FIELD, "Verzeichnis der Kupfer")
	cGraphikVerz.Set(dbmodels.TITLE_STMT_FIELD, "Frühlingsbild Verzeichnis")
	cGraphikVerz.Set(dbmodels.ENTRIES_TABLE, e2.Id)
	cGraphikVerz.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"Graphik-Verzeichnis"})
	cGraphikVerz.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(cGraphikVerz)

	cAnleitung := core.NewRecord(contentsCol)
	cAnleitung.Set(dbmodels.MUSENALMID_FIELD, 1003)
	cAnleitung.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musterblatt")
	cAnleitung.Set(dbmodels.ENTRIES_TABLE, e1.Id)
	cAnleitung.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"graph. Anleitung"})
	cAnleitung.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(cAnleitung)

	cStrick := core.NewRecord(contentsCol)
	cStrick.Set(dbmodels.MUSENALMID_FIELD, 1004)
	cStrick.Set(dbmodels.PREFERRED_TITLE_FIELD, "Strickmuster")
	cStrick.Set(dbmodels.ENTRIES_TABLE, e1.Id)
	cStrick.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"graph. Strickanleitung"})
	cStrick.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(cStrick)

	cTodo := core.NewRecord(contentsCol)
	cTodo.Set(dbmodels.MUSENALMID_FIELD, 1005)
	cTodo.Set(dbmodels.PREFERRED_TITLE_FIELD, "Unveröffentlicht")
	cTodo.Set(dbmodels.TITLE_STMT_FIELD, "Frühlingsbild ToDo")
	cTodo.Set(dbmodels.ENTRIES_TABLE, e1.Id)
	cTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	save(cTodo)

	cUnderTodoEntry := core.NewRecord(contentsCol)
	cUnderTodoEntry.Set(dbmodels.MUSENALMID_FIELD, 1006)
	cUnderTodoEntry.Set(dbmodels.PREFERRED_TITLE_FIELD, "Im Entwurf")
	cUnderTodoEntry.Set(dbmodels.TITLE_STMT_FIELD, "Frühlingsbild Entwurf")
	cUnderTodoEntry.Set(dbmodels.ENTRIES_TABLE, eTodo.Id)
	cUnderTodoEntry.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	save(cUnderTodoEntry)

	caCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))
	for _, pair := range [][2]string{{cGraphik.Id, agShort.Id}, {cGraphikVerz.Id, agLong.Id}} {
		r := core.NewRecord(caCol)
		r.Set(dbmodels.CONTENTS_TABLE, pair[0])
		r.Set(dbmodels.AGENTS_TABLE, pair[1])
		r.Set(dbmodels.RELATION_TYPE_FIELD, "Autor:in")
		save(r)
	}

	if err := imports.RebuildFTSFromScratchSync(pb); err != nil {
		t.Fatalf("RebuildFTSFromScratchSync: %v", err)
	}

	musenalmApp := musapp.New(musapp.Config{DisableWatchers: true})
	musenalmApp.PB = pb

	// Bände 1: ?q=Musen without checkboxes defaults to all public fields (does NOT return 0).
	resB, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters: Parameters{Collection: "baende", Query: "Musen"},
		Page:       1,
	})
	if err != nil || resB.Count() != 2 {
		t.Fatalf("expected 2 public entries for ?q=Musen without checkboxes, got count=%d err=%v", resB.Count(), err)
	}

	// Bände 2: random PocketBase ID substring must NOT match (id is UNINDEXED).
	resID, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters: Parameters{Collection: "baende", Query: e1.Id[:6]},
		Page:       1,
	})
	if err != nil || resID.Count() != 0 {
		t.Fatalf("expected 0 hits when searching random record ID %q, got %d err=%v", e1.Id[:6], resID.Count(), err)
	}

	// Bände 3: refsstring extended search works.
	resRefs, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters: Parameters{Collection: "baende", Extended: true},
		RefsString: "Goedeke 123",
		Page:       1,
	})
	if err != nil || resRefs.Count() != 1 || resRefs.Entries[e1.Id] == nil {
		t.Fatalf("expected e1 via RefsString, got count=%d err=%v", resRefs.Count(), err)
	}

	// Bände 4: Leading NOT in PersonsString + positive TitleString excludes (does NOT invert!).
	resNot, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters:    Parameters{Collection: "baende", Extended: true},
		PersonsString: "-Friedrich",
		TitleString:   "Musen",
		Page:          1,
	})
	if err != nil || resNot.Count() != 1 || resNot.Entries[e1.Id] == nil {
		t.Fatalf("expected only e1 when excluding Friedrich, got entries=%v err=%v", resNot.Entries, err)
	}

	// Bände 5: ToDo agent must NOT match public search.
	resTodoAg, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters:    Parameters{Collection: "baende", Extended: true},
		PersonsString: "Versteckt",
		Page:          1,
	})
	if err != nil || resTodoAg.Count() != 0 {
		t.Fatalf("expected 0 hits for ToDo agent on public /suche/baende, got %d err=%v", resTodoAg.Count(), err)
	}

	// Bände 6: sort=series hides ToDo secondary series, includes series-less e2 under "", and counts 1 public series.
	resSeries, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters: Parameters{Collection: "baende", Query: "Musen"},
		Sort:       "series",
		Page:       1,
	})
	if err != nil {
		t.Fatalf("sort=series error: %v", err)
	}
	if resSeries.SeriesCount() != 1 {
		t.Fatalf("expected SeriesCount=1 (public preferred only), got %d", resSeries.SeriesCount())
	}
	if _, leaked := resSeries.OrderedSeriesEntries[sTodo.Id]; leaked {
		t.Fatalf("ToDo secondary series leaked into sort=series hits")
	}
	if len(resSeries.OrderedSeriesEntries[""]) != 1 || resSeries.OrderedSeriesEntries[""][0].Id != e2.Id {
		t.Fatalf("expected series-less entry e2 under '' group, got %#v", resSeries.OrderedSeriesEntries[""])
	}

	// Bände 7: Short-only query ("öl") returns empty result cleanly (no 404 ErrNoQuery).
	resShort, err := NewSearchBaende(musenalmApp, SearchParameters{
		Parameters: Parameters{Collection: "baende", Query: "öl"},
		Page:       1,
	})
	if err != nil || resShort.Count() != 0 {
		t.Fatalf("expected clean empty result for short query 'öl', got count=%d err=%v", resShort.Count(), err)
	}

	// Beiträge 1: Year search finds contributions via parent entry's year 1796 (excluding ToDo entry/content).
	resYear, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Extended: true},
		YearString: "1796",
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resYear.Count() != 3 {
		t.Fatalf("expected 3 public contents in 1796 (cGraphik, cAnleitung, cStrick), got count=%d err=%v", resYear.Count(), err)
	}

	// Beiträge 2: Exact TypeString "Graphik" must NOT match "Graphik-Verzeichnis".
	resType, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Extended: true},
		TypeString: "Graphik",
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resType.Count() != 1 || resType.Contents[e1.Id][0].Id != cGraphik.Id {
		t.Fatalf("expected only cGraphik for TypeString=Graphik, got count=%d contents=%v err=%v", resType.Count(), resType.Contents, err)
	}

	// Beiträge 3: Exact TypeString "graph. Anleitung" must NOT match "graph. Strickanleitung".
	resAnl, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Extended: true},
		TypeString: "graph. Anleitung",
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resAnl.Count() != 1 || resAnl.Contents[e1.Id][0].Id != cAnleitung.Id {
		t.Fatalf("expected only cAnleitung for TypeString='graph. Anleitung', got count=%d err=%v", resAnl.Count(), err)
	}

	// Beiträge 4: Exact agentfilter "Müller, Johann" must NOT match "Müller, Johann Friedrich".
	resAg, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Query: "Frühlingsbild"},
		Page:       1,
	}, BeitraegeFilterParameters{Agent: "Müller, Johann"})
	if err != nil || resAg.Count() != 1 || resAg.Contents[e1.Id][0].Id != cGraphik.Id {
		t.Fatalf("expected only cGraphik for exact agentfilter 'Müller, Johann', got count=%d err=%v", resAg.Count(), err)
	}

	// Beiträge 5: yearfilter="0" matches only entry without year (e2 / cGraphikVerz).
	resNoYear, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Query: "Frühlingsbild"},
		Page:       1,
	}, BeitraegeFilterParameters{Year: "0"})
	if err != nil || resNoYear.Count() != 1 || resNoYear.Contents[e2.Id][0].Id != cGraphikVerz.Id {
		t.Fatalf("expected only cGraphikVerz for yearfilter=0, got count=%d err=%v", resNoYear.Count(), err)
	}

	// Beiträge 6: Contents under ToDo entry must NOT inflate Count().
	resAllF, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Query: "Frühlingsbild"},
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resAllF.Count() != 2 {
		t.Fatalf("expected Count()=2 (excluding ToDo content & ToDo parent entry), got %d err=%v", resAllF.Count(), err)
	}

	// Beiträge 7: AlmString for ToDo content returns empty (no leakage).
	resAlmTodo, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege"},
		AlmString:  "1005",
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resAlmTodo.Count() != 0 {
		t.Fatalf("expected 0 results for ToDo AlmString=1005, got %d err=%v", resAlmTodo.Count(), err)
	}

	// Beiträge 8: Pseudonym search ("Filidor") matches agShort's contribution.
	resPseudo, err := NewSearchBeitraege(pb, SearchParameters{
		Parameters: Parameters{Collection: "beitraege", Query: "Filidor"},
		Persons:    true,
		Page:       1,
	}, BeitraegeFilterParameters{})
	if err != nil || resPseudo.Count() != 1 || resPseudo.Contents[e1.Id][0].Id != cGraphik.Id {
		t.Fatalf("expected cGraphik via agent pseudonym Filidor, got count=%d err=%v", resPseudo.Count(), err)
	}
}
