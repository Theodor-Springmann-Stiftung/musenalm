package dbmodels

import (
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/datatypes"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// PublicSeriesIDSet returns the subset of the given IDs that are publicly visible (not ToDo).
func PublicSeriesIDSet(app core.App, ids []any) (map[string]struct{}, error) {
	if len(ids) == 0 {
		return map[string]struct{}{}, nil
	}
	rows := []struct {
		ID string `db:"id"`
	}{}
	err := app.DB().
		Select(ID_FIELD).
		From(SERIES_TABLE).
		Where(dbx.In(ID_FIELD, ids...)).
		AndWhere(dbx.Not(dbx.HashExp{EDITSTATE_FIELD: "ToDo"})).
		All(&rows)
	if err != nil {
		return nil, err
	}
	set := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		set[row.ID] = struct{}{}
	}
	return set, nil
}

type SeriesEntries map[string][]*REntriesSeries

func BasicSearchSeries(app core.App, query string) ([]*Series, []*Series, error) {
	query = strings.TrimSpace(query)
	query = datatypes.DeleteTags(query)
	query = datatypes.NormalizeString(query)
	query = datatypes.RemovePunctuation(query)
	query = cases.Lower(language.German).String(query)
	// TODO: how to normalize, which unicode normalization to use?

	if query == "" {
		return []*Series{}, []*Series{}, nil
	}

	series, err := TitleSearchSeries(app, query)
	if err != nil {
		return nil, nil, err
	}

	// INFO: Needing to differentiate matches
	querysplit := NormalizeQuery(query)
	req := IntoQueryRequests([]string{SERIES_TITLE_FIELD, ANNOTATION_FIELD, REFERENCES_FIELD}, querysplit)

	if len(req) == 0 {
		return series, []*Series{}, nil
	}

	altids, err := FTS5Search(app, SERIES_TABLE, req...)
	if err != nil {
		return nil, nil, err
	}

	/// INFO: this is inefficient, but it only happens when there are matches longer than 3 characters, so we should be fine
	ids := []any{}
outer_loop:
	for _, id := range altids {
		for _, i := range series {
			sid := i.Id
			if sid == id.ID {
				continue outer_loop
			}
		}
		ids = append(ids, id.ID)
	}

	altseries, err := Series_IDs(app, ids)
	if err != nil {
		return nil, nil, err
	}

	return series, altseries, nil
}

// INFO: expects a normalized query string
func TitleSearchSeries(app core.App, query string) ([]*Series, error) {
	series := []*Series{}
	queries := strings.Split(query, " ")
	q := app.RecordQuery(SERIES_TABLE).
		Where(dbx.Like(SERIES_TITLE_FIELD, queries[0]).Match(true, true))

	if len(queries) > 1 {
		for _, que := range queries[1:] {
			q.AndWhere(dbx.Like(SERIES_TITLE_FIELD, que).Match(true, true))
		}
	}

	err := q.
		OrderBy(SERIES_TITLE_FIELD).
		All(&series)
	if err != nil {
		return nil, err
	}

	return series, nil
}
