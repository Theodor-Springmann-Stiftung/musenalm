package migrations

import (
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestRebuildFTS5SchemaMigration(t *testing.T) {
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

	// Simulate an older FTS5 table without public_agents / UNINDEXED id.
	if _, err := pb.DB().NewQuery("CREATE VIRTUAL TABLE fts5_contents USING fts5(id, title_statement, tokenize='trigram')").Execute(); err != nil {
		t.Fatalf("create legacy fts5_contents: %v", err)
	}

	agPub := core.NewRecord(agentsCol)
	agPub.Set(dbmodels.AGENTS_NAME_FIELD, "Novalis")
	agPub.Set(dbmodels.AGENTS_PSEUDONYMS_FIELD, "Hardenberg")
	agPub.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := pb.Save(agPub); err != nil {
		t.Fatalf("save agPub: %v", err)
	}

	agTodo := core.NewRecord(agentsCol)
	agTodo.Set(dbmodels.AGENTS_NAME_FIELD, "Geheimautor")
	agTodo.Set(dbmodels.EDITSTATE_FIELD, "ToDo")
	if err := pb.Save(agTodo); err != nil {
		t.Fatalf("save agTodo: %v", err)
	}

	entry := core.NewRecord(entriesCol)
	entry.Set(dbmodels.MUSENALMID_FIELD, 42)
	entry.Set(dbmodels.PREFERRED_TITLE_FIELD, "Almanach 1798")
	entry.Set(dbmodels.YEAR_FIELD, 1798)
	entry.Set(dbmodels.ANNOTATION_FIELD, "<p>&Uuml;ber</p><p>Poesie</p>")
	entry.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := pb.Save(entry); err != nil {
		t.Fatalf("save entry: %v", err)
	}

	content := core.NewRecord(contentsCol)
	content.Set(dbmodels.MUSENALMID_FIELD, 4201)
	content.Set(dbmodels.PREFERRED_TITLE_FIELD, "Hymne")
	content.Set(dbmodels.ENTRIES_TABLE, entry.Id)
	content.Set(dbmodels.YEAR_FIELD, 0)
	content.Set(dbmodels.EDITSTATE_FIELD, "Edited")
	if err := pb.Save(content); err != nil {
		t.Fatalf("save content: %v", err)
	}

	caCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))
	for _, ag := range []*core.Record{agPub, agTodo} {
		rel := core.NewRecord(caCol)
		rel.Set(dbmodels.CONTENTS_TABLE, content.Id)
		rel.Set(dbmodels.AGENTS_TABLE, ag.Id)
		rel.Set(dbmodels.RELATION_TYPE_FIELD, "Autor:in")
		if err := pb.Save(rel); err != nil {
			t.Fatalf("save R_contents_agents: %v", err)
		}
	}

	// Execute migration inside a transaction (matching PocketBase startup migration execution).
	if err := pb.RunInTransaction(func(txApp core.App) error {
		return rebuildFTS5SchemaMigration(txApp)
	}); err != nil {
		t.Fatalf("rebuildFTS5SchemaMigration: %v", err)
	}

	// 1. Entry year must be searchable on fts5_contents.year.
	hits, err := dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.YEAR_FIELD},
		Query:  []string{"1798"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hits) != 1 || hits[0].ID != content.Id {
		t.Fatalf("expected content hit via entry year 1798, got hits=%v err=%v", hits, err)
	}

	// 2. Pseudonym must be searchable via public_agents, while ToDo agent must NOT match public_agents.
	hits, err = dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.PUBLIC_AGENTS_FTS5_FIELD},
		Query:  []string{"hardenberg"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected pseudonym hit on public_agents, got hits=%v err=%v", hits, err)
	}
	hits, err = dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.PUBLIC_AGENTS_FTS5_FIELD},
		Query:  []string{"geheimautor"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hits) != 0 {
		t.Fatalf("expected 0 hits for ToDo agent on public_agents, got hits=%v err=%v", hits, err)
	}
	// Admin search on `agents` column still finds ToDo agent.
	hits, err = dbmodels.FTS5Search(pb, dbmodels.CONTENTS_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.AGENTS_TABLE},
		Query:  []string{"geheimautor"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected admin agents column to include ToDo agent, got hits=%v err=%v", hits, err)
	}

	// 3. HTML entities and tag separation in annotation must match phrase "über poesie".
	hits, err = dbmodels.FTS5Search(pb, dbmodels.ENTRIES_TABLE, dbmodels.FTS5QueryRequest{
		Fields: []string{dbmodels.ANNOTATION_FIELD},
		Query:  []string{"über poesie"},
		OP:     dbmodels.OP_AND,
	})
	if err != nil || len(hits) != 1 || hits[0].ID != entry.Id {
		t.Fatalf("expected annotation phrase hit, got hits=%v err=%v", hits, err)
	}
}
