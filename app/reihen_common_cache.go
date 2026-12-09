package app

import (
	"slices"
	"strings"
	"time"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type ReihenFilterAgent struct {
	ID               string `json:"id"`
	MusenalmID       int    `json:"musenalm_id,omitempty"`
	Name             string `json:"name"`
	CorporateBody    bool   `json:"corporate_body"`
	BiographicalData string `json:"biographical_data"`
}

type ReihenFilterPlace struct {
	ID         string `json:"id"`
	MusenalmID int    `json:"musenalm_id,omitempty"`
	Name       string `json:"name"`
}

type ReihenCommonCache struct {
	Years    []int
	Letters  []string
	Agents   []ReihenFilterAgent
	Places   []ReihenFilterPlace
	CachedAt time.Time
}

func (app *App) ResetReihenCommonCache() {
	app.ScheduleReihenCommonCacheRebuild()
}

func (app *App) ScheduleReihenCommonCacheRebuild() {
	app.reihenCommonCacheRefreshMutex.Lock()
	app.reihenCommonCacheRefreshQueued = true
	if app.reihenCommonCacheRefreshRun {
		app.reihenCommonCacheRefreshMutex.Unlock()
		return
	}
	app.reihenCommonCacheRefreshRun = true
	app.reihenCommonCacheRefreshMutex.Unlock()

	go app.runReihenCommonCacheRefreshLoop()
}

func (app *App) runReihenCommonCacheRefreshLoop() {
	for {
		app.reihenCommonCacheRefreshMutex.Lock()
		app.reihenCommonCacheRefreshQueued = false
		app.reihenCommonCacheRefreshMutex.Unlock()

		if _, err := app.rebuildReihenCommonCache(); err != nil {
			app.PB.Logger().Error("failed to rebuild reihen common cache", "error", err)
		}

		app.reihenCommonCacheRefreshMutex.Lock()
		if app.reihenCommonCacheRefreshQueued {
			app.reihenCommonCacheRefreshMutex.Unlock()
			continue
		}
		app.reihenCommonCacheRefreshRun = false
		app.reihenCommonCacheRefreshMutex.Unlock()
		return
	}
}

func (app *App) EnsureReihenCommonCache() (*ReihenCommonCache, error) {
	if cache := app.reihenCommonCache.Load(); cache != nil {
		return cache, nil
	}

	app.reihenCommonCacheBuildMutex.Lock()
	defer app.reihenCommonCacheBuildMutex.Unlock()

	if cache := app.reihenCommonCache.Load(); cache != nil {
		return cache, nil
	}

	cache, err := app.nextReihenCommonCacheSnapshot()
	if err != nil {
		return nil, err
	}
	app.reihenCommonCache.Store(cache)
	return cache, nil
}

func (app *App) rebuildReihenCommonCache() (*ReihenCommonCache, error) {
	app.reihenCommonCacheBuildMutex.Lock()
	defer app.reihenCommonCacheBuildMutex.Unlock()

	cache, err := app.nextReihenCommonCacheSnapshot()
	if err != nil {
		return nil, err
	}
	app.reihenCommonCache.Store(cache)
	return cache, nil
}

func (app *App) nextReihenCommonCacheSnapshot() (*ReihenCommonCache, error) {
	if app.reihenCommonCacheBuildFunc != nil {
		return app.reihenCommonCacheBuildFunc()
	}
	return buildReihenCommonCache(app.PB.App)
}

func (app *App) GetReihenCommonCache() (*ReihenCommonCache, error) {
	return app.EnsureReihenCommonCache()
}

func buildReihenCommonCache(pbApp core.App) (*ReihenCommonCache, error) {
	agents, err := loadReihenFilterAgents(pbApp)
	if err != nil {
		return nil, err
	}

	places, err := loadReihenFilterPlaces(pbApp)
	if err != nil {
		return nil, err
	}

	letters, err := loadReihenFilterLetters(pbApp)
	if err != nil {
		return nil, err
	}

	years, err := loadReihenFilterYears(pbApp)
	if err != nil {
		return nil, err
	}

	return &ReihenCommonCache{
		Years:    years,
		Letters:  letters,
		Agents:   agents,
		Places:   places,
		CachedAt: time.Now(),
	}, nil
}

func loadReihenFilterAgents(pbApp core.App) ([]ReihenFilterAgent, error) {
	relTable := dbmodels.RelationTableName(dbmodels.ENTRIES_TABLE, dbmodels.AGENTS_TABLE)
	rows := []struct {
		ID               string `db:"id"`
		MusenalmID       int    `db:"musenalm_id"`
		Name             string `db:"name"`
		CorporateBody    bool   `db:"corporate_body"`
		BiographicalData string `db:"biographical_data"`
	}{}

	query := "SELECT DISTINCT a." + dbmodels.ID_FIELD + " AS id, " +
		"a." + dbmodels.MUSENALMID_FIELD + " AS musenalm_id, " +
		"a." + dbmodels.AGENTS_NAME_FIELD + " AS name, " +
		"a." + dbmodels.AGENTS_CORP_FIELD + " AS corporate_body, " +
		"a." + dbmodels.AGENTS_BIOGRAPHICAL_DATA_FIELD + " AS biographical_data " +
		"FROM " + dbmodels.AGENTS_TABLE + " a " +
		"INNER JOIN " + relTable + " r ON r." + dbmodels.AGENTS_TABLE + " = a." + dbmodels.ID_FIELD + " " +
		"WHERE a." + dbmodels.EDITSTATE_FIELD + " != 'ToDo'"

	if err := pbApp.DB().NewQuery(query).All(&rows); err != nil {
		return nil, err
	}

	agents := make([]ReihenFilterAgent, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			name = row.ID
		}
		bio := ""
		if !row.CorporateBody {
			bio = strings.TrimSpace(row.BiographicalData)
		}
		agents = append(agents, ReihenFilterAgent{
			ID:               row.ID,
			MusenalmID:       row.MusenalmID,
			Name:             name,
			CorporateBody:    row.CorporateBody,
			BiographicalData: bio,
		})
	}

	collator := collate.New(language.German)
	slices.SortFunc(agents, func(a, b ReihenFilterAgent) int {
		if cmp := collator.CompareString(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})

	return agents, nil
}

func loadReihenFilterPlaces(pbApp core.App) ([]ReihenFilterPlace, error) {
	rows := []struct {
		ID         string `db:"id"`
		MusenalmID int    `db:"musenalm_id"`
		Name       string `db:"name"`
	}{}

	query := "SELECT " + dbmodels.ID_FIELD + " AS id, " +
		dbmodels.MUSENALMID_FIELD + " AS musenalm_id, " +
		dbmodels.PLACES_NAME_FIELD + " AS name " +
		"FROM " + dbmodels.PLACES_TABLE + " " +
		"WHERE " + dbmodels.EDITSTATE_FIELD + " != 'ToDo'"

	if err := pbApp.DB().NewQuery(query).All(&rows); err != nil {
		return nil, err
	}

	places := make([]ReihenFilterPlace, 0, len(rows))
	for _, row := range rows {
		name := strings.TrimSpace(row.Name)
		if name == "" {
			name = row.ID
		}
		places = append(places, ReihenFilterPlace{
			ID:         row.ID,
			MusenalmID: row.MusenalmID,
			Name:       name,
		})
	}

	collator := collate.New(language.German)
	slices.SortFunc(places, func(a, b ReihenFilterPlace) int {
		if cmp := collator.CompareString(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})

	return places, nil
}

func loadReihenFilterLetters(pbApp core.App) ([]string, error) {
	rows := []struct {
		Letter string `db:"letter"`
	}{}

	query := "SELECT DISTINCT upper(substr(" + dbmodels.SERIES_TITLE_FIELD + ", 1, 1)) AS letter " +
		"FROM " + dbmodels.SERIES_TABLE + " " +
		"WHERE " + dbmodels.EDITSTATE_FIELD + " != 'ToDo' AND " + dbmodels.SERIES_TITLE_FIELD + " != '' " +
		"ORDER BY letter"

	if err := pbApp.DB().NewQuery(query).All(&rows); err != nil {
		return nil, err
	}

	letters := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Letter != "" {
			letters = append(letters, row.Letter)
		}
	}
	return letters, nil
}

func loadReihenFilterYears(pbApp core.App) ([]int, error) {
	rows := []struct {
		Year int `db:"year"`
	}{}

	query := "SELECT DISTINCT " + dbmodels.YEAR_FIELD + " AS year " +
		"FROM " + dbmodels.ENTRIES_TABLE + " " +
		"WHERE " + dbmodels.EDITSTATE_FIELD + " != 'ToDo' " +
		"ORDER BY year"

	if err := pbApp.DB().NewQuery(query).All(&rows); err != nil {
		return nil, err
	}

	years := make([]int, 0, len(rows))
	for _, row := range rows {
		years = append(years, row.Year)
	}
	return years, nil
}
