package migrations

import (
	"slices"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestEmbeddedArtistRolesDatasetValid(t *testing.T) {
	entries, err := loadEmbeddedArtistRolesGT90()
	if err != nil {
		t.Fatalf("loadEmbeddedArtistRolesGT90: %v", err)
	}
	if len(entries) != 17582 {
		t.Fatalf("expected 17582 embedded >90%% entries, got %d", len(entries))
	}

	type pairKey struct {
		c int64
		a int64
	}
	seenPairs := make(map[pairKey]struct{}, len(entries))
	var doubleCount int
	for _, e := range entries {
		if e.ContentMusenalmID <= 0 || e.AgentMusenalmID <= 0 {
			t.Fatalf("entry with invalid musenalm_id: %+v", e)
		}
		k := pairKey{c: e.ContentMusenalmID, a: e.AgentMusenalmID}
		if _, dup := seenPairs[k]; dup {
			t.Fatalf("duplicate (content_musenalm_id, agent_musenalm_id) in embedded dataset: %+v", k)
		}
		seenPairs[k] = struct{}{}

		if len(e.Roles) == 0 {
			t.Fatalf("entry %+v has no roles", k)
		}
		if len(e.Roles) > 1 {
			doubleCount++
		}
		for _, r := range e.Roles {
			if r == "Künstler:in" || r == "Kupferstecher:in" {
				t.Fatalf("entry %+v has disallowed target role %q", k, r)
			}
			if !slices.Contains(dbmodels.AGENT_RELATIONS, r) {
				t.Fatalf("entry %+v has role %q not in dbmodels.AGENT_RELATIONS", k, r)
			}
		}
	}
	if doubleCount != 1988 {
		t.Fatalf("expected 1988 double-role entries, got %d", doubleCount)
	}
}

func TestApplyConfidentArtistRolesByMusenalmID(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentFields := core.NewFieldsList(&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true})
	dbmodels.SetMusenalmIDField(&agentFields)
	agentsCol.Fields = agentFields
	if err := pb.Save(agentsCol); err != nil {
		t.Fatalf("save agents: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentFields := core.NewFieldsList(&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true})
	dbmodels.SetMusenalmIDField(&contentFields)
	contentsCol.Fields = contentFields
	if err := pb.Save(contentsCol); err != nil {
		t.Fatalf("save contents: %v", err)
	}

	relCol, err := dbmodels.BasicRelationCollection(pb, dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE, dbmodels.AGENT_RELATIONS)
	if err != nil {
		t.Fatalf("build R_contents_agents: %v", err)
	}
	if err := pb.Save(relCol); err != nil {
		t.Fatalf("save R_contents_agents: %v", err)
	}

	makeAgent := func(mid int64, name string) *core.Record {
		rec := core.NewRecord(agentsCol)
		rec.Set(dbmodels.MUSENALMID_FIELD, mid)
		rec.Set(dbmodels.AGENTS_NAME_FIELD, name)
		if err := pb.Save(rec); err != nil {
			t.Fatalf("save agent %s: %v", name, err)
		}
		return rec
	}
	makeContent := func(mid int64, title string) *core.Record {
		rec := core.NewRecord(contentsCol)
		rec.Set(dbmodels.MUSENALMID_FIELD, mid)
		rec.Set(dbmodels.PREFERRED_TITLE_FIELD, title)
		if err := pb.Save(rec); err != nil {
			t.Fatalf("save content %s: %v", title, err)
		}
		return rec
	}
	makeRel := func(cid, aid, role string, conj, unc bool, ann string) *core.Record {
		rec := core.NewRecord(relCol)
		rec.Set(dbmodels.CONTENTS_TABLE, cid)
		rec.Set(dbmodels.AGENTS_TABLE, aid)
		rec.Set(dbmodels.RELATION_TYPE_FIELD, role)
		rec.Set(dbmodels.RELATION_CONJECTURE_FIELD, conj)
		rec.Set(dbmodels.RELATION_UNCERTAIN_FIELD, unc)
		rec.Set(dbmodels.ANNOTATION_FIELD, ann)
		if err := pb.Save(rec); err != nil {
			t.Fatalf("save rel: %v", err)
		}
		return rec
	}

	// Fresh random PocketBase IDs, matched solely via musenalm_id
	a1 := makeAgent(101, "Jury, Wilhelm")
	a2 := makeAgent(102, "Chodowiecki, Daniel")
	a3 := makeAgent(103, "Poussin, Nicolas")

	cSingle := makeContent(50001, "Single Role")
	cDouble := makeContent(50002, "Double Role")
	cManual := makeContent(50003, "Already Curated")
	cOverlap := makeContent(50004, "Partial Overlap")
	cFullDup := makeContent(50005, "Full Overlap")

	makeRel(cSingle.Id, a1.Id, "Künstler:in", false, false, "")
	makeRel(cDouble.Id, a2.Id, "Künstler:in", true, true, "del. et sc.")
	makeRel(cManual.Id, a3.Id, "Maler:in", false, false, "manual")
	// Partial overlap: Stecher:in already exists alongside Künstler:in, target is [Zeichner:in, Stecher:in]
	makeRel(cOverlap.Id, a2.Id, "Stecher:in", false, false, "")
	makeRel(cOverlap.Id, a2.Id, "Künstler:in", false, false, "")
	// Full overlap: Stecher:in already exists alongside Künstler:in, target is [Stecher:in]
	makeRel(cFullDup.Id, a1.Id, "Stecher:in", false, false, "")
	makeRel(cFullDup.Id, a1.Id, "Künstler:in", false, false, "")

	entries := []artistRoleEnrichment{
		{ContentMusenalmID: 50001, AgentMusenalmID: 101, Roles: []string{"Stecher:in"}},
		{ContentMusenalmID: 50002, AgentMusenalmID: 102, Roles: []string{"Zeichner:in", "Stecher:in"}},
		{ContentMusenalmID: 50003, AgentMusenalmID: 103, Roles: []string{"Zeichner:in"}},
		{ContentMusenalmID: 50004, AgentMusenalmID: 102, Roles: []string{"Zeichner:in", "Stecher:in"}},
		{ContentMusenalmID: 50005, AgentMusenalmID: 101, Roles: []string{"Stecher:in"}},
		{ContentMusenalmID: 99999, AgentMusenalmID: 999, Roles: []string{"Stecher:in"}},
	}

	stats, err := applyConfidentArtistRoles(pb, entries)
	if err != nil {
		t.Fatalf("applyConfidentArtistRoles: %v", err)
	}
	if stats.Updated != 3 || stats.Inserted != 1 || stats.Deduplicated != 1 || stats.Skipped != 2 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	getRoles := func(cid, aid string) []*core.Record {
		recs, err := pb.FindRecordsByFilter(relCol, "contents = {:c} && agents = {:a}", "type", 10, 0, dbx.Params{"c": cid, "a": aid})
		if err != nil {
			t.Fatalf("query roles: %v", err)
		}
		return recs
	}

	// Single role updated
	singleRecs := getRoles(cSingle.Id, a1.Id)
	if len(singleRecs) != 1 || singleRecs[0].GetString(dbmodels.RELATION_TYPE_FIELD) != "Stecher:in" {
		t.Fatalf("single role mismatch: %v", singleRecs)
	}

	// Double role updated + inserted with preserved metadata
	doubleRecs := getRoles(cDouble.Id, a2.Id)
	if len(doubleRecs) != 2 {
		t.Fatalf("expected 2 roles for double role, got %d", len(doubleRecs))
	}
	gotDoubleRoles := []string{
		doubleRecs[0].GetString(dbmodels.RELATION_TYPE_FIELD),
		doubleRecs[1].GetString(dbmodels.RELATION_TYPE_FIELD),
	}
	slices.Sort(gotDoubleRoles)
	if !slices.Equal(gotDoubleRoles, []string{"Stecher:in", "Zeichner:in"}) {
		t.Fatalf("double roles mismatch: %v", gotDoubleRoles)
	}
	for _, rec := range doubleRecs {
		if !rec.GetBool(dbmodels.RELATION_CONJECTURE_FIELD) || !rec.GetBool(dbmodels.RELATION_UNCERTAIN_FIELD) || rec.GetString(dbmodels.ANNOTATION_FIELD) != "del. et sc." {
			t.Fatalf("double role metadata not preserved on %s", rec.Id)
		}
	}

	// Already curated manual role untouched
	manualRecs := getRoles(cManual.Id, a3.Id)
	if len(manualRecs) != 1 || manualRecs[0].GetString(dbmodels.RELATION_TYPE_FIELD) != "Maler:in" {
		t.Fatalf("manual role was overwritten: %v", manualRecs)
	}

	// Partial overlap resulted in 2 distinct roles without duplicating Stecher:in
	overlapRecs := getRoles(cOverlap.Id, a2.Id)
	if len(overlapRecs) != 2 {
		t.Fatalf("expected 2 roles for partial overlap, got %d", len(overlapRecs))
	}

	// Full overlap deleted redundant Künstler:in leaving 1 Stecher:in
	fullDupRecs := getRoles(cFullDup.Id, a1.Id)
	if len(fullDupRecs) != 1 || fullDupRecs[0].GetString(dbmodels.RELATION_TYPE_FIELD) != "Stecher:in" {
		t.Fatalf("full overlap mismatch: %v", fullDupRecs)
	}

	// Idempotent second run
	stats2, err := applyConfidentArtistRoles(pb, entries)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if stats2.Updated != 0 || stats2.Inserted != 0 || stats2.Deduplicated != 0 || stats2.Skipped != int64(len(entries)) {
		t.Fatalf("expected no-op on second run, got %+v", stats2)
	}
}
