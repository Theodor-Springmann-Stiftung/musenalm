package dbmodels

import (
	"slices"
	"strings"
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/datatypes"
)

func TestNormalizeQueryEdgeCases(t *testing.T) {
	// 2-rune umlaut word ("öl" = 3 UTF-8 bytes, 2 runes) must go to UnsafeI, not Include.
	q := NormalizeQuery("Goethe Öl")
	if !slices.Equal(q.Include, []string{"goethe"}) {
		t.Fatalf("expected Include=[goethe], got %#v", q.Include)
	}
	if !slices.Equal(q.UnsafeI, []string{"öl"}) {
		t.Fatalf("expected UnsafeI=[öl], got %#v", q.UnsafeI)
	}

	// Double hyphen must not turn the second word into an exclusion.
	q = NormalizeQuery("Goethe--Schiller")
	if !slices.Equal(q.Include, []string{"goethe", "schiller"}) || len(q.Exclude) != 0 {
		t.Fatalf("unexpected double-hyphen parse: %+v", q)
	}

	// Quoted string starting with '-' keeps '-' literally and is included.
	q = NormalizeQuery(`"-123"`)
	if !slices.Equal(q.Include, []string{"-123"}) || len(q.Exclude) != 0 {
		t.Fatalf("unexpected quoted leading hyphen parse: %+v", q)
	}

	// Excluded quoted phrase works as expected.
	q = NormalizeQuery(`schiller -"an die freude" -goethe`)
	if !slices.Equal(q.Include, []string{"schiller"}) {
		t.Fatalf("expected Include=[schiller], got %#v", q.Include)
	}
	if !slices.Equal(q.Exclude, []string{"an die freude", "goethe"}) {
		t.Fatalf("expected Exclude=[an die freude, goethe], got %#v", q.Exclude)
	}
}

func TestFTS5QueryNotOrderingAndExcludeOnly(t *testing.T) {
	// Leading NOT before AND must be reordered after positive clauses, never flipped to include.
	q := NewFTS5Query().From(ENTRIES_TABLE).SelectID().
		NotMatch([]string{PUBLIC_AGENTS_FTS5_FIELD}, "goethe").
		AndMatch([]string{YEAR_FIELD}, "1796")
	sql := q.Query()
	expected := `SELECT id FROM fts5_entries WHERE fts5_entries MATCH '({ year } : "1796") NOT ({ public_agents } : "goethe")'`
	if sql != expected {
		t.Fatalf("unexpected SQL:\ngot:  %s\nwant: %s", sql, expected)
	}

	// Exclude-only query must use rowid NOT IN instead of flipping to include.
	qOnlyNot := NewFTS5Query().From(ENTRIES_TABLE).SelectID().
		NotMatch([]string{PUBLIC_AGENTS_FTS5_FIELD}, "goethe").
		NotMatch([]string{YEAR_FIELD}, "1797")
	sqlOnlyNot := qOnlyNot.Query()
	if !strings.Contains(sqlOnlyNot, "WHERE rowid NOT IN (SELECT rowid FROM fts5_entries WHERE fts5_entries MATCH") {
		t.Fatalf("expected exclude-only NOT IN SQL, got: %s", sqlOnlyNot)
	}

	// 2-rune umlaut word must be rejected by rune count in AndMatch.
	qShort := NewFTS5Query().From(ENTRIES_TABLE).SelectID().AndMatch([]string{TITLE_STMT_FIELD}, "öl")
	if qShort.Query() != "" {
		t.Fatalf("expected empty query for 2-rune umlaut term, got: %s", qShort.Query())
	}

	// CreateFTS5TableQuery marks id as UNINDEXED.
	ddl := CreateFTS5TableQuery(ENTRIES_TABLE, ENTRIES_FTS5_FIELDS...)
	if !strings.Contains(ddl, "fts5(id UNINDEXED,") {
		t.Fatalf("expected id UNINDEXED in DDL, got: %s", ddl)
	}
}

func TestDeleteTagsSeparatesWordsAndUnescapesEntities(t *testing.T) {
	got := datatypes.DeleteTags("<p>&Uuml;ber&nbsp;Gr&ouml;&szlig;e</p><p>Goethe &amp; Schiller</p>")
	want := "Über Größe Goethe & Schiller"
	if got != want {
		t.Fatalf("DeleteTags:\ngot:  %q\nwant: %q", got, want)
	}
}
