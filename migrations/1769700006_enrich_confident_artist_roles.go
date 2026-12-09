package migrations

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	m "ganigeorgiev.com/pocketbase/pocketbase/migrations"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

//go:embed data/artist_roles_gt90.tsv.gz
var artistRolesGT90Gzip []byte

type artistRoleEnrichment struct {
	ContentMusenalmID int64
	AgentMusenalmID   int64
	Roles             []string
}

type artistRoleEnrichmentStats struct {
	Updated      int64
	Inserted     int64
	Deduplicated int64
	Skipped      int64
}

func init() {
	m.Register(func(app core.App) error {
		entries, err := loadEmbeddedArtistRolesGT90()
		if err != nil {
			return err
		}
		stats, err := applyConfidentArtistRoles(app, entries)
		if err != nil {
			return err
		}
		app.Logger().Info(
			"Applied >90% confidence artist role enrichment (matched by musenalm_id)",
			"dataset_entries", len(entries),
			"updated", stats.Updated,
			"inserted_double_roles", stats.Inserted,
			"deduplicated", stats.Deduplicated,
			"skipped", stats.Skipped,
		)
		return nil
	}, func(app core.App) error {
		return nil
	})
}

func loadEmbeddedArtistRolesGT90() ([]artistRoleEnrichment, error) {
	return parseArtistRolesTSVGzip(artistRolesGT90Gzip)
}

