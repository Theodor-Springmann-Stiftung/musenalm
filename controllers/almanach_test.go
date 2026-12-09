package controllers

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestNewAlmanachPublicResultLoadsInlineAndExcludesToDo(t *testing.T) {
	testApp, err := tests.NewTestApp()
	if err != nil {
		t.Fatalf("NewTestApp: %v", err)
	}
	defer testApp.Cleanup()

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(agentsCol); err != nil {
		t.Fatalf("save agents: %v", err)
	}

	seriesCol := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	seriesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(seriesCol); err != nil {
		t.Fatalf("save series: %v", err)
	}

	entriesCol := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	entriesCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(entriesCol); err != nil {
		t.Fatalf("save entries: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentsCol.Fields = core.NewFieldsList(
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.TITLE_STMT_FIELD},
		&core.NumberField{Name: dbmodels.NUMBERING_FIELD},
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.SelectField{Name: dbmodels.MUSENALM_INHALTE_TYPE_FIELD, Values: dbmodels.MUSENALM_TYPE_VALUES, MaxSelect: len(dbmodels.MUSENALM_TYPE_VALUES)},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	if err := testApp.Save(contentsCol); err != nil {
		t.Fatalf("save contents: %v", err)
	}

	itemsCol := core.NewBaseCollection(dbmodels.ITEMS_TABLE)
	itemsCol.Fields = core.NewFieldsList(
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.BoolField{Name: dbmodels.ITEMS_PUBLIC_FIELD},
		&core.SelectField{Name: dbmodels.ITEMS_MEDIA_FIELD, Values: dbmodels.ITEM_TYPE_VALUES, MaxSelect: len(dbmodels.ITEM_TYPE_VALUES)},
		&core.TextField{Name: dbmodels.ITEMS_OWNER_FIELD},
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

	makeEntry := func(mid int, title string, year int) *core.Record {
		rec := core.NewRecord(entriesCol)
		rec.Set(dbmodels.MUSENALMID_FIELD, mid)
		rec.Set(dbmodels.PREFERRED_TITLE_FIELD, title)
		rec.Set(dbmodels.YEAR_FIELD, year)
		rec.Set(dbmodels.EDITSTATE_FIELD, "Edited")
		if err := testApp.Save(rec); err != nil {
			t.Fatalf("save entry %s: %v", title, err)
		}
		return rec
	}

	ePrev := makeEntry(1, "Almanach 1790", 1790)
	eCurr := makeEntry(2, "Musenalmanach 1797", 1797)
	eNext := makeEntry(3, "Taschenbuch 1800", 1800)

	// Force sorted entries cache rebuild for this test DB
	musapp.InvalidateSortedEntriesCache(testApp)
	if _, err := musapp.GetSortedEntries(testApp); err != nil {
		t.Fatalf("GetSortedEntries: %v", err)
	}

	aPublic := core.NewRecord(agentsCol)
	aPublic.Set(dbmodels.MUSENALMID_FIELD, 10)
	aPublic.Set(dbmodels.AGENTS_NAME_FIELD, "Goethe")
	aPublic.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := testApp.Save(aPublic); err != nil {
		t.Fatalf("save public agent: %v", err)
	}

	aTodo := core.NewRecord(agentsCol)
	aTodo.Set(dbmodels.MUSENALMID_FIELD, 11)
	aTodo.Set(dbmodels.AGENTS_NAME_FIELD, "Hidden Agent")
	aTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	if err := testApp.Save(aTodo); err != nil {
		t.Fatalf("save todo agent: %v", err)
	}

	cPublic := core.NewRecord(contentsCol)
	cPublic.Set(dbmodels.MUSENALMID_FIELD, 101)
	cPublic.Set(dbmodels.PREFERRED_TITLE_FIELD, "Gedicht 1")
	cPublic.Set(dbmodels.TITLE_STMT_FIELD, "Gedicht 1")
	cPublic.Set(dbmodels.NUMBERING_FIELD, 1)
	cPublic.Set(dbmodels.ENTRIES_TABLE, eCurr.Id)
	cPublic.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"Gedicht/Lied"})
	cPublic.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := testApp.Save(cPublic); err != nil {
		t.Fatalf("save public content: %v", err)
	}

	cTodo := core.NewRecord(contentsCol)
	cTodo.Set(dbmodels.MUSENALMID_FIELD, 102)
	cTodo.Set(dbmodels.PREFERRED_TITLE_FIELD, "Hidden Content")
	cTodo.Set(dbmodels.NUMBERING_FIELD, 2)
	cTodo.Set(dbmodels.ENTRIES_TABLE, eCurr.Id)
	cTodo.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, []string{"Prosa"})
	cTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	if err := testApp.Save(cTodo); err != nil {
		t.Fatalf("save todo content: %v", err)
	}

	// Add public and non-public items with empty Media slice to verify safe rendering
	for _, pub := range []bool{true, false} {
		it := core.NewRecord(itemsCol)
		it.Set(dbmodels.ENTRIES_TABLE, eCurr.Id)
		it.Set(dbmodels.ITEMS_PUBLIC_FIELD, pub)
		it.Set(dbmodels.ITEMS_OWNER_FIELD, "Testbibliothek")
		if err := testApp.Save(it); err != nil {
			t.Fatalf("save item (public=%v): %v", pub, err)
		}
	}

	rcaCol, err := testApp.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))
	if err != nil {
		t.Fatalf("find R_contents_agents: %v", err)
	}
	for _, ag := range []*core.Record{aPublic, aTodo} {
		rel := core.NewRecord(rcaCol)
		rel.Set(dbmodels.CONTENTS_TABLE, cPublic.Id)
		rel.Set(dbmodels.AGENTS_TABLE, ag.Id)
		rel.Set(dbmodels.RELATION_TYPE_FIELD, "Autor:in")
		if err := testApp.Save(rel); err != nil {
			t.Fatalf("save R_contents_agents: %v", err)
		}
	}

	res, err := NewAlmanachPublicResult(testApp, "2", BeitraegeFilterParameters{})
	if err != nil {
		t.Fatalf("NewAlmanachPublicResult: %v", err)
	}
	if !res.HasContents || len(res.Contents) != 1 || res.Contents[0].Id != cPublic.Id {
		t.Fatalf("expected 1 public content, got has=%v len=%d", res.HasContents, len(res.Contents))
	}
	if len(res.ContentsAgents[cPublic.Id]) != 1 || res.ContentsAgents[cPublic.Id][0].Agent() != aPublic.Id {
		t.Fatalf("expected only public agent relation, got %#v", res.ContentsAgents[cPublic.Id])
	}
	if res.PrevByTitle == nil || res.PrevByTitle.Id != ePrev.Id {
		t.Fatalf("expected PrevByTitle=%s, got %#v", ePrev.Id, res.PrevByTitle)
	}
	if res.NextByTitle == nil || res.NextByTitle.Id != eNext.Id {
		t.Fatalf("expected NextByTitle=%s, got %#v", eNext.Id, res.NextByTitle)
	}

	// Verify /almanach/ template renders #almanachcontents inline without hx-trigger="load"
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
	engine.AddFunc("agentDisplay", func(id string) *musapp.AgentDisplay { return &musapp.AgentDisplay{ID: id, MusenalmID: 10, Name: "Goethe"} })
	engine.AddFunc("seriesDisplay", func(id string) *musapp.SeriesDisplay { return &musapp.SeriesDisplay{ID: id, Name: id} })
	engine.AddFunc("placeDisplay", func(id string) *musapp.PlaceDisplay { return &musapp.PlaceDisplay{ID: id, Name: id} })
	engine.AddFunc("entryDisplay", func(id string) *musapp.EntryDisplay { return &musapp.EntryDisplay{ID: id, PreferredTitle: id} })
	engine.AddFunc("contentDisplay", func(id string) *musapp.ContentDisplay {
		t.Errorf("contentDisplay should not be called on /almanach/ entry view (not singleView/entrySubView)")
		return &musapp.ContentDisplay{ID: id, Title: id}
	})
	engine.Load()

	var buf bytes.Buffer
	err = engine.Render(&buf, TEMPLATE_ALMANACH, map[string]any{
		"result":  res,
		"filters": BeitraegeFilterParameters{},
		"request": map[string]any{"query": "", "user": &dbmodels.FixedUser{Role: "Admin"}},
	}, pagemodels.LAYOUT_FRAGMENT)
	if err != nil {
		t.Fatalf("render /almanach/: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, `hx-trigger="load"`) {
		t.Fatalf("expected /almanach/ to render contents inline without hx-trigger=\"load\"")
	}
	if !strings.Contains(html, `id="almanachcontents"`) || !strings.Contains(html, `Gedicht 1`) {
		t.Fatalf("expected /almanach/ HTML to include inline #almanachcontents and content item")
	}
}
