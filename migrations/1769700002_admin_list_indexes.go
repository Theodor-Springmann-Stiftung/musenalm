package migrations

import (
	"fmt"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/dbutils"
)

type collectionIndexSpec struct {
	table   string
	indexes []struct {
		name string
		sql  string
	}
}

func init() {
	m.Register(func(app core.App) error {
		return ensureAdminListIndexes(app)
	}, func(app core.App) error {
		return nil
	})
}

func ensureAdminListIndexes(app core.App) error {
	rContentsAgents := dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE)
	rEntriesAgents := dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE)
	rEntriesSeries := dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.SERIES_TABLE)

	specs := []collectionIndexSpec{
		{
			table: rContentsAgents,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_" + rContentsAgents + "_contents_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_contents_bin ON %s (%s)", rContentsAgents, rContentsAgents, dbmodels.CONTENTS_TABLE),
				},
				{
					name: "idx_" + rContentsAgents + "_agents_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_agents_bin ON %s (%s)", rContentsAgents, rContentsAgents, dbmodels.AGENTS_TABLE),
				},
			},
		},
		{
			table: rEntriesAgents,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_" + rEntriesAgents + "_entries_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_entries_bin ON %s (%s)", rEntriesAgents, rEntriesAgents, dbmodels.ENTRIES_TABLE),
				},
				{
					name: "idx_" + rEntriesAgents + "_agents_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_agents_bin ON %s (%s)", rEntriesAgents, rEntriesAgents, dbmodels.AGENTS_TABLE),
				},
			},
		},
		{
			table: rEntriesSeries,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_" + rEntriesSeries + "_entries_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_entries_bin ON %s (%s)", rEntriesSeries, rEntriesSeries, dbmodels.ENTRIES_TABLE),
				},
				{
					name: "idx_" + rEntriesSeries + "_series_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_%s_series_bin ON %s (%s)", rEntriesSeries, rEntriesSeries, dbmodels.SERIES_TABLE),
				},
			},
		},
		{
			table: dbmodels.CONTENTS_TABLE,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_contents_entries_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_contents_entries_bin ON %s (%s)", dbmodels.CONTENTS_TABLE, dbmodels.ENTRIES_TABLE),
				},
				{
					name: "idx_contents_edit_state",
					sql:  fmt.Sprintf("CREATE INDEX idx_contents_edit_state ON %s (%s)", dbmodels.CONTENTS_TABLE, dbmodels.EDITSTATE_FIELD),
				},
				{
					name: "idx_contents_entries_edit_state",
					sql:  fmt.Sprintf("CREATE INDEX idx_contents_entries_edit_state ON %s (%s, %s)", dbmodels.CONTENTS_TABLE, dbmodels.ENTRIES_TABLE, dbmodels.EDITSTATE_FIELD),
				},
			},
		},
		{
			table: dbmodels.ITEMS_TABLE,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_items_entries_bin",
					sql:  fmt.Sprintf("CREATE INDEX idx_items_entries_bin ON %s (%s)", dbmodels.ITEMS_TABLE, dbmodels.ENTRIES_TABLE),
				},
			},
		},
		{
			table: dbmodels.AGENTS_TABLE,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_agents_name_nocase_id",
					sql:  fmt.Sprintf("CREATE INDEX idx_agents_name_nocase_id ON %s (%s COLLATE NOCASE, %s)", dbmodels.AGENTS_TABLE, dbmodels.AGENTS_NAME_FIELD, dbmodels.ID_FIELD),
				},
				{
					name: "idx_agents_edit_state",
					sql:  fmt.Sprintf("CREATE INDEX idx_agents_edit_state ON %s (%s)", dbmodels.AGENTS_TABLE, dbmodels.EDITSTATE_FIELD),
				},
			},
		},
		{
			table: dbmodels.PLACES_TABLE,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_places_name_nocase_id",
					sql:  fmt.Sprintf("CREATE INDEX idx_places_name_nocase_id ON %s (%s COLLATE NOCASE, %s)", dbmodels.PLACES_TABLE, dbmodels.PLACES_NAME_FIELD, dbmodels.ID_FIELD),
				},
				{
					name: "idx_places_edit_state",
					sql:  fmt.Sprintf("CREATE INDEX idx_places_edit_state ON %s (%s)", dbmodels.PLACES_TABLE, dbmodels.EDITSTATE_FIELD),
				},
			},
		},
		{
			table: dbmodels.SERIES_TABLE,
			indexes: []struct {
				name string
				sql  string
			}{
				{
					name: "idx_series_title_nocase_id",
					sql:  fmt.Sprintf("CREATE INDEX idx_series_title_nocase_id ON %s (%s COLLATE NOCASE, %s)", dbmodels.SERIES_TABLE, dbmodels.SERIES_TITLE_FIELD, dbmodels.ID_FIELD),
				},
				{
					name: "idx_series_edit_state",
					sql:  fmt.Sprintf("CREATE INDEX idx_series_edit_state ON %s (%s)", dbmodels.SERIES_TABLE, dbmodels.EDITSTATE_FIELD),
				},
				{
					name: "idx_series_updated",
					sql:  fmt.Sprintf("CREATE INDEX idx_series_updated ON %s (%s)", dbmodels.SERIES_TABLE, dbmodels.UPDATED_FIELD),
				},
			},
		},
	}

	for _, spec := range specs {
		collection, err := app.FindCollectionByNameOrId(spec.table)
		if err != nil {
			return fmt.Errorf("find %s collection: %w", spec.table, err)
		}

		changed := false
		for _, idx := range spec.indexes {
			if hasCollectionIndex(collection.Indexes, idx.name, idx.sql) {
				continue
			}
			collection.Indexes = append(collection.Indexes, idx.sql)
			changed = true
		}

		if !changed {
			continue
		}

		if err := app.Save(collection); err != nil {
			return fmt.Errorf("save %s indexes: %w", spec.table, err)
		}
	}

	return nil
}

func hasCollectionIndex(indexes []string, indexName string, indexSQL string) bool {
	candidate := dbutils.ParseIndex(indexSQL)
	candidateDef := canonicalIndexDef(candidate)
	for _, raw := range indexes {
		existing := dbutils.ParseIndex(raw)
		if strings.EqualFold(existing.IndexName, indexName) || strings.Contains(raw, indexName) {
			return true
		}
		if candidateDef != "" && canonicalIndexDef(existing) == candidateDef {
			return true
		}
	}
	return false
}

func canonicalIndexDef(idx dbutils.Index) string {
	if !idx.IsValid() {
		return ""
	}
	idx.SchemaName = "validator"
	idx.IndexName = "validator"
	return idx.Build()
}