func parseArtistRolesTSVGzip(compressed []byte) ([]artistRoleEnrichment, error) {
	gz, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("open gzip artist roles dataset: %w", err)
	}
	defer gz.Close()

	entries := make([]artistRoleEnrichment, 0, 18000)
	scanner := bufio.NewScanner(gz)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid TSV line %d: expected 3 columns, got %d", lineNum, len(parts))
		}
		contentMID, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid content musenalm_id on line %d: %w", lineNum, err)
		}
		agentMID, err := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid agent musenalm_id on line %d: %w", lineNum, err)
		}
		rawRoles := strings.Split(parts[2], ",")
		roles := make([]string, 0, len(rawRoles))
		for _, r := range rawRoles {
			r = strings.TrimSpace(r)
			if r != "" && !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
		if len(roles) == 0 {
			continue
		}
		entries = append(entries, artistRoleEnrichment{
			ContentMusenalmID: contentMID,
			AgentMusenalmID:   agentMID,
			Roles:             roles,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read gzip artist roles dataset: %w", err)
	}
	return entries, nil
}

func applyConfidentArtistRoles(app core.App, entries []artistRoleEnrichment) (artistRoleEnrichmentStats, error) {
	var stats artistRoleEnrichmentStats
	if len(entries) == 0 {
		return stats, nil
	}

	relTable := dbmodels.RelationTableName(dbmodels.CONTENTS_TABLE, dbmodels.AGENTS_TABLE)
	relCol, err := app.FindCollectionByNameOrId(relTable)
	if err != nil {
		return stats, fmt.Errorf("find %s collection: %w", relTable, err)
	}

	typeField, ok := relCol.Fields.GetByName(dbmodels.RELATION_TYPE_FIELD).(*core.SelectField)
	if !ok || typeField == nil {
		return stats, fmt.Errorf("find %s select field on %s", dbmodels.RELATION_TYPE_FIELD, relTable)
	}

	// Verify all target roles are allowed on R_contents_agents.type before modifying data.
	for _, entry := range entries {
		for _, role := range entry.Roles {
			if !slices.Contains(typeField.Values, role) {
				return stats, fmt.Errorf("role %q is not in %s.%s allowed values %v", role, relTable, dbmodels.RELATION_TYPE_FIELD, typeField.Values)
			}
		}
	}

	// Build musenalm_id -> PocketBase id lookup maps for contents and agents.
	type idPair struct {
		ID         string `db:"id"`
		MusenalmID int64  `db:"musenalm_id"`
	}

	var contentPairs []idPair
	contentSQL := fmt.Sprintf(
		"SELECT %s AS id, CAST(%s AS INTEGER) AS musenalm_id FROM %s WHERE %s IS NOT NULL",
		dbmodels.ID_FIELD,
		dbmodels.MUSENALMID_FIELD,
		dbmodels.CONTENTS_TABLE,
		dbmodels.MUSENALMID_FIELD,
	)
	if err := app.DB().NewQuery(contentSQL).All(&contentPairs); err != nil {
		return stats, fmt.Errorf("load %s musenalm_ids: %w", dbmodels.CONTENTS_TABLE, err)
	}
	contentIDByMID := make(map[int64]string, len(contentPairs))
	for _, p := range contentPairs {
		if p.MusenalmID != 0 {
			contentIDByMID[p.MusenalmID] = p.ID
		}
	}

	var agentPairs []idPair
	agentSQL := fmt.Sprintf(
		"SELECT %s AS id, CAST(%s AS INTEGER) AS musenalm_id FROM %s WHERE %s IS NOT NULL",
		dbmodels.ID_FIELD,
		dbmodels.MUSENALMID_FIELD,
		dbmodels.AGENTS_TABLE,
		dbmodels.MUSENALMID_FIELD,
	)
	if err := app.DB().NewQuery(agentSQL).All(&agentPairs); err != nil {
		return stats, fmt.Errorf("load %s musenalm_ids: %w", dbmodels.AGENTS_TABLE, err)
	}
	agentIDByMID := make(map[int64]string, len(agentPairs))
	for _, p := range agentPairs {
		if p.MusenalmID != 0 {
			agentIDByMID[p.MusenalmID] = p.ID
		}
	}

	type existingRel struct {
		ID          string `db:"id"`
		ContentID   string `db:"contents"`
		AgentID     string `db:"agents"`
		Type        string `db:"type"`
		Conjecture  bool   `db:"conjecture"`
		Uncertain   bool   `db:"uncertain"`
		Annotation  string `db:"annotation"`
		EditComment string `db:"edit_comment"`
	}

	var existingRows []existingRel
	selectSQL := fmt.Sprintf(
		"SELECT %s, %s, %s, %s, %s, %s, %s, %s FROM %s",
		dbmodels.ID_FIELD,
		dbmodels.CONTENTS_TABLE,
		dbmodels.AGENTS_TABLE,
		dbmodels.RELATION_TYPE_FIELD,
		dbmodels.RELATION_CONJECTURE_FIELD,
		dbmodels.RELATION_UNCERTAIN_FIELD,
		dbmodels.ANNOTATION_FIELD,
		dbmodels.COMMENT_FIELD,
		relTable,
	)
	if err := app.DB().NewQuery(selectSQL).All(&existingRows); err != nil {
		return stats, fmt.Errorf("load %s rows: %w", relTable, err)
	}

	type contentAgentKey struct {
		contentID string
		agentID   string
	}

	byID := make(map[string]existingRel, len(existingRows))
	rolesByPair := make(map[contentAgentKey]map[string]struct{}, len(existingRows))
	kuenstlerByPair := make(map[contentAgentKey][]string)

	for _, row := range existingRows {
		byID[row.ID] = row
		key := contentAgentKey{contentID: row.ContentID, agentID: row.AgentID}
		if rolesByPair[key] == nil {
			rolesByPair[key] = make(map[string]struct{}, 2)
		}
		rolesByPair[key][row.Type] = struct{}{}
		if row.Type == graphicAgentArtistRole {
			kuenstlerByPair[key] = append(kuenstlerByPair[key], row.ID)
		}
	}

	consumedIDs := make(map[string]struct{}, len(entries))
	now := types.NowDateTime().String()

	err = app.RunInTransaction(func(txApp core.App) error {
		txRelCol, err := txApp.FindCollectionByNameOrId(relTable)
		if err != nil {
			return fmt.Errorf("reload %s in transaction: %w", relTable, err)
		}

		for _, entry := range entries {
			contentID, okC := contentIDByMID[entry.ContentMusenalmID]
			agentID, okA := agentIDByMID[entry.AgentMusenalmID]
			if !okC || !okA {
				stats.Skipped++
				continue
			}

			key := contentAgentKey{contentID: contentID, agentID: agentID}

			// Find an unclaimed Künstler:in relation for this (content, agent) pair.
			var target existingRel
			found := false
			for _, candID := range kuenstlerByPair[key] {
				if _, used := consumedIDs[candID]; !used {
					target = byID[candID]
					found = true
					break
				}
			}
			if !found {
				stats.Skipped++
				continue
			}

			consumedIDs[target.ID] = struct{}{}

			existingForPair := rolesByPair[key]
			if existingForPair == nil {
				existingForPair = make(map[string]struct{})
				rolesByPair[key] = existingForPair
			}

			missingRoles := make([]string, 0, len(entry.Roles))
			for _, role := range entry.Roles {
				if role == graphicAgentArtistRole {
					continue
				}
				if _, exists := existingForPair[role]; !exists {
					missingRoles = append(missingRoles, role)
				}
			}

			if len(missingRoles) == 0 {
				// All target roles already exist for (content, agent); drop the redundant Künstler:in row.
				if _, err := txApp.DB().Delete(relTable, dbx.HashExp{
					dbmodels.ID_FIELD: target.ID,
				}).Execute(); err != nil {
					return fmt.Errorf("delete redundant Künstler:in row %s: %w", target.ID, err)
				}
				stats.Deduplicated++
				continue
			}

			// Update the existing Künstler:in row to the first role.
			firstRole := missingRoles[0]
			if _, err := txApp.DB().Update(
				relTable,
				dbx.Params{
					dbmodels.RELATION_TYPE_FIELD: firstRole,
					dbmodels.UPDATED_FIELD:       now,
				},
				dbx.HashExp{dbmodels.ID_FIELD: target.ID},
			).Execute(); err != nil {
				return fmt.Errorf("update %s row %s to %s: %w", relTable, target.ID, firstRole, err)
			}
			existingForPair[firstRole] = struct{}{}
			stats.Updated++

			// Insert additional rows for double/multi roles, preserving relation metadata.
			for _, extraRole := range missingRoles[1:] {
				extraRec := core.NewRecord(txRelCol)
				extraRec.Set(dbmodels.CONTENTS_TABLE, target.ContentID)
				extraRec.Set(dbmodels.AGENTS_TABLE, target.AgentID)
				extraRec.Set(dbmodels.RELATION_TYPE_FIELD, extraRole)
				extraRec.Set(dbmodels.RELATION_CONJECTURE_FIELD, target.Conjecture)
				extraRec.Set(dbmodels.RELATION_UNCERTAIN_FIELD, target.Uncertain)
				extraRec.Set(dbmodels.ANNOTATION_FIELD, target.Annotation)
				extraRec.Set(dbmodels.COMMENT_FIELD, target.EditComment)
				if err := txApp.Save(extraRec); err != nil {
					return fmt.Errorf("insert double-role %s for content_mid=%d agent_mid=%d: %w", extraRole, entry.ContentMusenalmID, entry.AgentMusenalmID, err)
				}
				existingForPair[extraRole] = struct{}{}
				stats.Inserted++
			}
		}

		return nil
	})
	if err != nil {
		return stats, err
	}

	return stats, nil
}
