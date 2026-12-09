package app

import (
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestBuildReihenCommonCacheFiltersEntryAgentsAndToDoRecords(t *testing.T) {
	testApp, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	defer testApp.Cleanup()

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.BoolField{Name: dbmodels.AGENTS_CORP_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(agentsCol); err != nil {
		t.Fatalf("save agents collection: %v", err)
	}

	placesCol := core.NewBaseCollection(dbmodels.PLACES_TABLE)
	placesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PLACES_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(placesCol); err != nil {
		t.Fatalf("save places collection: %v", err)
	}

	seriesCol := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	seriesCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(seriesCol); err != nil {
		t.Fatalf("save series collection: %v", err)
	}

	entriesCol := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	entriesCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(entriesCol); err != nil {
		t.Fatalf("save entries collection: %v", err)
	}

	relCol, err := dbmodels.BasicRelationCollection(testApp, dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE, dbmodels.AGENT_RELATIONS)
	if err != nil {
		t.Fatalf("build R_entries_agents: %v", err)
	}
	if err := testApp.Save(relCol); err != nil {
		t.Fatalf("save R_entries_agents: %v", err)
	}

	makeAgent := func(id int, name string, corp bool, bio, state string) *core.Record {
		rec := core.NewRecord(agentsCol)
		rec.Set(dbmodels.MUSENALMID_FIELD, id)
		rec.Set(dbmodels.AGENTS_NAME_FIELD, name)
		rec.Set(dbmodels.AGENTS_CORP_FIELD, corp)
		rec.Set(dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD, bio)
		rec.Set(dbmodels.EDITSTATE_FIELD, state)
		if err := testApp.Save(rec); err != nil {
			t.Fatalf("save agent %s: %v", name, err)
		}
		return rec
	}

	aEditor := makeAgent(10, "Schiller, Friedrich", false, "1759-1805", "Edited")
	aCorp := makeAgent(20, "Cotta", true, "ignored", "Edited")
	aTodo := makeAgent(30, "Hidden Editor", false, "", "ToDo")
	_ = makeAgent(40, "Content Only Author", false, "1780-1840", "Edited") // never linked to an entry

	entry := core.NewRecord(entriesCol)
	entry.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musenalmanach 1797")
	entry.Set(dbmodels.YEAR_FIELD, 1797)
	entry.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := testApp.Save(entry); err != nil {
		t.Fatalf("save entry: %v", err)
	}
	entryTodo := core.NewRecord(entriesCol)
	entryTodo.Set(dbmodels.PREFERRED_TITLE_FIELD, "Hidden Entry")
	entryTodo.Set(dbmodels.YEAR_FIELD, 1899)
	entryTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	if err := testApp.Save(entryTodo); err != nil {
		t.Fatalf("save todo entry: %v", err)
	}

	for _, ag := range []*core.Record{aEditor, aCorp, aTodo} {
		rel := core.NewRecord(relCol)
		rel.Set(dbmodels.ENTRIES_TABLE, entry.Id)
		rel.Set(dbmodels.AGENTS_TABLE, ag.Id)
		rel.Set(dbmodels.RELATION_TYPE_FIELD, "Herausgeber:in")
		if err := testApp.Save(rel); err != nil {
			t.Fatalf("save R_entries_agents: %v", err)
		}
	}

	for _, p := range []struct {
		id    int
		name  string
		state string
	}{
		{1, "Zürich", "Edited"},
		{2, "Augsburg", "Edited"},
		{3, "HiddenCity", "ToDo"},
	} {
		rec := core.NewRecord(placesCol)
		rec.Set(dbmodels.MUSENALMID_FIELD, p.id)
		rec.Set(dbmodels.PLACES_NAME_FIELD, p.name)
		rec.Set(dbmodels.EDITSTATE_FIELD, p.state)
		if err := testApp.Save(rec); err != nil {
			t.Fatalf("save place: %v", err)
		}
	}

	for _, s := range []struct {
		title string
		state string
	}{
		{"Musenalmanach", "Edited"},
		{"Almanach", "Edited"},
		{"Zukunft", "ToDo"},
	} {
		rec := core.NewRecord(seriesCol)
		rec.Set(dbmodels.SERIES_TITLE_FIELD, s.title)
		rec.Set(dbmodels.EDITSTATE_FIELD, s.state)
		if err := testApp.Save(rec); err != nil {
			t.Fatalf("save series: %v", err)
		}
	}

	cache, err := buildReihenCommonCache(testApp)
	if err != nil {
		t.Fatalf("buildReihenCommonCache: %v", err)
	}

	// Only entry-linked non-ToDo agents, sorted by German collation
	if len(cache.Agents) != 2 {
		t.Fatalf("expected 2 entry-linked visible agents, got %d: %#v", len(cache.Agents), cache.Agents)
	}
	if cache.Agents[0].Name != "Cotta" || !cache.Agents[0].CorporateBody || cache.Agents[0].BiographicalData != "" {
		t.Fatalf("unexpected first agent: %#v", cache.Agents[0])
	}
	if cache.Agents[1].Name != "Schiller, Friedrich" || cache.Agents[1].MusenalmID != 10 || cache.Agents[1].BiographicalData != "1759-1805" {
		t.Fatalf("unexpected second agent: %#v", cache.Agents[1])
	}

	// Only non-ToDo places, sorted
	if len(cache.Places) != 2 || cache.Places[0].Name != "Augsburg" || cache.Places[1].Name != "Zürich" {
		t.Fatalf("unexpected places: %#v", cache.Places)
	}

	// Only non-ToDo letters
	if len(cache.Letters) != 2 || cache.Letters[0] != "A" || cache.Letters[1] != "M" {
		t.Fatalf("unexpected letters: %#v", cache.Letters)
	}

	// Only non-ToDo years
	if len(cache.Years) != 1 || cache.Years[0] != 1797 {
		t.Fatalf("unexpected years: %#v", cache.Years)
	}
}

func TestNewOrderedIDsCacheBuildsRanks(t *testing.T) {
	cache := newOrderedIDsCache([]string{"s3", "s1", "s2"})
	if cache.Ranks["s3"] != 0 || cache.Ranks["s1"] != 1 || cache.Ranks["s2"] != 2 {
		t.Fatalf("unexpected ranks: %#v", cache.Ranks)
	}
}
