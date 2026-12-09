package controllers

import (
	"slices"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func newTestSeriesRecord(id string, entryOrder []string) *dbmodels.Series {
	col := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	col.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD},
		&core.JSONField{Name: dbmodels.SERIES_ENTRY_ORDER_FIELD},
	)
	rec := core.NewRecord(col)
	rec.Id = id
	s := dbmodels.NewSeries(rec)
	s.SetTitle("Reihe " + id)
	s.SetEntryOrder(entryOrder)
	return s
}

func newTestEntryRecord(id string, title string, year int, alm int) *dbmodels.Entry {
	col := core.NewBaseCollection(dbmodels.ENTRIES_TABLE)
	col.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.PREFERRED_TITLE_FIELD},
		&core.NumberField{Name: dbmodels.YEAR_FIELD},
		&core.NumberField{Name: dbmodels.MUSENALMID_FIELD},
	)
	rec := core.NewRecord(col)
	rec.Id = id
	e := dbmodels.NewEntry(rec)
	e.SetPreferredTitle(title)
	e.SetYear(year)
	e.SetMusenalmID(alm)
	return e
}

func newTestEntrySeriesRel(entryID string, seriesID string) *dbmodels.REntriesSeries {
	col := core.NewBaseCollection(dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE))
	col.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.ENTRIES_TABLE},
		&core.TextField{Name: dbmodels.SERIES_TABLE},
	)
	rel := dbmodels.NewREntriesSeries(core.NewRecord(col))
	rel.SetEntry(entryID)
	rel.SetSeries(seriesID)
	return rel
}

func TestParseSeriesEntryOrderForm(t *testing.T) {
	t.Parallel()

	order, update, err := parseSeriesEntryOrderForm("", "")
	if err != nil || update || order != nil {
		t.Fatalf("empty mode: got order=%v update=%v err=%v", order, update, err)
	}

	order, update, err = parseSeriesEntryOrderForm("default", `["a","b"]`)
	if err != nil || !update || order != nil {
		t.Fatalf("default mode: got order=%v update=%v err=%v", order, update, err)
	}

	order, update, err = parseSeriesEntryOrderForm("custom", `["b","a","b"]`)
	if err != nil || !update || !slices.Equal(order, []string{"b", "a"}) {
		t.Fatalf("custom mode: got order=%v update=%v err=%v", order, update, err)
	}

	if _, _, err := parseSeriesEntryOrderForm("custom", `not-json`); err == nil {
		t.Fatal("expected error for malformed json")
	}
	if _, _, err := parseSeriesEntryOrderForm("invalid", `[]`); err == nil {
		t.Fatal("expected error for invalid mode")
	}
}

func TestBuildReihenBandLinksRespectsCustomOrderAndDeduplicates(t *testing.T) {
	t.Parallel()

	e1 := newTestEntryRecord("e1", "Band 1790", 1790, 1)
	e2 := newTestEntryRecord("e2", "Band 1792", 1792, 2)
	eSec := newTestEntryRecord("e3", "Sekundär 1791", 1791, 3)

	entriesMap := map[string]*dbmodels.Entry{
		e1.Id:   e1,
		e2.Id:   e2,
		eSec.Id: eSec,
	}
	rels := []*dbmodels.REntriesSeries{
		newTestEntrySeriesRel(eSec.Id, "s1"),
		newTestEntrySeriesRel(e1.Id, "s1"), // duplicate of preferred entry
	}
	preferred := []*dbmodels.Entry{e2, e1}

	// Default chronological order interleaves preferred and secondary entries.
	defaultSeries := newTestSeriesRecord("s1", nil)
	defaultLinks := buildReihenBandLinks(defaultSeries, entriesMap, rels, preferred)
	gotDefault := []string{defaultLinks[0].Entry.Id, defaultLinks[1].Entry.Id, defaultLinks[2].Entry.Id}
	wantDefault := []string{"e1", "e3", "e2"}
	if !slices.Equal(gotDefault, wantDefault) {
		t.Fatalf("default order: expected %v, got %v", wantDefault, gotDefault)
	}

	// Custom order overrides chronological order.
	customSeries := newTestSeriesRecord("s1", []string{"e2", "e1", "e3"})
	customLinks := buildReihenBandLinks(customSeries, entriesMap, rels, preferred)
	gotCustom := []string{customLinks[0].Entry.Id, customLinks[1].Entry.Id, customLinks[2].Entry.Id}
	wantCustom := []string{"e2", "e1", "e3"}
	if !slices.Equal(gotCustom, wantCustom) {
		t.Fatalf("custom order: expected %v, got %v", wantCustom, gotCustom)
	}
}

func TestMergeSeriesEntriesForSearchUsesSeriesOrder(t *testing.T) {
	t.Parallel()

	e1 := newTestEntryRecord("e1", "A", 1790, 1)
	e2 := newTestEntryRecord("e2", "B", 1792, 2)
	e3 := newTestEntryRecord("e3", "C", 1791, 3)
	entriesMap := map[string]*dbmodels.Entry{e1.Id: e1, e2.Id: e2, e3.Id: e3}
	rels := []*dbmodels.REntriesSeries{newTestEntrySeriesRel(e3.Id, "s1")}

	merged := mergeSeriesEntriesForSearch([]*dbmodels.Entry{e2, e1}, rels, entriesMap, []string{"e3", "e2", "e1"})
	got := []string{merged[0].Id, merged[1].Id, merged[2].Id}
	want := []string{"e3", "e2", "e1"}
	if !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}
