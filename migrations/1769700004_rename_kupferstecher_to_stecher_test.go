package migrations

import (
	"slices"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestRenameKupferstecherToStecher(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true})
	if err := pb.Save(agentsCol); err != nil {
		t.Fatalf("save agents: %v", err)
	}

	entriesCol := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	entriesCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true})
	if err := pb.Save(entriesCol); err != nil {
		t.Fatalf("save entries: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentsCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true})
	if err := pb.Save(contentsCol); err != nil {
		t.Fatalf("save contents: %v", err)
	}

	legacyValues := []string{
		"Autor:in",
		"Herausgeber:in",
		"Künstler:in",
		"Zeichner:in",
		"Kupferstecher:in",
		"Lithograph:in",
	}
	for _, src := range []string{dbmodels.ENTRIES_TABLE, dbmodels.CONTENTS_TABLE} {
		relCol, err := dbmodels.BasicRelationCollection(pb, src, dbmodels.AGENTS_TABLE, legacyValues)
		if err != nil {
			t.Fatalf("build relation %s: %v", src, err)
		}
		if err := pb.Save(relCol); err != nil {
			t.Fatalf("save relation %s: %v", src, err)
		}
	}

	agent := core.NewRecord(agentsCol)
	agent.Set(dbmodels.AGENTS_NAME_FIELD, "Chodowiecki, Daniel")
	if err := pb.Save(agent); err != nil {
		t.Fatalf("save agent: %v", err)
	}

	entry := core.NewRecord(entriesCol)
	entry.Set(dbmodels.PREFERRED_TITLE_FIELD, "Almanach 1790")
	if err := pb.Save(entry); err != nil {
		t.Fatalf("save entry: %v", err)
	}

	content := core.NewRecord(contentsCol)
	content.Set(dbmodels.PREFERRED_TITLE_FIELD, "Titelkupfer")
	if err := pb.Save(content); err != nil {
		t.Fatalf("save content: %v", err)
	}

	entryRelCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE))
	contentRelCol, _ := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))

	er := core.NewRecord(entryRelCol)
	er.Set(dbmodels.ENTRIES_TABLE, entry.Id)
	er.Set(dbmodels.AGENTS_TABLE, agent.Id)
	er.Set(dbmodels.RELATION_TYPE_FIELD, "Kupferstecher:in")
	if err := pb.Save(er); err != nil {
		t.Fatalf("save entry relation: %v", err)
	}

	crKupfer := core.NewRecord(contentRelCol)
	crKupfer.Set(dbmodels.CONTENTS_TABLE, content.Id)
	crKupfer.Set(dbmodels.AGENTS_TABLE, agent.Id)
	crKupfer.Set(dbmodels.RELATION_TYPE_FIELD, "Kupferstecher:in")
	if err := pb.Save(crKupfer); err != nil {
		t.Fatalf("save content kupfer relation: %v", err)
	}

	crZeichner := core.NewRecord(contentRelCol)
	crZeichner.Set(dbmodels.CONTENTS_TABLE, content.Id)
	crZeichner.Set(dbmodels.AGENTS_TABLE, agent.Id)
	crZeichner.Set(dbmodels.RELATION_TYPE_FIELD, "Zeichner:in")
	if err := pb.Save(crZeichner); err != nil {
		t.Fatalf("save content zeichner relation: %v", err)
	}

	updated, dedup, err := renameKupferstecherToStecher(pb)
	if err != nil {
		t.Fatalf("renameKupferstecherToStecher: %v", err)
	}
	if updated != 2 || dedup != 0 {
		t.Fatalf("expected updated=2 dedup=0, got updated=%d dedup=%d", updated, dedup)
	}

	// Verify both collections have Stecher:in & Maler:in and NO Kupferstecher:in
	for _, table := range []string{entryRelCol.Name, contentRelCol.Name} {
		col, err := pb.FindCollectionByNameOrId(table)
		if err != nil {
			t.Fatalf("reload %s: %v", table, err)
		}
		field := col.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
		if !slices.Contains(field.Values, "Stecher:in") {
			t.Errorf("%s missing Stecher:in: %v", table, field.Values)
		}
		if !slices.Contains(field.Values, "Maler:in") {
			t.Errorf("%s missing Maler:in: %v", table, field.Values)
		}
		if slices.Contains(field.Values, "Kupferstecher:in") {
			t.Errorf("%s still contains Kupferstecher:in: %v", table, field.Values)
		}
	}

	// Verify DB rows updated and unrelated role untouched
	gotER, err := pb.FindRecordById(entryRelCol, er.Id)
	if err != nil || gotER.GetString(dbmodels.RELATION_TYPE_FIELD) != "Stecher:in" {
		t.Fatalf("entry relation not migrated: got=%v err=%v", gotER, err)
	}
	gotCR, err := pb.FindRecordById(contentRelCol, crKupfer.Id)
	if err != nil || gotCR.GetString(dbmodels.RELATION_TYPE_FIELD) != "Stecher:in" {
		t.Fatalf("content relation not migrated: got=%v err=%v", gotCR, err)
	}
	gotZeichner, err := pb.FindRecordById(contentRelCol, crZeichner.Id)
	if err != nil || gotZeichner.GetString(dbmodels.RELATION_TYPE_FIELD) != "Zeichner:in" {
		t.Fatalf("zeichner relation unexpectedly changed: got=%v err=%v", gotZeichner, err)
	}

	// Verify Kupferstecher:in is rejected on new saves while Stecher:in & Maler:in succeed
	reloadedContentRelCol, _ := pb.FindCollectionByNameOrId(contentRelCol.Name)
	badRec := core.NewRecord(reloadedContentRelCol)
	badRec.Set(dbmodels.CONTENTS_TABLE, content.Id)
	badRec.Set(dbmodels.AGENTS_TABLE, agent.Id)
	badRec.Set(dbmodels.RELATION_TYPE_FIELD, "Kupferstecher:in")
	if err := pb.Save(badRec); err == nil {
		t.Fatalf("expected saving Kupferstecher:in to fail after removal")
	}

	malerRec := core.NewRecord(reloadedContentRelCol)
	malerRec.Set(dbmodels.CONTENTS_TABLE, content.Id)
	malerRec.Set(dbmodels.AGENTS_TABLE, agent.Id)
	malerRec.Set(dbmodels.RELATION_TYPE_FIELD, "Maler:in")
	if err := pb.Save(malerRec); err != nil {
		t.Fatalf("expected saving Maler:in to succeed: %v", err)
	}

	// Idempotent second run
	updated2, dedup2, err := renameKupferstecherToStecher(pb)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if updated2 != 0 || dedup2 != 0 {
		t.Fatalf("expected 0 changes on second run, got updated=%d dedup=%d", updated2, dedup2)
	}
}
