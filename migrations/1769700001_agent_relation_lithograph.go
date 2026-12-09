package migrations

import (
	"fmt"
	"slices"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		return ensureAgentRelationTypes(app)
	}, func(app core.App) error {
		return nil
	})
}

func ensureAgentRelationTypes(app core.App) error {
	tables := []string{
		dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE),
		dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE),
	}

	for _, table := range tables {
		collection, err := app.FindCollectionByNameOrId(table)
		if err != nil {
			return fmt.Errorf("find %s collection: %w", table, err)
		}

		field, ok := collection.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
		if !ok || field == nil {
			return fmt.Errorf("find %s select field on %s", dbmodels.RELATION_TYPE_FIELD, table)
		}

		changed := false
		for _, value := range dbmodels.AGENT_RELATIONS {
			if !slices.Contains(field.Values, value) {
				field.Values = append(field.Values, value)
				changed = true
			}
		}

		if !changed {
			continue
		}

		if err := app.Save(collection); err != nil {
			return fmt.Errorf("save %s collection: %w", table, err)
		}
	}

	return nil
}
