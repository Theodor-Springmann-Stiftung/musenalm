package controllers

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/middleware"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func init() {
	app.Register(&LookupAPI{})
}

type LookupAPI struct{}

func (p *LookupAPI) Up(ia pagemodels.IApp, engine *templating.Engine) error   { return nil }
func (p *LookupAPI) Down(ia pagemodels.IApp, engine *templating.Engine) error { return nil }

func (p *LookupAPI) Setup(r *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	coreApp := ia.Core()
	bind := func(prefix string) *router.RouterGroup[*core.RequestEvent] {
		rg := r.Group(prefix)
		rg.BindFunc(middleware.Authenticated(coreApp))
		rg.BindFunc(middleware.IsAdminOrEditor())
		return rg
	}

	bind(URL_API_AGENTS).GET(URL_API_AGENTS_SEARCH, lookupSearchHandler(
		coreApp, "agents", "agent search failed", "failed to search agents",
		func(q string, _ int) ([]*dbmodels.Agent, error) { return dbmodels.TitleSearchAgents(coreApp, q) },
		func(a *dbmodels.Agent) string { return a.Id },
		func(a *dbmodels.Agent) string { return a.Name() },
		func(a *dbmodels.Agent) map[string]string {
			return map[string]string{
				"id":          a.Id,
				"name":        a.Name(),
				"detail":      a.Pseudonyms(),
				"bio":         a.BiographicalData(),
				"musenalm_id": strconv.Itoa(a.MusenalmID()),
			}
		},
	))

	placesGroup := bind(URL_API_PLACES)
	placesGroup.GET(URL_API_PLACES_SEARCH, lookupSearchHandler(
		coreApp, "places", "place search failed", "failed to search places",
		func(q string, limit int) ([]*dbmodels.Place, error) { return dbmodels.SearchPlaces(coreApp, q, limit) },
		func(pl *dbmodels.Place) string { return pl.Id },
		func(pl *dbmodels.Place) string { return pl.Name() },
		func(pl *dbmodels.Place) map[string]string {
			return map[string]string{
				"id":         pl.Id,
				"name":       pl.Name(),
				"detail":     pl.Pseudonyms(),
				"annotation": pl.Annotation(),
			}
		},
	))
	placesGroup.GET(URL_API_PLACES_ALL, func(e *core.RequestEvent) error {
		places, err := dbmodels.Places_All(coreApp)
		if err != nil {
			return e.JSON(http.StatusInternalServerError, map[string]any{"error": "failed to load places"})
		}
		dbmodels.Sort_Places_Name(places)
		options := make([]map[string]string, 0, len(places))
		for _, place := range places {
			if place != nil {
				options = append(options, map[string]string{"value": place.Id, "label": place.Name()})
			}
		}
		return e.JSON(http.StatusOK, options)
	})

	bind(URL_API_SERIES).GET(URL_API_SERIES_SEARCH, lookupSearchHandler(
		coreApp, "series", "series search failed", "failed to search series",
		func(q string, _ int) ([]*dbmodels.Series, error) {
			primary, alt, err := dbmodels.BasicSearchSeries(coreApp, q)
			return append(primary, alt...), err
		},
		func(s *dbmodels.Series) string { return s.Id },
		func(s *dbmodels.Series) string { return s.Title() },
		func(s *dbmodels.Series) map[string]string {
			return map[string]string{
				"id":          s.Id,
				"name":        s.Title(),
				"detail":      s.Pseudonyms(),
				"musenalm_id": strconv.Itoa(s.MusenalmID()),
			}
		},
	))

	bind(URL_API_ENTRIES).GET(URL_API_ENTRIES_SEARCH, lookupSearchHandler(
		coreApp, "entries", "entry search failed", "failed to search entries",
		func(q string, _ int) ([]*dbmodels.Entry, error) { return dbmodels.TitleSearchEntries(coreApp, q) },
		func(en *dbmodels.Entry) string { return en.Id },
		nil,
		func(en *dbmodels.Entry) map[string]string {
			detail := ""
			if en.Year() != 0 {
				detail = strconv.Itoa(en.Year())
			}
			return map[string]string{"id": en.Id, "name": en.PreferredTitle(), "detail": detail}
		},
	))

	return nil
}

func lookupSearchHandler[T comparable](
	coreApp core.App,
	responseKey, logMsg, errMsg string,
	search func(query string, limit int) ([]T, error),
	idOf func(T) string,
	sortKey func(T) string,
	serialize func(T) map[string]string,
) HandleFunc {
	var zero T
	return func(e *core.RequestEvent) error {
		query := strings.TrimSpace(e.Request.URL.Query().Get("q"))
		limit := parsePositiveInt(e.Request.URL.Query().Get("limit"))

		results, err := search(query, limit)
		if err != nil {
			coreApp.Logger().Error(logMsg, "query", query, "limit", limit, "error", err)
			return e.JSON(http.StatusInternalServerError, map[string]any{"error": errMsg})
		}

		if queryLower := strings.ToLower(query); queryLower != "" && sortKey != nil {
			sort.SliceStable(results, func(i, j int) bool {
				ai, aj := results[i], results[j]
				if ai == zero || aj == zero {
					return ai != zero
				}
				ki, kj := strings.ToLower(sortKey(ai)), strings.ToLower(sortKey(aj))
				if ei, ej := ki == queryLower, kj == queryLower; ei != ej {
					return ei
				}
				pi, pj := strings.HasPrefix(ki, queryLower), strings.HasPrefix(kj, queryLower)
				return pi && !pj
			})
		}

		seen := make(map[string]struct{}, len(results))
		response := make([]map[string]string, 0, len(results))
		for _, item := range results {
			if item == zero {
				continue
			}
			id := idOf(item)
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			response = append(response, serialize(item))
			if limit > 0 && len(response) >= limit {
				break
			}
		}

		return e.JSON(http.StatusOK, map[string]any{responseKey: response})
	}
}

func parsePositiveInt(value string) int {
	if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed > 0 {
		return parsed
	}
	return 0
}
