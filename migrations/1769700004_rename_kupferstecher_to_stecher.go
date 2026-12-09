package migrations

import (
	"fmt"
	"slices"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

const (
	legacyKupferstecherRole = "Kupferstecher:in"
	stecherRole             = "Stecher:in"
)

func init() {
	m.Register(func(app core.App) error {
		updated, deduplicated, err := renameKupferstecherToStecher(app)
		if err != nil {
			return err
		}
		app.Logger().Info(
			"Renamed Kupferstecher:in to Stecher:in",
			"updated", updated,
			"deduplicated", deduplicated,
		)
		return nil
	}, func(app core.App) error {
		return nil
	})
}

type agentRelationTarget struct {
	ownerField string
	tableName  string
}

func renameKupferstecherToStecher(app core.App) (int64, int64, error) {
	targets := []agentRelationTarget{
		{
			ownerField: dbmodels.ENTRIES_TABLE,
			tableName:  dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE),
		},
		{
			ownerField: dbmodels.CONTENTS_TABLE,
			tableName:  dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE),
		},
	}

	// Step 1: Add Stecher:in (and Maler:in / any other dbmodels.AGENT_RELATIONS) while keeping Kupferstecher:in temporarily.
	for _, target := range targets {
		col, err := app.FindCollectionByNameOrId(target.tableName)
		if err != nil {
			return 0, 0, fmt.Errorf("find %s collection: %w", target.tableName, err)
		}
		field, ok := col.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
		if !ok || field == nil {
			return 0, 0, fmt.Errorf("find %s select field on %s", dbmodels.RELATION_TYPE_FIELD, target.tableName)
		}

		changed := false
		for _, val := range dbmodels.AGENT_RELATIONS {
			if !slices.Contains(field.Values, val) {
				field.Values = append(field.Values, val)
				changed = true
			}
		}
		if changed {
			if err := app.Save(col); err != nil {
				return 0, 0, fmt.Errorf("add new relation types on %s: %w", target.tableName, err)
			}
		}
	}

	// Step 2: Reassign all Kupferstecher:in rows to Stecher:in across both relation tables.
	now := types.NowDateTime().String()
	var totalUpdated int64
	var totalDeduplicated int64

	for _, target := range targets {
		type relRow struct {
			ID      string `db:"id"`
			OwnerID string `db:"owner_id"`
			AgentID string `db:"agent_id"`
		}
		var legacyRows []relRow
		selectSQL := fmt.Sprintf(
			"SELECT %s AS id, %s AS owner_id, %s AS agent_id FROM %s WHERE %s = {:legacy}",
			dbmodels.ID_FIELD,
			target.ownerField,
			dbmodels.AGENTS_TABLE,
			target.tableName,
			dbmodels.RELATION_TYPE_FIELD,
		)
		if err := app.DB().NewQuery(selectSQL).Bind(dbx.Params{
			"legacy": legacyKupferstecherRole,
		}).All(&legacyRows); err != nil {
			return totalUpdated, totalDeduplicated, fmt.Errorf("query %s legacy roles: %w", target.tableName, err)
		}

		for _, row := range legacyRows {
			var existingCount int
			checkSQL := fmt.Sprintf(
				"SELECT COUNT(*) FROM %s WHERE %s = {:owner} AND %s = {:agent} AND %s = {:stecher}",
				target.tableName,
				target.ownerField,
				dbmodels.AGENTS_TABLE,
				dbmodels.RELATION_TYPE_FIELD,
			)
			if err := app.DB().NewQuery(checkSQL).Bind(dbx.Params{
				"owner":   row.OwnerID,
				"agent":   row.AgentID,
				"stecher": stecherRole,
			}).Row(&existingCount); err != nil {
				return totalUpdated, totalDeduplicated, fmt.Errorf("check existing Stecher:in on %s: %w", target.tableName, err)
			}

			if existingCount > 0 {
				if _, err := app.DB().Delete(target.tableName, dbx.HashExp{
					dbmodels.ID_FIELD: row.ID,
				}).Execute(); err != nil {
					return totalUpdated, totalDeduplicated, fmt.Errorf("delete duplicate Kupferstecher:in %s on %s: %w", row.ID, target.tableName, err)
				}
				totalDeduplicated++
				continue
			}

			res, err := app.DB().Update(
				target.tableName,
				dbx.Params{
					dbmodels.RELATION_TYPE_FIELD: stecherRole,
					dbmodels.UPDATED_FIELD:       now,
				},
				dbx.HashExp{dbmodels.ID_FIELD: row.ID},
			).Execute()
			if err != nil {
				return totalUpdated, totalDeduplicated, fmt.Errorf("update %s row %s to Stecher:in: %w", target.tableName, row.ID, err)
			}
			if affected, err := res.RowsAffected(); err == nil {
				totalUpdated += affected
			}
		}
	}

	// Step 3: Remove Kupferstecher:in from the allowed select values on both collections.
	for _, target := range targets {
		col, err := app.FindCollectionByNameOrId(target.tableName)
		if err != nil {
			return totalUpdated, totalDeduplicated, fmt.Errorf("reload %s collection: %w", target.tableName, err)
		}
		field, ok := col.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
		if !ok || field == nil {
			return totalUpdated, totalDeduplicated, fmt.Errorf("reload %s select field on %s", dbmodels.RELATION_TYPE_FIELD, target.tableName)
		}

		filtered := make([]string, 0, len(field.Values))
		removed := false
		for _, val := range field.Values {
			if val == legacyKupferstecherRole {
				removed = true
				continue
			}
			filtered = append(filtered, val)
		}
		if removed {
			field.Values = filtered
			if err := app.Save(col); err != nil {
				return totalUpdated, totalDeduplicated, fmt.Errorf("remove Kupferstecher:in from %s: %w", target.tableName, err)
			}
		}
	}

	return totalUpdated, totalDeduplicated, nil
}
