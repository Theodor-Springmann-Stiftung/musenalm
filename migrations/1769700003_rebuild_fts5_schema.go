package migrations

import (
	"fmt"

	"github.com/Theodor-Springmann-Stiftung/musenalm/helpers/imports"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
)

func init() {
	m.Register(func(app core.App) error {
		return rebuildFTS5SchemaMigration(app)
	}, func(app core.App) error {
		return nil
	})
}

func rebuildFTS5SchemaMigration(app core.App) error {
	app.Logger().Info("Rebuilding FTS5 tables with updated schema (UNINDEXED id, public_* columns, entry years, pseudonyms, decoded annotations)")
	if err := imports.RebuildFTSFromScratchSync(app); err != nil {
		return fmt.Errorf("rebuild FTS5 tables: %w", err)
	}
	return nil
}
