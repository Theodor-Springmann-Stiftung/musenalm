package canonical

import (
	"slices"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func setupSeriesOrderTestCollections(t *testing.T, app core.App) {
	t.Helper()

	if relCol, err := dbmodels.EntriesSeriesRelationCollection(app); err != nil {
		t.Fatalf("build r_entries_series collection: %v", err)
	} else if err := app.Save(relCol); err != nil {
		t.Fatalf("save r_entries_series collection: %v", err)
	}

	if relCol, err := dbmodels.BasicRelationCollection(app, dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE, dbmodels.AGENT_RELATIONS); err != nil {
		t.Fatalf("build r_entries_agents collection: %v", err)
	} else if err := app.Save(relCol); err != nil {
		t.Fatalf("save r_entries_agents collection: %v", err)
	}

	entriesCol, err := app.FindCollectionByNameOrId(dbmodels.ENTRIES_TABLE)
	if err != nil {
		t.Fatalf("find entries collection: %v", err)
	}
	itemsCol := core.NewBaseCollection(dbmodels.ITEMS_TABLE)
	itemsCol.Fields = core.NewFieldsList(
		&core.RelationField{Name: dbmodels.ENTRIES_TABLE, CollectionId: entriesCol.Id},
	)
	if err := app.Save(itemsCol); err != nil {
		t.Fatalf("save items collection: %v", err)
	}
}

func TestUpdateSeriesEntryOrderSavePreserveAndClear(t *testing.T) {
	app := newCanonicalTestApp(t)
	defer app.Cleanup()
	setupSeriesOrderTestCollections(t, app)

	store := NewStore()
	series := createTestCanonicalSeries(t, app, "Testreihe")
	otherSeries := createTestCanonicalSeries(t, app, "Andere Reihe")

	e1 := createTestCanonicalEntry(t, app, series.Id, nil, "Band 1790", 1790)
	e2 := createTestCanonicalEntry(t, app, series.Id, nil, "Band 1792", 1792)
	eSec := createTestCanonicalEntry(t, app, otherSeries.Id, nil, "Sekundär 1791", 1791)

	relCol, err := app.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE))
	if err != nil {
		t.Fatalf("find r_entries_series collection: %v", err)
	}
	rel := dbmodels.NewREntriesSeries(core.NewRecord(relCol))
	rel.SetEntry(eSec.Id)
	rel.SetSeries(series.Id)
	if err := app.Save(rel); err != nil {
		t.Fatalf("save secondary relation: %v", err)
	}

	effects := &MutationEffects{}
	if err := store.UpdateSeries(app, series, SeriesInput{
		Title:            series.Title(),
		Status:           series.EditState(),
		EntryOrder:       []string{e2.Id, "unknown-id", eSec.Id, e1.Id, e2.Id},
		UpdateEntryOrder: true,
	}, effects); err != nil {
		t.Fatalf("UpdateSeries save order: %v", err)
	}

	reloaded, err := dbmodels.Series_ID(app, series.Id)
	if err != nil {
		t.Fatalf("reload series: %v", err)
	}
	want := []string{e2.Id, eSec.Id, e1.Id}
	if got := reloaded.EntryOrder(); !slices.Equal(got, want) {
		t.Fatalf("expected normalized order %v, got %v", want, got)
	}
	if _, ok := effects.UpdateSeries[series.Id]; !ok {
		t.Fatal("expected UpdateSeries effect to include series")
	}

	// Updating title/annotation without UpdateEntryOrder must preserve existing entry_order.
	if err := store.UpdateSeries(app, reloaded, SeriesInput{
		Title:      reloaded.Title(),
		Status:     reloaded.EditState(),
		Annotation: "Updated annotation",
	}, nil); err != nil {
		t.Fatalf("UpdateSeries preserve order: %v", err)
	}
	reloaded, err = dbmodels.Series_ID(app, series.Id)
	if err != nil {
		t.Fatalf("reload series after preserve: %v", err)
	}
	if got := reloaded.EntryOrder(); !slices.Equal(got, want) {
		t.Fatalf("expected preserved order %v, got %v", want, got)
	}

	// Clearing order restores default dynamic year sorting.
	if err := store.UpdateSeries(app, reloaded, SeriesInput{
		Title:            reloaded.Title(),
		Status:           reloaded.EditState(),
		EntryOrder:       nil,
		UpdateEntryOrder: true,
	}, nil); err != nil {
		t.Fatalf("UpdateSeries clear order: %v", err)
	}
	reloaded, err = dbmodels.Series_ID(app, series.Id)
	if err != nil {
		t.Fatalf("reload series after clear: %v", err)
	}
	if reloaded.HasCustomEntryOrder() {
		t.Fatalf("expected custom entry order to be cleared, got %v", reloaded.EntryOrder())
	}
}

