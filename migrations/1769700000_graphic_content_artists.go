package migrations

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

const (
	graphicAgentAuthorRole = "Autor:in"
	graphicAgentArtistRole = "Künstler:in"
	graphicAgentBatchSize  = 500
)

func init() {
	m.Register(func(app core.App) error {
		updated, err := migrateGraphicContentAgentsToArtist(app)
		if err != nil {
			return err
		}
		app.Logger().Info("Migrated graphic content agent relations to Künstler:in", "updated", updated)
		return nil
	}, func(app core.App) error {
		return nil
	})
}

func migrateGraphicContentAgentsToArtist(app core.App) (int64, error) {
	relTable := dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE)
	if _, err := app.FindCollectionByNameOrId(dbmodels.CONTENTS_TABLE); err != nil {
		return 0, fmt.Errorf("find %s collection: %w", dbmodels.CONTENTS_TABLE, err)
	}
	if _, err := app.FindCollectionByNameOrId(relTable); err != nil {
		return 0, fmt.Errorf("find %s collection: %w", relTable, err)
	}

	rows := []struct {
		ID           string `db:"id"`
		MusenalmType string `db:"musenalm_type"`
	}{}

	query := fmt.Sprintf(
		"SELECT %s AS id, %s AS musenalm_type FROM %s WHERE %s LIKE {:graphik} OR %s LIKE {:graphPrefix}",
		dbmodels.ID_FIELD,
		dbmodels.MUSENALM_INHALTE_TYPE_FIELD,
		dbmodels.CONTENTS_TABLE,
		dbmodels.MUSENALM_INHALTE_TYPE_FIELD,
		dbmodels.MUSENALM_INHALTE_TYPE_FIELD,
	)
	if err := app.DB().NewQuery(query).Bind(dbx.Params{
		"graphik":     "%Graphik%",
		"graphPrefix": "%graph.%",
	}).All(&rows); err != nil {
		return 0, fmt.Errorf("query graphic contents: %w", err)
	}

	graphicIDs := make([]any, 0, len(rows))
	for _, row := range rows {
		if slices.ContainsFunc(parseMusenalmTypes(row.MusenalmType), isGraphicContentType) {
			graphicIDs = append(graphicIDs, row.ID)
		}
	}

	if len(graphicIDs) == 0 {
		return 0, nil
	}

	now := types.NowDateTime().String()
	var totalUpdated int64

	for start := 0; start < len(graphicIDs); start += graphicAgentBatchSize {
		end := min(start+graphicAgentBatchSize, len(graphicIDs))
		batch := graphicIDs[start:end]

		res, err := app.DB().Update(
			relTable,
			dbx.Params{
				dbmodels.RELATION_TYPE_FIELD: graphicAgentArtistRole,
				dbmodels.UPDATED_FIELD:       now,
			},
			dbx.And(
				dbx.HashExp{dbmodels.RELATION_TYPE_FIELD: graphicAgentAuthorRole},
				dbx.In(dbmodels.CONTENTS_TABLE, batch...),
			),
		).Execute()
		if err != nil {
			return totalUpdated, fmt.Errorf("update %s for graphic contents: %w", relTable, err)
		}

		affected, err := res.RowsAffected()
		if err == nil {
			totalUpdated += affected
		}
	}

	return totalUpdated, nil
}

func parseMusenalmTypes(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var values []string
		if err := json.Unmarshal([]byte(trimmed), &values); err == nil {
			return values
		}
	}
	return []string{trimmed}
}

func isGraphicContentType(cat string) bool {
	return cat == "Graphik" || strings.HasPrefix(cat, "graph.")
}
