package migrations

import (
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestMigrateGraphicContentAgentsToArtist(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	agentsCol := core.NewBaseCollection(dbmodels.AGENTS_TABLE)
	agentsCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.AGENTS_NAME_FIELD, Required: true},
	)
	if err := pb.Save(agentsCol); err != nil {
		t.Fatalf("save agents collection: %v", err)
	}

	contentsCol := core.NewBaseCollection(dbmodels.CONTENTS_TABLE)
	contentsCol.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD, Required: true},
		&core.SelectField{
			Name:      dbmodels.MUSENALM_INHALTE_TYPE_FIELD,
			Required:  false,
			Values:    dbmodels.MUSENALM_TYPE_VALUES,
			MaxSelect: len(dbmodels.MUSENALM_TYPE_VALUES),
		},
	)
	if err := pb.Save(contentsCol); err != nil {
		t.Fatalf("save contents collection: %v", err)
	}

	relCol, err := dbmodels.BasicRelationCollection(pb, dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE, dbmodels.AGENT_RELATIONS)
	if err != nil {
		t.Fatalf("build R_contents_agents collection: %v", err)
	}
	if err := pb.Save(relCol); err != nil {
		t.Fatalf("save R_contents_agents collection: %v", err)
	}

	agent := core.NewRecord(agentsCol)
	agent.Set(dbmodels.AGENTS_NAME_FIELD, "Test Artist")
	if err := pb.Save(agent); err != nil {
		t.Fatalf("save agent: %v", err)
	}

	makeContent := func(title string, types []string) *core.Record {
		rec := core.NewRecord(contentsCol)
		rec.Set(dbmodels.PREFERRED_TITLE_FIELD, title)
		rec.Set(dbmodels.MUSENALM_INHALTE_TYPE_FIELD, types)
		if err := pb.Save(rec); err != nil {
			t.Fatalf("save content %q: %v", title, err)
		}
		return rec
	}

	makeRel := func(contentID, relType string) *core.Record {
		rec := core.NewRecord(relCol)
		rec.Set(dbmodels.CONTENTS_TABLE, contentID)
		rec.Set(dbmodels.AGENTS_TABLE, agent.Id)
		rec.Set(dbmodels.RELATION_TYPE_FIELD, relType)
		if err := pb.Save(rec); err != nil {
			t.Fatalf("save relation (%s, %s): %v", contentID, relType, err)
		}
		return rec
	}

	// Graphic contents that should convert Autor:in -> Künstler:in
	cGraphik := makeContent("Kupferstich", []string{"Graphik"})
	cAnleitung := makeContent("Anleitung", []string{"graph. Anleitung"})
	cStrick := makeContent("Strickmuster", []string{"graph. Strickanleitung"})
	cTanz := makeContent("Tanzfigur", []string{"graph. Tanzanleitung"})
	cMixed := makeContent("Graphik und Text", []string{"Graphik", "Text"})

	// Non-graphic contents that must remain untouched
	cGraphikVerz := makeContent("Verzeichnis der Kupfer", []string{"Graphik-Verzeichnis"})
	cGedicht := makeContent("Gedicht", []string{"Gedicht/Lied"})
	cKarte := makeContent("Karte", []string{"Karte"})
	cEmpty := makeContent("Unklassifiziert", nil)

	rGraphikAutor := makeRel(cGraphik.Id, "Autor:in")
	rGraphikKupfer := makeRel(cGraphik.Id, "Kupferstecher:in")
	rGraphikZeichner := makeRel(cGraphik.Id, "Zeichner:in")
	rGraphikDruck := makeRel(cGraphik.Id, "Druck")
	rGraphikKuenstler := makeRel(cGraphik.Id, "Künstler:in")
	rAnleitungAutor := makeRel(cAnleitung.Id, "Autor:in")
	rStrickAutor := makeRel(cStrick.Id, "Autor:in")
	rTanzAutor := makeRel(cTanz.Id, "Autor:in")
	rMixedAutor := makeRel(cMixed.Id, "Autor:in")

	rVerzAutor := makeRel(cGraphikVerz.Id, "Autor:in")
	rGedichtAutor := makeRel(cGedicht.Id, "Autor:in")
	rKarteAutor := makeRel(cKarte.Id, "Autor:in")
	rEmptyAutor := makeRel(cEmpty.Id, "Autor:in")

	updated, err := migrateGraphicContentAgentsToArtist(pb)
	if err != nil {
		t.Fatalf("migrateGraphicContentAgentsToArtist: %v", err)
	}
	if updated != 5 {
		t.Fatalf("expected 5 updated rows, got %d", updated)
	}

	assertRole := func(name, id, want string) {
		t.Helper()
		rec, err := pb.FindRecordById(relCol, id)
		if err != nil {
			t.Fatalf("reload %s: %v", name, err)
		}
		if got := rec.GetString(dbmodels.RELATION_TYPE_FIELD); got != want {
			t.Errorf("%s: got role %q, want %q", name, got, want)
		}
	}

	// Converted
	assertRole("Graphik Autor:in", rGraphikAutor.Id, "Künstler:in")
	assertRole("graph. Anleitung Autor:in", rAnleitungAutor.Id, "Künstler:in")
	assertRole("graph. Strickanleitung Autor:in", rStrickAutor.Id, "Künstler:in")
	assertRole("graph. Tanzanleitung Autor:in", rTanzAutor.Id, "Künstler:in")
	assertRole("Graphik+Text Autor:in", rMixedAutor.Id, "Künstler:in")

	// Preserved manual roles on graphic contents
	assertRole("Graphik Kupferstecher:in", rGraphikKupfer.Id, "Kupferstecher:in")
	assertRole("Graphik Zeichner:in", rGraphikZeichner.Id, "Zeichner:in")
	assertRole("Graphik Druck", rGraphikDruck.Id, "Druck")
	assertRole("Graphik Künstler:in", rGraphikKuenstler.Id, "Künstler:in")

	// Preserved non-graphic contents
	assertRole("Graphik-Verzeichnis Autor:in", rVerzAutor.Id, "Autor:in")
	assertRole("Gedicht/Lied Autor:in", rGedichtAutor.Id, "Autor:in")
	assertRole("Karte Autor:in", rKarteAutor.Id, "Autor:in")
	assertRole("Empty type Autor:in", rEmptyAutor.Id, "Autor:in")

	// Idempotent on second run
	updatedAgain, err := migrateGraphicContentAgentsToArtist(pb)
	if err != nil {
		t.Fatalf("second migrateGraphicContentAgentsToArtist: %v", err)
	}
	if updatedAgain != 0 {
		t.Fatalf("expected 0 updated rows on second run, got %d", updatedAgain)
	}
}
