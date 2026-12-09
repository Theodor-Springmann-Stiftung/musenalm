package dbmodels

import (
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type testSeriesItem struct {
	id    string
	year  int
	title string
	alm   int
}

func testItemKey(item testSeriesItem) SeriesEntrySortKey {
	return SeriesEntrySortKey{
		EntryID:        item.id,
		Year:           item.year,
		PreferredTitle: item.title,
		MusenalmID:     item.alm,
	}
}

func itemIDs(items []testSeriesItem) []string {
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.id
	}
	return ids
}

func TestSortSeriesItemsDefaultChronological(t *testing.T) {
	t.Parallel()

	items := []testSeriesItem{
		{id: "e3", year: 1795, title: "Beta", alm: 10},
		{id: "e1", year: 1790, title: "Gamma", alm: 30},
		{id: "e0", year: 0, title: "Ohne Jahr", alm: 50},
		{id: "e2b", year: 1790, title: "Älter", alm: 40},
		{id: "e2a", year: 1790, title: "Alpha", alm: 20},
	}

	SortSeriesItems(items, nil, testItemKey)

	want := []string{"e0", "e2a", "e2b", "e1", "e3"}
	if got := itemIDs(items); !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestSortSeriesItemsCustomOrderAndStaleIDs(t *testing.T) {
	t.Parallel()

	items := []testSeriesItem{
		{id: "a", year: 1790, title: "A", alm: 1},
		{id: "b", year: 1791, title: "B", alm: 2},
		{id: "c", year: 1792, title: "C", alm: 3},
	}

	SortSeriesItems(items, []string{"deleted-id", "c", "a", "c", "b"}, testItemKey)

	want := []string{"c", "a", "b"}
	if got := itemIDs(items); !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestSortSeriesItemsSlotsNewEntriesByYearAndUndatedAtStart(t *testing.T) {
	t.Parallel()

	items := []testSeriesItem{
		{id: "p1", year: 1790, title: "1790", alm: 1},
		{id: "p2", year: 1792, title: "1792", alm: 2},
		{id: "p3", year: 1791, title: "1791", alm: 3},
		{id: "p4", year: 1795, title: "1795", alm: 4},
		{id: "new-1793", year: 1793, title: "1793", alm: 5},
		{id: "new-1785", year: 1785, title: "1785", alm: 6},
		{id: "new-undated", year: 0, title: "Undated", alm: 7},
	}

	// Manually swapped 1792 before 1791
	SortSeriesItems(items, []string{"p1", "p2", "p3", "p4"}, testItemKey)

	want := []string{"new-undated", "new-1785", "p1", "p2", "p3", "new-1793", "p4"}
	if got := itemIDs(items); !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestSortSeriesItemsUndatedWithExistingLeadingUndated(t *testing.T) {
	t.Parallel()

	items := []testSeriesItem{
		{id: "u2", year: 0, title: "Zweiter", alm: 2},
		{id: "p1", year: 1790, title: "1790", alm: 3},
		{id: "u1", year: 0, title: "Erster", alm: 1},
		{id: "early", year: 1780, title: "1780", alm: 4},
	}

	SortSeriesItems(items, []string{"u2", "p1"}, testItemKey)

	want := []string{"u1", "u2", "early", "p1"}
	if got := itemIDs(items); !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestSeriesEntryOrderAccessors(t *testing.T) {
	t.Parallel()

	col := core.NewBaseCollection(SERIES_TABLE)
	col.Fields = core.NewFieldsList(
		&core.TextField{Name: SERIES_TITLE_FIELD, Required: true},
		&core.JSONField{Name: SERIES_ENTRY_ORDER_FIELD},
	)
	series := NewSeries(core.NewRecord(col))

	if series.HasCustomEntryOrder() {
		t.Fatal("expected no custom order initially")
	}

	series.SetEntryOrder([]string{" e1 ", "e2", "", "e1"})
	want := []string{"e1", "e2"}
	if got := series.EntryOrder(); !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
	if !series.HasCustomEntryOrder() {
		t.Fatal("expected HasCustomEntryOrder to be true")
	}

	series.SetEntryOrder(nil)
	if series.HasCustomEntryOrder() || len(series.EntryOrder()) != 0 {
		t.Fatalf("expected empty order after clearing, got %v", series.EntryOrder())
	}
}
