package dbmodels

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type AgentsEntries map[string][]*REntriesAgents
type AgentsContents map[string][]*RContentsAgents

func FTS5SearchAgents(app core.App, query string) ([]*Agent, error) {
	a := []*Agent{}
	q := NormalizeQuery(query)
	req := IntoQueryRequests([]string{AGENTS_NAME_FIELD, AGENTS_PSEUDONYMS_FIELD, REFERENCES_FIELD, AGENTS_BIOGRAPHICAL_DATA_FIELD, ANNOTATION_FIELD}, q)

	if len(req) == 0 {
		return a, nil
	}

	ids, err := FTS5Search(app, AGENTS_TABLE, req...)
	if err != nil {
		return nil, err
	}

	idany := []any{}
	for _, id := range ids {
		idany = append(idany, id.ID)
	}

	err = app.RecordQuery(AGENTS_TABLE).
		Where(dbx.HashExp{ID_FIELD: idany}).
		All(&a)
	if err != nil {
		return nil, err
	}

	return a, nil
}

func AgentsForContents(app core.App, contents []*Content) (map[string]*Agent, AgentsContents, error) {
	cids := []any{}
	for _, c := range contents {
		cids = append(cids, c.Id)
	}

	relations := []*RContentsAgents{}
	err := app.RecordQuery(RelationTableName(CONTENTS_TABLE, AGENTS_TABLE)).
		Where(dbx.HashExp{CONTENTS_TABLE: cids}).
		All(&relations)
	if err != nil {
		return nil, nil, err
	}

	agentIds := []any{}
	for _, r := range relations {
		agentIds = append(agentIds, r.Agent())
	}

	agents := []*Agent{}
	err = app.RecordQuery(AGENTS_TABLE).
		Where(dbx.HashExp{ID_FIELD: agentIds}).
		All(&agents)
	if err != nil {
		return nil, nil, err
	}

	agentsMap := make(map[string]*Agent, len(agents))
	for _, a := range agents {
		agentsMap[a.Id] = a
	}

	relationMap := make(map[string][]*RContentsAgents, len(contents))
	for _, r := range relations {
		relationMap[r.Content()] = append(relationMap[r.Content()], r)
	}

	return agentsMap, relationMap, nil
}

func LettersForAgents(app core.App, filter string) ([]string, error) {
	letters := []core.Record{}
	ids := []string{}

	notToDo := dbx.Not(dbx.HashExp{EDITSTATE_FIELD: "ToDo"})

	if filter == "" || filter == "noorg" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.HashExp{AGENTS_CORP_FIELD: false}).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	} else if filter == "org" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.HashExp{AGENTS_CORP_FIELD: true}).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	} else if filter == "musik" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.Like(AGENTS_PROFESSION_FIELD, "Musik").Match(true, true)).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	} else if filter == "text" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.Like(AGENTS_PROFESSION_FIELD, "Text").Match(true, true)).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	} else if filter == "graphik" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.Like(AGENTS_PROFESSION_FIELD, "Graphik").Match(true, true)).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	} else if filter == "hrsg" {
		err := app.RecordQuery(AGENTS_TABLE).
			Select("upper(substr(" + AGENTS_NAME_FIELD + ", 1, 1)) AS id").
			Distinct(true).
			Where(dbx.Like(AGENTS_PROFESSION_FIELD, "Hrsg").Match(true, true)).
			AndWhere(notToDo).
			All(&letters)
		if err != nil {
			return nil, err
		}
	}

	for _, l := range letters {
		ids = append(ids, l.GetString("id"))
	}

	collator := collate.New(language.German, collate.Loose)
	collator.SortStrings(ids)

	return ids, nil
}

func BasicSearchAgents(app core.App, query string) ([]*Agent, []*Agent, error) {
	agents, err := TitleSearchAgents(app, query)
	if err != nil {
		return nil, nil, err
	}

	altagents, err := AltSearchAgents(app, query)
	if err != nil {
		return nil, nil, err
	}
	return agents, altagents, nil
}

