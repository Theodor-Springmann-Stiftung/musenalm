package migrations

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		return applyFTS5RowIDsAndItemsEntryMigration(app)
	}, func(app core.App) error {
		_, err := app.DB().NewQuery("DROP TABLE IF EXISTS " + dbmodels.FTS5_ROWIDS_TABLE).Execute()
		return err
	})
}

func applyFTS5RowIDsAndItemsEntryMigration(app core.App) error {
	if err := ensureItemsEntriesSingleSelect(app); err != nil {
		return err
	}
	if err := dbmodels.SyncFTS5RowIDs(app); err != nil {
		return fmt.Errorf("sync fts5_rowids: %w", err)
	}
	return nil
}

func ensureItemsEntriesSingleSelect(app core.App) error {
	collection, err := app.FindCollectionByNameOrId(dbmodels.ITEMS_TABLE)
	if err != nil {
		return fmt.Errorf("find %s collection: %w", dbmodels.ITEMS_TABLE, err)
	}

	var jsonRows []struct {
		ID      string `db:"id"`
		Entries string `db:"entries"`
	}
	if err := app.DB().NewQuery(
		"SELECT id, " + dbmodels.ENTRIES_TABLE + " AS entries FROM " + dbmodels.ITEMS_TABLE + " WHERE " + dbmodels.ENTRIES_TABLE + " LIKE '[%'",
	).All(&jsonRows); err != nil {
		return fmt.Errorf("scan legacy json items.entries: %w", err)
	}

	for _, row := range jsonRows {
		var ids []string
		if err := json.Unmarshal([]byte(row.Entries), &ids); err != nil {
			return fmt.Errorf("unmarshal items.entries for %s: %w", row.ID, err)
		}
		cleaned := make([]string, 0, len(ids))
		for _, id := range ids {
			if trimmed := strings.TrimSpace(id); trimmed != "" {
				cleaned = append(cleaned, trimmed)
			}
		}
		if len(cleaned) > 1 {
			return fmt.Errorf("item %s references %d entries (%v); expected at most 1", row.ID, len(cleaned), cleaned)
		}
		target := ""
		if len(cleaned) == 1 {
			target = cleaned[0]
		}
		if _, err := app.DB().NewQuery(
			"UPDATE " + dbmodels.ITEMS_TABLE + " SET " + dbmodels.ENTRIES_TABLE + " = {:entry} WHERE id = {:id}",
		).Bind(dbx.Params{
			"entry": target,
			"id":    row.ID,
		}).Execute(); err != nil {
			return fmt.Errorf("normalize items.entries for %s: %w", row.ID, err)
		}
	}

	field, ok := collection.Fields.GetByName(dbmodels.ENTRIES_TABLE).(*core.RelationField)
	if !ok {
		return fmt.Errorf("find %s relation field on %s", dbmodels.ENTRIES_TABLE, dbmodels.ITEMS_TABLE)
	}

	changed := false
	if field.MaxSelect != 1 {
		field.MaxSelect = 1
		changed = true
	}

	idxName := "idx_items_entries_bin"
	idxSQL := fmt.Sprintf("CREATE INDEX %s ON %s (%s)", idxName, dbmodels.ITEMS_TABLE, dbmodels.ENTRIES_TABLE)
	if !hasCollectionIndex(collection.Indexes, idxName, idxSQL) {
		collection.Indexes = append(collection.Indexes, idxSQL)
		changed = true
	}

	if !changed {
		return nil
	}

	if err := app.Save(collection); err != nil {
		return fmt.Errorf("save %s collection: %w", dbmodels.ITEMS_TABLE, err)
	}
	return nil
}
