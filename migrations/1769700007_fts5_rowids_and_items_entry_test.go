package migrations

import (
	"strings"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/imports"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestFTS5RowIDsAndItemsEntryMigration(t *testing.T) {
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
		&core.TextField{Name: dbmodels.PLACES_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.PLACES_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.URI_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	agentsCol := makeCol(dbmodels.AGENTS_TABLE,
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD},
		&core.TextField{Name: dbmodels.AGENTS_PSEUDONYMS_FIELD},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.REFERENCES_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	seriesCol := makeCol(dbmodels.SERIES_TABLE,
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
		&core.TextField{Name: dbmodels.EXTENT_FIELD},
		&core.TextField{Name: dbmodels.DIMENSIONS_FIELD},
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id, MaxSelect: 1},
		&core.SelectField{Name: dbmodels.MUSENALM_INHALTE_TYPE_FIELD, Values: dbmodels.MUSENALM_TYPE_VALUES, MaxSelect: 5},
		&core.TextField{Name: dbmodels.ANNOTATION_FIELD},
		&core.TextField{Name: dbmodels.COMMENT_FIELD},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	// Simulate legacy items collection where MaxSelect was omitted (0).
	itemsCol := makeCol(dbmodels.ITEMS_TABLE,
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id},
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

	// Create FTS5 tables without fts5_rowids to simulate pre-migration prod state.
	for _, spec := range []struct {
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
		if _, err := pb.DB().NewQuery(dbmodels.CreateFTS5TableQuery(spec.table, spec.fields...)).Execute(); err != nil {
			t.Fatalf("create fts5 %s: %v", spec.table, err)
		}
	}

	entry1 := core.NewRecord(entriesCol)
	entry1.Set(dbmodels.MUSENALMID_FIELD, 100)
	entry1.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musenalmanach 1796")
	entry1.Set(dbmodels.YEAR_FIELD, 1796)
	if err := pb.Save(entry1); err != nil {
		t.Fatalf("save entry1: %v", err)
	}

	entry2 := core.NewRecord(entriesCol)
	entry2.Set(dbmodels.MUSENALMID_FIELD, 101)
	entry2.Set(dbmodels.PREFERRED_TITLE_FIELD, "Musenalmanach 1797")
	entry2.Set(dbmodels.YEAR_FIELD, 1797)
	if err := pb.Save(entry2); err != nil {
		t.Fatalf("save entry2: %v", err)
	}

	content := core.NewRecord(contentsCol)
	content.Set(dbmodels.MUSENALMID_FIELD, 500)
	content.Set(dbmodels.PREFERRED_TITLE_FIELD, "Elegie")
	content.Set(dbmodels.TITLE_STMT_FIELD, "Ursprungstitel")
	content.Set(dbmodels.ENTRIES_TABLE, entry1.Id)
	if err := pb.Save(content); err != nil {
		t.Fatalf("save content: %v", err)
	}

	// Insert two duplicate FTS5 rows for the same content ID (simulating pre-existing drift).
	contentProxy := dbmodels.NewContent(content)
	entry1Proxy := dbmodels.NewEntry(entry1)
	qc := dbmodels.FTS5InsertQuery(pb, dbmodels.CONTENTS_TABLE, dbmodels.CONTENTS_FTS5_FIELDS)
	if err := dbmodels.BulkInsertFTS5Content(qc, contentProxy, entry1Proxy, nil); err != nil {
		t.Fatalf("insert duplicate fts5 content 1: %v", err)
	}
	contentProxy.SetTitleStmt("Aktueller Titel")
	if err := dbmodels.BulkInsertFTS5Content(qc, contentProxy, entry1Proxy, nil); err != nil {
		t.Fatalf("insert duplicate fts5 content 2: %v", err)
	}

	item1 := core.NewRecord(itemsCol)
	item1.Set(dbmodels.ENTRIES_TABLE, entry1.Id)
	item1.Set(dbmodels.ITEMS_IDENTIFIER_FIELD, "SIG-1")
	if err := pb.Save(item1); err != nil {
		t.Fatalf("save item1: %v", err)
	}

	item2 := core.NewRecord(itemsCol)
	item2.Set(dbmodels.ENTRIES_TABLE, entry2.Id)
	item2.Set(dbmodels.ITEMS_IDENTIFIER_FIELD, "SIG-2")
	if err := pb.Save(item2); err != nil {
		t.Fatalf("save item2: %v", err)
	}
	// Force a legacy single-element JSON array value into item2.entries.
	if _, err := pb.DB().NewQuery("UPDATE items SET entries = {:val} WHERE id = {:id}").Bind(dbx.Params{
		"val": `["` + entry2.Id + `"]`,
		"id":  item2.Id,
	}).Execute(); err != nil {
		t.Fatalf("force json array in items.entries: %v", err)
	}

	// Run migration inside a transaction like PocketBase does on startup.
	if err := pb.RunInTransaction(func(txApp core.App) error {
		return applyFTS5RowIDsAndItemsEntryMigration(txApp)
	}); err != nil {
		t.Fatalf("applyFTS5RowIDsAndItemsEntryMigration: %v", err)
	}

	// 1. Verify items.entries MaxSelect == 1, JSON normalized, and Items_Entry/Items_Entries work via index.
	reloadedItemsCol, err := pb.FindCollectionByNameOrId(dbmodels.ITEMS_TABLE)
	if err != nil {
		t.Fatalf("find items col: %v", err)
	}
	relField, ok := reloadedItemsCol.Fields.GetByName(dbmodels.ENTRIES_TABLE).(*core.RelationField)
	if !ok || relField.MaxSelect != 1 {
		t.Fatalf("expected items.entries MaxSelect=1, got %#v", relField)
	}

	gotItems1, err := dbmodels.Items_Entry(pb, entry1.Id)
	if err != nil || len(gotItems1) != 1 || gotItems1[0].Id != item1.Id {
		t.Fatalf("Items_Entry(entry1): got=%v err=%v", gotItems1, err)
	}
	gotItems2, err := dbmodels.Items_Entry(pb, entry2.Id)
	if err != nil || len(gotItems2) != 1 || gotItems2[0].Id != item2.Id {
		t.Fatalf("Items_Entry(entry2 normalized): got=%v err=%v", gotItems2, err)
	}
	gotBoth, err := dbmodels.Items_Entries(pb, []any{entry1.Id, entry2.Id})
	if err != nil || len(gotBoth) != 2 {
		t.Fatalf("Items_Entries(both): got=%d err=%v", len(gotBoth), err)
	}

	var planRows []struct {
		Detail string `db:"detail"`
	}
	if err := pb.DB().NewQuery("EXPLAIN QUERY PLAN SELECT * FROM items WHERE entries = {:id}").Bind(dbx.Params{"id": entry1.Id}).All(&planRows); err != nil {
		t.Fatalf("explain items query: %v", err)
	}
	if len(planRows) == 0 || !strings.Contains(planRows[0].Detail, "idx_items_entries_bin") {
		t.Fatalf("expected idx_items_entries_bin in query plan, got %+v", planRows)
	}

	// 2. Verify fts5_contents was deduplicated and backfilled into fts5_rowids.
	var ftsCount, mapCount int
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_contents").Row(&ftsCount); err != nil {
		t.Fatalf("count fts5_contents: %v", err)
	}
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_rowids WHERE tbl = 'contents'").Row(&mapCount); err != nil {
		t.Fatalf("count fts5_rowids: %v", err)
	}
	if ftsCount != 1 || mapCount != 1 {
		t.Fatalf("expected 1 deduplicated fts5_contents row and 1 fts5_rowids entry, got fts=%d map=%d", ftsCount, mapCount)
	}

	// 3. Update via UpdateFTS5Content must replace old row via rowid and keep counts == 1.
	contentProxy.SetTitleStmt("Geänderter Gedichttitel")
	if err := dbmodels.UpdateFTS5Content(pb, contentProxy, entry1Proxy, nil); err != nil {
		t.Fatalf("UpdateFTS5Content: %v", err)
	}
	hitsOld, err := dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.TITLE_STMT_FIELD},
		Query:  []string{"aktueller"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hitsOld) != 0 {
		t.Fatalf("expected 0 hits for old title after update, got %v err=%v", hitsOld, err)
	}
	hitsNew, err := dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.TITLE_STMT_FIELD},
		Query:  []string{"geänderter"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hitsNew) != 1 || hitsNew[0].ID != content.Id {
		t.Fatalf("expected 1 hit for updated title, got %v err=%v", hitsNew, err)
	}

	// 4. Delete via DeleteFTS5Content removes both fts5_contents and fts5_rowids rows; second delete is a no-op.
	if err := dbmodels.DeleteFTS5Content(pb, content.Id); err != nil {
		t.Fatalf("DeleteFTS5Content: %v", err)
	}
	if err := dbmodels.DeleteFTS5Content(pb, content.Id); err != nil {
		t.Fatalf("second DeleteFTS5Content (no-op): %v", err)
	}
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_contents").Row(&ftsCount); err != nil {
		t.Fatalf("count fts5_contents after delete: %v", err)
	}
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_rowids WHERE tbl = 'contents'").Row(&mapCount); err != nil {
		t.Fatalf("count fts5_rowids after delete: %v", err)
	}
	if ftsCount != 0 || mapCount != 0 {
		t.Fatalf("expected 0 rows after delete, got fts=%d map=%d", ftsCount, mapCount)
	}

	// 5. Full FTS5 rebuild (InsertFTS5Batch path) must repopulate fts5_rowids accurately.
	if err := imports.RebuildFTSFromScratchSync(pb); err != nil {
		t.Fatalf("RebuildFTSFromScratchSync: %v", err)
	}
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_rowids WHERE tbl = 'contents'").Row(&mapCount); err != nil {
		t.Fatalf("count fts5_rowids after rebuild: %v", err)
	}
	if mapCount != 1 {
		t.Fatalf("expected 1 content rowid after rebuild, got %d", mapCount)
	}
	if err := dbmodels.DeleteFTS5Content(pb, content.Id); err != nil {
		t.Fatalf("DeleteFTS5Content after rebuild: %v", err)
	}
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_contents").Row(&ftsCount); err != nil {
		t.Fatalf("count fts5_contents after post-rebuild delete: %v", err)
	}
	if ftsCount != 0 {
		t.Fatalf("expected 0 fts5_contents rows after post-rebuild delete, got %d", ftsCount)
	}

	// 6. Verify UpdateFTS5Agent / DeleteFTS5Agent also track fts5_rowids.
	agent := core.NewRecord(agentsCol)
	agent.Set(dbmodels.AGENTS_NAME_FIELD, "Schiller, Friedrich")
	if err := pb.Save(agent); err != nil {
		t.Fatalf("save agent: %v", err)
	}
	agentProxy := dbmodels.NewAgent(agent)
	if err := dbmodels.UpdateFTS5Agent(pb, agentProxy); err != nil {
		t.Fatalf("UpdateFTS5Agent: %v", err)
	}
	if err := dbmodels.DeleteFTS5Agent(pb, agent.Id); err != nil {
		t.Fatalf("DeleteFTS5Agent: %v", err)
	}
	var agentMapCount int
	if err := pb.DB().NewQuery("SELECT COUNT(*) FROM fts5_rowids WHERE tbl = 'agents' AND id = {:id}").Bind(dbx.Params{"id": agent.Id}).Row(&agentMapCount); err != nil {
		t.Fatalf("count agent fts5_rowids: %v", err)
	}
	if agentMapCount != 0 {
		t.Fatalf("expected 0 agent fts5_rowids after delete, got %d", agentMapCount)
	}

	// 7. Verify query plans for fts5_rowids lookup and rowid-based delete.
	planRows = nil
	if err := pb.DB().NewQuery("EXPLAIN QUERY PLAN SELECT fts_rowid FROM fts5_rowids WHERE tbl = 'contents' AND id = 'x'").All(&planRows); err != nil {
		t.Fatalf("explain fts5_rowids lookup: %v", err)
	}
	if len(planRows) == 0 || !strings.Contains(planRows[0].Detail, "PRIMARY KEY") {
		t.Fatalf("expected PRIMARY KEY lookup on fts5_rowids, got %+v", planRows)
	}
	planRows = nil
	if err := pb.DB().NewQuery("EXPLAIN QUERY PLAN DELETE FROM fts5_contents WHERE rowid = 1").All(&planRows); err != nil {
		t.Fatalf("explain fts5_contents rowid delete: %v", err)
	}
	if len(planRows) == 0 || !strings.Contains(planRows[0].Detail, "INDEX 0:=") {
		t.Fatalf("expected INDEX 0:= on fts5_contents rowid delete, got %+v", planRows)
	}
}