func TitleSearchAgents(app core.App, query string) ([]*Agent, error) {
	agents := []*Agent{}
	err := app.RecordQuery(AGENTS_TABLE).
		Where(dbx.Like(AGENTS_NAME_FIELD, query).Match(true, true)).
		OrWhere(dbx.Like(AGENTS_PSEUDONYMS_FIELD, query).Match(true, true)).
		OrderBy(AGENTS_NAME_FIELD).
		All(&agents)
	if err != nil {
		return nil, err
	}

	return agents, nil
}

func AltSearchAgents(app core.App, query string) ([]*Agent, error) {
	agents := []*Agent{}
	err := app.RecordQuery(AGENTS_TABLE).
		Where(dbx.Like(ANNOTATION_FIELD, query).Match(true, true)).
		OrderBy(AGENTS_NAME_FIELD).
		All(&agents)
	if err != nil {
		return nil, err
	}

	return agents, nil
}

func AgentsForProfession(app core.App, profession string, letter string) ([]*Agent, error) {
	agents := []*Agent{}
	err := app.RecordQuery(AGENTS_TABLE).
		Where(dbx.Like(AGENTS_NAME_FIELD, letter).Match(false, true)).
		AndWhere(dbx.Like(AGENTS_PROFESSION_FIELD, profession).Match(true, true)).
		AndWhere(dbx.Not(dbx.HashExp{EDITSTATE_FIELD: "ToDo"})).
		OrderBy(AGENTS_NAME_FIELD).
		All(&agents)
	if err != nil {
		return nil, err
	}

	return agents, nil
}

func AgentsForOrg(app core.App, org bool, letter string) ([]*Agent, error) {
	agents := []*Agent{}
	err := app.RecordQuery(AGENTS_TABLE).
		Where(dbx.Like(AGENTS_NAME_FIELD, letter).Match(false, true)).
		AndWhere(dbx.HashExp{AGENTS_CORP_FIELD: org}).
		AndWhere(dbx.Not(dbx.HashExp{EDITSTATE_FIELD: "ToDo"})).
		OrderBy(AGENTS_NAME_FIELD).
		All(&agents)
	if err != nil {
		return nil, err
	}

	return agents, nil
}

// PublicAgents_IDs fetches agents by ID, excluding those with edit_state="ToDo".
func PublicAgents_IDs(app core.App, ids []any) ([]*Agent, error) {
	agents := []*Agent{}
	if len(ids) == 0 {
		return agents, nil
	}
	err := app.RecordQuery(AGENTS_TABLE).
		Where(dbx.HashExp{ID_FIELD: ids}).
		AndWhere(dbx.Not(dbx.HashExp{EDITSTATE_FIELD: "ToDo"})).
		All(&agents)
	return agents, err
}

// PublicAgentIDSet returns the subset of the given IDs that are publicly visible.
func PublicAgentIDSet(app core.App, ids []any) (map[string]struct{}, error) {
	if len(ids) == 0 {
		return map[string]struct{}{}, nil
	}
	rows := []struct {
		ID string `db:"id"`
	}{}
	err := app.DB().
		Select(ID_FIELD).
		From(AGENTS_TABLE).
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

type AgentCount struct {
	Count int    `db:"count"`
	ID    string `db:"id"`
}

func CountAgentsBaende(app core.App, ids []any) (map[string]int, error) {
	couns := []AgentCount{}
	err := app.RecordQuery(RelationTableName(ENTRIES_TABLE, AGENTS_TABLE)).
		Select("count(*) as count, " + AGENTS_TABLE + " as id").
		Where(dbx.HashExp{AGENTS_TABLE: ids}).
		GroupBy(AGENTS_TABLE).
		All(&couns)

	if err != nil {
		return nil, err
	}

	ret := make(map[string]int, len(couns))
	for _, c := range couns {
		ret[c.ID] = c.Count
	}

	return ret, nil
}

func CountAgentsContents(app core.App, ids []any) (map[string]int, error) {
	couns := []AgentCount{}
	err := app.RecordQuery(RelationTableName(CONTENTS_TABLE, AGENTS_TABLE)).
		Select("count(*) as count, " + AGENTS_TABLE + " as id").
		Where(dbx.HashExp{AGENTS_TABLE: ids}).
		GroupBy(AGENTS_TABLE).
		All(&couns)

	if err != nil {
		return nil, err
	}

	ret := make(map[string]int, len(couns))
	for _, c := range couns {
		ret[c.ID] = c.Count
	}

	return ret, nil
}
