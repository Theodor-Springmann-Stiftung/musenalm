package migrations

import (
	"slices"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestEnsureAgentRelationTypesAddsLithograph(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true})
	if err := pb.Save(agentsCol); err != nil {
		t.Fatalf("save agents collection: %v", err)
	}

	entriesCol := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	entriesCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true})
	if err := pb.Save(entriesCol); err != nil {
		t.Fatalf("save entries collection: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentsCol.Fields = core.NewFieldsList(&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true})
	if err := pb.Save(contentsCol); err != nil {
		t.Fatalf("save contents collection: %v", err)
	}

	legacyRelations := []string{"Autor:in", "Herausgeber:in", "Kupferstecher:in"}
	for _, src := range []string{dbmodels.ENTRIES_TABLE, dbmodels.CONTENTS_TABLE} {
		relCol, err := dbmodels.BasicRelationCollection(pb, src, dbmodels.AGENTS_TABLE, legacyRelations)
		if err != nil {
			t.Fatalf("build relation collection for %s: %v", src, err)
		}
		if err := pb.Save(relCol); err != nil {
			t.Fatalf("save relation collection for %s: %v", src, err)
		}
	}

	if err := ensureAgentRelationTypes(pb); err != nil {
		t.Fatalf("ensureAgentRelationTypes: %v", err)
	}

	for _, table := range []string{
		dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE),
		dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE),
	} {
		col, err := pb.FindCollectionByNameOrId(table)
		if err != nil {
			t.Fatalf("reload %s: %v", table, err)
		}
		field, ok := col.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
		if !ok || field == nil {
			t.Fatalf("missing type select field on %s", table)
		}
		if !slices.Contains(field.Values, "Lithograph:in") {
			t.Fatalf("%s type values missing Lithograph:in: %v", table, field.Values)
		}
	}

	// Verify a record can actually be saved with "Lithograph:in"
	agent := core.NewRecord(agentsCol)
	agent.Set(dbmodels.AGENTS_NAME_FIELD, "Lithograph Test")
	if err := pb.Save(agent); err != nil {
		t.Fatalf("save agent: %v", err)
	}
	content := core.NewRecord(contentsCol)
	content.Set(dbmodels.PREFERRED_TITLE_FIELD, "Steindruck")
	if err := pb.Save(content); err != nil {
		t.Fatalf("save content: %v", err)
	}
	relCol, err := pb.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE))
	if err != nil {
		t.Fatalf("find R_contents_agents: %v", err)
	}
	rel := core.NewRecord(relCol)
	rel.Set(dbmodels.CONTENTS_TABLE, content.Id)
	rel.Set(dbmodels.AGENTS_TABLE, agent.Id)
	rel.Set(dbmodels.RELATION_TYPE_FIELD, "Lithograph:in")
	if err := pb.Save(rel); err != nil {
		t.Fatalf("save R_contents_agents with Lithograph:in: %v", err)
	}

	// Idempotent on second run
	if err := ensureAgentRelationTypes(pb); err != nil {
		t.Fatalf("second ensureAgentRelationTypes: %v", err)
	}
}
