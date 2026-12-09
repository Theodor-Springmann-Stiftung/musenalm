package migrations

import (
	"fmt"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		return ensureSeriesEntryOrderField(app)
	}, func(app core.App) error {
		return nil
	})
}

func ensureSeriesEntryOrderField(app core.App) error {
	collection, err := app.FindCollectionByNameOrId(dbmodels.SERIES_TABLE)
	if err != nil {
		return fmt.Errorf("find series collection: %w", err)
	}

	if collection.Fields.GetByName(dbmodels.SERIES_ENTRY_ORDER_FIELD) != nil {
		return nil
	}

	collection.Fields.Add(&core.JSONField{Name: dbmodels.SERIES_ENTRY_ORDER_FIELD, Required: false})
	return app.Save(collection)
}
