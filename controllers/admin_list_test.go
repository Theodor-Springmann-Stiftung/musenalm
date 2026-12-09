package controllers

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestAdminListPagesQueriesAndTemplates(t *testing.T) {
	testApp := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := testApp.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	placesCol := core.NewBaseCollection(dbmodels.PLACES_TABLE)
	placesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PLACES_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.PLACES_PSEUDONYMS_FIELD},
		&core.BoolField{Name: dbmodels.PLACES_FICTIONAL_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITOR_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	if err := testApp.Save(placesCol); err != nil {
		t.Fatalf("save places: %v", err)
	}

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_PROFESSION_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.BoolField{Name: dbmodels.AGENTS_CORP_FIELD},
		&core.BoolField{Name: dbmodels.AGENTS_FICTIONAL_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITOR_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	if err := testApp.Save(agentsCol); err != nil {
		t.Fatalf("save agents: %v", err)
	}

	seriesCol := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	seriesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.SERIES_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.SERIES_FREQUENCY_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITOR_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	if err := testApp.Save(seriesCol); err != nil {
		t.Fatalf("save series: %v", err)
	}

	entriesCol := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	entriesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.TITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.SUBTITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.RESPONSIBILITY_STMT_FIELD},
		&core.TextField{Name: dbmodels.PLACE_STMT_FIELD},
		&core.TextField{Name: dbmodels.PUBLICATION_STMT_FIELD},
		&core.TextField{Name: dbmodels.EDITION_FIELD},
		&core.TextField{Name: dbmodels.EXTENT_FIELD},
		&core.TextField{Name: dbmodels.DIMENSIONS_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.RelationField{Name: dbmodels.PLACES_TABLE, CollectionId: placesCol.Id, MaxSelect: 20},
		&core.RelationField{Name: dbmodels.SERIES_TABLE, CollectionId: seriesCol.Id, MaxSelect: 1},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITOR_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	if err := testApp.Save(entriesCol); err != nil {
		t.Fatalf("save entries: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentsCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.TITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.SUBTITLE_STMT_FIELD},
		&core.TextField{Name: dbmodels.INCIPIT_STMT_FIELD},
		&core.TextField{Name: dbmodels.RESPONSIBILITY_STMT_FIELD},
		&core.TextField{Name: dbmodels.EXTENT_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.NumberField{Name: dbmodels.NUMBERING_FIELD},
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.SelectField{Name: dbmodels.MUSENALM_INHALTE_TYPE_FIELD, Values: dbmodels.MUSENALM_TYPE_VALUES, MaxSelect: len(dbmodels.MUSENALM_TYPE_VALUES)},
		&core.FileField{Name: dbmodels.SCAN_FIELD, MaxSelect: 10},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITOR_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	if err := testApp.Save(contentsCol); err != nil {
		t.Fatalf("save contents: %v", err)
	}

	itemsCol := core.NewBaseCollection(dbmodels.ITEMS_TABLE)
	itemsCol.Fields = core.NewFieldsList(
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.TextField{Name: dbmodels.ITEMS_OWNER_FIELD},
		&core.TextField{Name: dbmodels.ITEMS_IDENTIFIER_FIELD},
		&core.TextField{Name: dbmodels.ITEMS_LOCATION_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.BoolField{Name: dbmodels.ITEMS_PUBLIC_FIELD},
		&core.SelectField{Name: dbmodels.ITEMS_MEDIA_FIELD, Values: dbmodels.ITEM_TYPE_VALUES, MaxSelect: len(dbmodels.ITEM_TYPE_VALUES)},
	)
	if err := testApp.Save(itemsCol); err != nil {
		t.Fatalf("save items: %v", err)
	}

	for _, pair := range [][2]string{
		{dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE},
		{dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE},
	} {
		relCol, err := dbmodels.BasicRelationCollection(testApp, pair[0], pair[1], dbmodels.AGENT_RELATIONS)
		if err != nil {
			t.Fatalf("build relation %v: %v", pair, err)
		}
		if err := testApp.Save(relCol); err != nil {
			t.Fatalf("save relation %v: %v", pair, err)
		}
	}
	esCol, err := dbmodels.EntriesSeriesRelationCollection(testApp)
	if err != nil {
		t.Fatalf("build R_entries_series: %v", err)
	}
	if err := testApp.Save(esCol); err != nil {
		t.Fatalf("save R_entries_series: %v", err)
	}

	for _, fts := range []struct {
		table  string
		fields []string
	}{
		{dbmodels.AGENTS_TABLE, dbmodels.AGENTS_FTS5_FIELDS},
		{dbmodels.PLACES_TABLE, dbmodels.PLACES_FTS5_FIELDS},
		{dbmodels.SERIES_TABLE, dbmodels.SERIES_FTS5_FIELDS},
		{dbmodels.ITEMS_TABLE, dbmodels.ITEMS_FTS5_FIELDS},
		{dbmodels.ENTRIES_TABLE, dbmodels.ENTRIES_FTS5_FIELDS},
		{dbmodels.CONTENTS_TABLE, dbmodels.CONTENTS_FTS5_FIELDS},
	} {
		q := dbmodels.CreateFTS5TableQuery(fts.table, fts.fields...)
		if _, err := testApp.DB().NewQuery(q).Execute(); err != nil {
			t.Fatalf("create fts5 %s: %v", fts.table, err)
		}
	}

	place := core.NewRecord(placesCol)
	place.Set(dbmodels.MUSENALMID_FIELD, 1)
	place.Set(dbmodels.PLACES_NAME_FIELD, "Leipzig")
	place.Set(dbmodels.EDITSTATE_FIELD, dbmodels.EDITORSTATE_VALUES[3])
	if err := testApp.Save(place); err != nil {
		t.Fatalf("save place: %v", err)
	}

	agent := core.NewRecord(agentsCol)
	agent.Set(dbmodels.MUSENALMID_FIELD, 10)
	agent.Set(dbmodels.AGENTS_NAME_FIELD, "Schiller, Friedrich")
	agent.Set(dbmodels.AGENTS_PROFESSION_FIELD, "Dichter")
	agent.Set(dbmodels.EDITSTATE_FIELD, dbmodels.EDITORSTATE_VALUES[3])
	if err := testApp.Save(agent); err != nil {
		t.Fatalf("save agent: %v", err)
	}

	series := core.NewRecord(seriesCol)
	series.Set(dbmodels.MUSENALMID_FIELD, 20)
	series.Set(dbmodels.SERIES_TITLE_FIELD, "Musen-Almanach")
	series.Set(dbmodels.EDITSTATE_FIELD, dbmodels.EDITORSTATE_VALUES[3])
	if err := testApp.Save(series); err != nil {
		t.Fatalf("save series: %v", err)
	}

	entry := core.NewRecord(entriesCol)
	entry.Set(dbmodels.MUSENALMID_FIELD, 100)
	entry.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musen-Almanach 1796")
	entry.Set(dbmodels.YEAR_FIELD, 1796)
	entry.Set(dbmodels.PLACES_TABLE, []string{place.Id})
	entry.Set(dbmodels.EDITSTATE_FIELD, dbmodels.EDITORSTATE_VALUES[3])
	if err := testApp.Save(entry); err != nil {
		t.Fatalf("save entry: %v", err)
	}

	content := core.NewRecord(contentsCol)
	content.Set(dbmodels.MUSENALMID_FIELD, 1001)
	content.Set(dbmodels.PREFERRED_TITLE_FIELD, "Gedicht")
	content.Set(dbmodels.TITLE_STMT_FIELD, "An die Freude")
	content.Set(dbmodels.ENTRIES_TABLE, entry.Id)
	content.Set(dbmodels.NUMBERING_FIELD, 1)
	content.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"Gedicht/Lied"})
	content.Set(dbmodels.EDITSTATE_FIELD, dbmodels.EDITORSTATE_VALUES[3])
	if err := testApp.Save(content); err != nil {
		t.Fatalf("save content: %v", err)
	}

	esRelCol, _ := testApp.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE))
	esRel := core.NewRecord(esRelCol)
	esRel.Set(dbmodels.ENTRIES_TABLE, entry.Id)
	esRel.Set(dbmodels.SERIES_TABLE, series.Id)
	esRel.Set(dbmodels.RELATION_TYPE_FIELD, "Band")
	if err := testApp.Save(esRel); err != nil {
		t.Fatalf("save R_entries_series: %v", err)
	}

	eaRelCol, _ := testApp.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE))
	eaRel := core.NewRecord(eaRelCol)
	eaRel.Set(dbmodels.ENTRIES_TABLE, entry.Id)
	eaRel.Set(dbmodels.AGENTS_TABLE, agent.Id)
	eaRel.Set(dbmodels.RELATION_TYPE_FIELD, dbmodels.AGENT_RELATIONS[0])
	if err := testApp.Save(eaRel); err != nil {
		t.Fatalf("save R_entries_agents: %v", err)
	}

	caRelCol, _ := testApp.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))
	caRel := core.NewRecord(caRelCol)
	caRel.Set(dbmodels.CONTENTS_TABLE, content.Id)
	caRel.Set(dbmodels.AGENTS_TABLE, agent.Id)
	caRel.Set(dbmodels.RELATION_TYPE_FIELD, dbmodels.AGENT_RELATIONS[0])
	if err := testApp.Save(caRel); err != nil {
		t.Fatalf("save R_contents_agents: %v", err)
	}

	musenalmApp := musapp.New(musapp.Config{DisableWatchers: true})
	musenalmApp.PB = testApp

	var layoutsFS fs.FS = os.DirFS("../views/layouts")
	var routesFS fs.FS = os.DirFS("../views/routes")
	engine := templating.NewEngine(&layoutsFS, &routesFS)
	engine.AddFunc("data", func(string) any { return "{}" })
	engine.AddFunc("dataPrefix", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("html", func(string) any { return "" })
	engine.AddFunc("htmlPrefix", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("help", func(string, ...string) string { return "" })
	engine.AddFunc("helpOr", func(_, _, fallback string) string { return fallback })
	engine.AddFunc("pageMeta", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("pageMetaField", func(string, string) string { return "" })
	engine.AddFunc("pageHtml", func(string, ...string) string { return "" })
	engine.AddFunc("imagePath", func(string, ...bool) string { return "" })
	engine.AddFunc("agentDisplay", func(id string) *musapp.AgentDisplay { return musenalmApp.GetAgentDisplay(id) })
	engine.AddFunc("seriesDisplay", func(id string) *musapp.SeriesDisplay { return musenalmApp.GetSeriesDisplay(id) })
	engine.AddFunc("placeDisplay", func(id string) *musapp.PlaceDisplay { return musenalmApp.GetPlaceDisplay(id) })
	engine.AddFunc("entryDisplay", func(id string) *musapp.EntryDisplay { return musenalmApp.GetEntryDisplay(id) })
	engine.AddFunc("contentDisplay", func(id string) *musapp.ContentDisplay { return &musapp.ContentDisplay{ID: id, Title: id} })
	engine.Load()

	makeReq := func(rawURL string) (*core.RequestEvent, *templating.Request) {
		e := &core.RequestEvent{}
		e.Request = httptest.NewRequest(http.MethodGet, rawURL, nil)
		e.Response = httptest.NewRecorder()
		e.Set("user", &dbmodels.FixedUser{Role: "Admin", Name: "Tester"})
		e.Set("session", &dbmodels.FixedSession{Token: "csrf-test"})
		return e, templating.NewRequest(e)
	}

	renderTemplate := func(name string, data map[string]any) {
		t.Helper()
		data["request"] = map[string]any{
			"query":   "",
			"user":    &dbmodels.FixedUser{Role: "Admin", Name: "Tester"},
			"session": &dbmodels.FixedSession{Token: "csrf-test"},
		}
		var buf bytes.Buffer
		if err := engine.Render(&buf, name, data, pagemodels.LAYOUT_FRAGMENT); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
	}

	// 1. /admin/baende/
	baendePage := &BaendePage{}
	for _, q := range []string{
		"/admin/baende/",
		"/admin/baende/?sort=linked_places",
		"/admin/baende/?search=1796",
		"/admin/baende/?status=Edited&place=" + place.Id,
	} {
		e, req := makeReq(q)
		data, err := baendePage.buildResultData(testApp, musenalmApp, e, req, true, true)
		if err != nil {
			t.Fatalf("baende %s: %v", q, err)
		}
		renderTemplate(TEMPLATE_BAENDE, data)
		renderTemplate(TEMPLATE_BAENDE_MORE, data)
	}
	for _, kind := range []string{"year", "place", "series", "person", "user"} {
		opt, err := buildBaendeLazyFilterData(musenalmApp, kind)
		if err != nil {
			t.Fatalf("baende filter %s: %v", kind, err)
		}
		renderTemplate(TEMPLATE_BAENDE_FILTERS, map[string]any{
			"Kind": opt.Kind, "Title": opt.Title, "Placeholder": opt.Placeholder, "SpinnerID": opt.SpinnerID, "Options": opt.Options,
		})
	}

	// 2. /admin/reihen/
	reihenPage := &ReihenAdminPage{}
	for _, q := range []string{
		"/admin/reihen/",
		"/admin/reihen/?sort=nr&order=desc",
		"/admin/reihen/?sort=updated&order=desc",
		"/admin/reihen/?letter=M&status=Edited",
		"/admin/reihen/?search=Musen",
		"/admin/reihen/?place=" + place.Id + "&person=" + agent.Id + "&year=1796",
	} {
		e, req := makeReq(q)
		data, err := reihenPage.buildResultData(testApp, musenalmApp, e, req, true, true)
		if err != nil {
			t.Fatalf("reihen %s: %v", q, err)
		}
		renderTemplate(TEMPLATE_REIHEN_ADMIN, data)
		renderTemplate(TEMPLATE_REIHEN_ADMIN_MORE, data)
	}
	for _, kind := range []string{"year", "place", "person"} {
		opt, err := buildAdminReihenLazyFilterData(testApp, musenalmApp, kind)
		if err != nil {
			t.Fatalf("reihen filter %s: %v", kind, err)
		}
		renderTemplate(TEMPLATE_REIHEN_ADMIN_FILTERS, map[string]any{
			"Kind": opt.Kind, "Title": opt.Title, "Placeholder": opt.Placeholder, "SpinnerID": opt.SpinnerID, "Options": opt.Options,
		})
	}

	// 3. /admin/beitraege/
	beitraegePage := &BeitraegeAdminPage{}
	for _, q := range []string{
		"/admin/beitraege/",
		"/admin/beitraege/?status=Edited",
		"/admin/beitraege/?person=" + agent.Id + "&type=Gedicht%2FLied&scans=without",
		"/admin/beitraege/?search=Freude",
	} {
		e, req := makeReq(q)
		data, err := beitraegePage.buildResultData(testApp, musenalmApp, e, req, true, true)
		if err != nil {
			t.Fatalf("beitraege %s: %v", q, err)
		}
		renderTemplate(TEMPLATE_BEITRAEGE_ADMIN, data)
		renderTemplate(TEMPLATE_BEITRAEGE_MORE, data)
	}
	for _, kind := range []string{"entry", "year", "person", "type", "status"} {
		opt, err := buildBeitraegeLazyFilterData(testApp, musenalmApp, kind)
		if err != nil {
			t.Fatalf("beitraege filter %s: %v", kind, err)
		}
		renderTemplate(TEMPLATE_BEITRAEGE_FILTERS, map[string]any{
			"Kind": opt.Kind, "Title": opt.Title, "Placeholder": opt.Placeholder, "SpinnerID": opt.SpinnerID, "Options": opt.Options,
		})
	}

	// 4. /admin/personen/
	personenPage := &PersonenAdminPage{}
	for _, q := range []string{
		"/admin/personen/",
		"/admin/personen/?letter=S&status=Edited&profession=Dichter",
		"/admin/personen/?search=Schiller",
	} {
		e, req := makeReq(q)
		data, err := personenPage.buildResultData(testApp, musenalmApp, e, req, true, true)
		if err != nil {
			t.Fatalf("personen %s: %v", q, err)
		}
		renderTemplate(TEMPLATE_PERSONEN_ADMIN, data)
		renderTemplate(TEMPLATE_PERSONEN_ADMIN_RESULTS, data)
		renderTemplate(TEMPLATE_PERSONEN_ADMIN_MORE, data)
	}

	// 5. /admin/orte/
	ortePage := &OrtePage{}
	for _, q := range []string{
		"/admin/orte/",
		"/admin/orte/?letter=L&status=Edited",
		"/admin/orte/?search=Leipzig",
	} {
		e, req := makeReq(q)
		data, err := ortePage.buildResultData(testApp, musenalmApp, e, req, true, true)
		if err != nil {
			t.Fatalf("orte %s: %v", q, err)
		}
		renderTemplate(TEMPLATE_ORTE, data)
		renderTemplate(TEMPLATE_ORTE_MORE, data)
	}
}
