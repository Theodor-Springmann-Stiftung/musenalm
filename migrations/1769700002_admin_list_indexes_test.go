package migrations

import (
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestEnsureAdminListIndexesIsIdempotent(t *testing.T) {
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

	agents := makeCol(dbmodels.AGENTS_TABLE,
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	dbmodels.AddIndex(agents, dbmodels.AGENTS_NAME_FIELD, false)
	if err := pb.Save(agents); err != nil {
		t.Fatalf("save agents indexes: %v", err)
	}

	places := makeCol(dbmodels.PLACES_TABLE,
		&core.TextField{Name: dbmodels.PLACES_NAME_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	dbmodels.AddIndex(places, dbmodels.PLACES_NAME_FIELD, false)
	if err := pb.Save(places); err != nil {
		t.Fatalf("save places indexes: %v", err)
	}

	series := makeCol(dbmodels.SERIES_TABLE,
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
		&core.AutodateField{Name: dbmodels.UPDATED_FIELD, OnCreate: true, OnUpdate: true},
	)
	dbmodels.AddIndex(series, dbmodels.SERIES_TITLE_FIELD, false)
	if err := pb.Save(series); err != nil {
		t.Fatalf("save series indexes: %v", err)
	}

	entries := makeCol(dbmodels.ENTRIES_TABLE,
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
	)
	contents := makeCol(dbmodels.CONTENTS_TABLE,
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entries.Id, MaxSelect: 1},
		&core.TextField{Name: dbmodels.EDITSTATE_FIELD},
	)
	dbmodels.AddIndex(contents, dbmodels.PREFERRED_TITLE_FIELD, false)
	dbmodels.AddIndexNoCollate(contents, dbmodels.ENTRIES_TABLE, false)
	if err := pb.Save(contents); err != nil {
		t.Fatalf("save contents indexes: %v", err)
	}

	_ = makeCol(dbmodels.ITEMS_TABLE,
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entries.Id, MaxSelect: 1},
	)

	for _, pair := range [][2]string{
		{dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE},
		{dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE},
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

	if err := ensureAdminListIndexes(pb); err != nil {
		t.Fatalf("ensureAdminListIndexes: %v", err)
	}

	rcaTable := dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE)
	rcaCol, err := pb.FindCollectionByNameOrId(rcaTable)
	if err != nil {
		t.Fatalf("reload %s: %v", rcaTable, err)
	}
	if !hasCollectionIndex(rcaCol.Indexes, "idx_"+rcaTable+"_contents_bin", "CREATE INDEX idx_"+rcaTable+"_contents_bin ON "+rcaTable+" ("+dbmodels.CONTENTS_TABLE+")") {
		t.Fatalf("missing binary contents index on %s: %v", rcaTable, rcaCol.Indexes)
	}
	countBefore := len(rcaCol.Indexes)

	// Second run must be a no-op
	if err := ensureAdminListIndexes(pb); err != nil {
		t.Fatalf("second ensureAdminListIndexes: %v", err)
	}
	rcaCol, err = pb.FindCollectionByNameOrId(rcaTable)
	if err != nil {
		t.Fatalf("reload %s after second run: %v", rcaTable, err)
	}
	if len(rcaCol.Indexes) != countBefore {
		t.Fatalf("expected idempotent index count %d, got %d", countBefore, len(rcaCol.Indexes))
	}

	// Verify backtick-normalized existing index definitions match unquoted candidate SQL.
	contentsCol, err := pb.FindCollectionByNameOrId(dbmodels.CONTENTS_TABLE)
	if err != nil {
		t.Fatalf("reload %s: %v", dbmodels.CONTENTS_TABLE, err)
	}
	if hasCollectionIndex(contentsCol.Indexes, "idx_contents_entries_bin", "CREATE INDEX idx_contents_entries_bin ON contents (entries)") != true {
		t.Fatalf("expected existing entries index to match candidate: %v", contentsCol.Indexes)
	}
	if !hasCollectionIndex(contentsCol.Indexes, "idx_contents_entries_edit_state", "CREATE INDEX idx_contents_entries_edit_state ON contents (entries, edit_state)") {
		t.Fatalf("missing composite entries+edit_state index on contents: %v", contentsCol.Indexes)
	}
}