func TestDeleteEntryAndUnlinkPruneSeriesEntryOrder(t *testing.T) {
	app := newCanonicalTestApp(t)
	defer app.Cleanup()
	setupSeriesOrderTestCollections(t, app)

	store := NewStore()
	seriesA := createTestCanonicalSeries(t, app, "Reihe A")
	seriesB := createTestCanonicalSeries(t, app, "Reihe B")

	e1 := createTestCanonicalEntry(t, app, seriesA.Id, nil, "Band 1", 1790)
	e2 := createTestCanonicalEntry(t, app, seriesA.Id, nil, "Band 2", 1791)
	e3 := createTestCanonicalEntry(t, app, seriesB.Id, nil, "Band 3", 1792)

	// Link e2 also to seriesB as secondary relation.
	relCol, err := app.FindCollectionByNameOrId(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE))
	if err != nil {
		t.Fatalf("find r_entries_series collection: %v", err)
	}
	rel := dbmodels.NewREntriesSeries(core.NewRecord(relCol))
	rel.SetEntry(e2.Id)
	rel.SetSeries(seriesB.Id)
	if err := app.Save(rel); err != nil {
		t.Fatalf("save relation: %v", err)
	}

	seriesA.SetEntryOrder([]string{e2.Id, e1.Id})
	if err := app.Save(seriesA); err != nil {
		t.Fatalf("save seriesA order: %v", err)
	}
	seriesB.SetEntryOrder([]string{e2.Id, e3.Id})
	if err := app.Save(seriesB); err != nil {
		t.Fatalf("save seriesB order: %v", err)
	}

	// Unlink e2 from seriesB via SaveEntrySeriesRelations.
	unlinkEffects := &MutationEffects{}
	if err := store.SaveEntrySeriesRelations(app, e2, seriesA.Id, nil, nil, []string{rel.Id}, unlinkEffects); err != nil {
		t.Fatalf("SaveEntrySeriesRelations unlink: %v", err)
	}
	reloadedB, err := dbmodels.Series_ID(app, seriesB.Id)
	if err != nil {
		t.Fatalf("reload seriesB: %v", err)
	}
	if got := reloadedB.EntryOrder(); !slices.Equal(got, []string{e3.Id}) {
		t.Fatalf("expected seriesB order [%s] after unlink, got %v", e3.Id, got)
	}

	// Re-add e2 to seriesB and delete e2 completely; both seriesA and seriesB should prune e2.
	rel2 := dbmodels.NewREntriesSeries(core.NewRecord(relCol))
	rel2.SetEntry(e2.Id)
	rel2.SetSeries(seriesB.Id)
	if err := app.Save(rel2); err != nil {
		t.Fatalf("save relation 2: %v", err)
	}
	reloadedB.SetEntryOrder([]string{e2.Id, e3.Id})
	if err := app.Save(reloadedB); err != nil {
		t.Fatalf("save seriesB order 2: %v", err)
	}

	deleteEffects := &MutationEffects{}
	if err := store.DeleteEntry(app, e2, DeleteOptions{}, deleteEffects); err != nil {
		t.Fatalf("DeleteEntry: %v", err)
	}

	reloadedA, err := dbmodels.Series_ID(app, seriesA.Id)
	if err != nil {
		t.Fatalf("reload seriesA: %v", err)
	}
	if got := reloadedA.EntryOrder(); !slices.Equal(got, []string{e1.Id}) {
		t.Fatalf("expected seriesA order [%s] after delete, got %v", e1.Id, got)
	}
	reloadedB, err = dbmodels.Series_ID(app, seriesB.Id)
	if err != nil {
		t.Fatalf("reload seriesB after delete: %v", err)
	}
	if got := reloadedB.EntryOrder(); !slices.Equal(got, []string{e3.Id}) {
		t.Fatalf("expected seriesB order [%s] after delete, got %v", e3.Id, got)
	}
	if _, ok := deleteEffects.UpdateSeries[seriesA.Id]; !ok {
		t.Fatal("expected seriesA to be marked updated after DeleteEntry prune")
	}
	if _, ok := deleteEffects.UpdateSeries[seriesB.Id]; !ok {
		t.Fatal("expected seriesB to be marked updated after DeleteEntry prune")
	}
}
