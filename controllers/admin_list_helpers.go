package controllers

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	musapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

type adminLazyFilterOption struct {
	Value       string
	Label       string
	Meta        string
	MetaIsBadge bool
}

type adminLazyFilterData struct {
	Kind        string
	Title       string
	Placeholder string
	SpinnerID   string
	Options     []adminLazyFilterOption
}

type adminListRouteSpec struct {
	PageTemplate     string
	PageLayout       string
	ResultsTemplate  string
	MoreTemplate     string
	FilterTemplate   string
	ErrorStatus      int // 0 defaults to 404; 500 uses Response500
	HeadersOnResults bool
	IncludeCountOOB  bool
	BuildData        func(e *core.RequestEvent, req *templating.Request, showAggregated, includePageMeta bool) (map[string]any, error)
	BuildFilter      func(kind string) (*adminLazyFilterData, error)
}

func requireAdminUserRedirect(e *core.RequestEvent, withReturnURL bool) (*templating.Request, bool, error) {
	req := templating.NewRequest(e)
	if req.User() == nil {
		if withReturnURL {
			return req, true, e.Redirect(303, URL_LOGIN+"?redirectTo="+url.QueryEscape(req.FullURL()))
		}
		return req, true, e.Redirect(303, URL_LOGIN)
	}
	return req, false, nil
}

func requireAdminEditorRedirect(e *core.RequestEvent) (*templating.Request, bool, error) {
	req, handled, err := requireAdminUserRedirect(e, false)
	if handled {
		return req, true, err
	}
	if !req.IsEditor() {
		return req, true, e.Error(403, "Forbidden", nil)
	}
	return req, false, nil
}

func boolHeaderValue(value any) string {
	if typed, ok := value.(bool); ok && typed {
		return "true"
	}
	return "false"
}

func intHeaderValue(value any) string {
	if typed, ok := value.(int); ok {
		return strconv.Itoa(typed)
	}
	return "0"
}

func writeAdminListHeaders(e *core.RequestEvent, data map[string]any) {
	h := e.Response.Header()
	h.Set("X-Has-More", boolHeaderValue(data["has_more"]))
	h.Set("X-Next-Offset", intHeaderValue(data["next_offset"]))
	h.Set("X-Current-Count", intHeaderValue(data["current_count"]))
	h.Set("X-Total-Count", intHeaderValue(data["total_count"]))
}

func parseAdminOffsetParam(e *core.RequestEvent) int {
	if offsetStr := strings.TrimSpace(e.Request.URL.Query().Get("offset")); offsetStr != "" {
		if val, err := strconv.Atoi(offsetStr); err == nil && val >= 0 {
			return val
		}
	}
	return 0
}

func parseAdminLetterParam(e *core.RequestEvent) string {
	letter := normalizeAdminLetter(strings.ToUpper(strings.TrimSpace(e.Request.URL.Query().Get("letter"))))
	if !validAdminLetters[letter] {
		return ""
	}
	return letter
}

func bindAdminListRoutes(rg *router.RouterGroup[*core.RequestEvent], engine *templating.Engine, spec adminListRouteSpec) {
	respondErr := func(e *core.RequestEvent, err error, data map[string]any) error {
		if spec.ErrorStatus == 500 {
			return engine.Response500(e, err, data)
		}
		return engine.Response404(e, err, data)
	}

	rg.GET("", func(e *core.RequestEvent) error {
		req, handled, err := requireAdminUserRedirect(e, true)
		if handled {
			return err
		}
		data, err := spec.BuildData(e, req, true, true)
		if err != nil {
			return respondErr(e, err, data)
		}
		if spec.IncludeCountOOB {
			data["include_count_oob"] = false
		}
		return engine.Response200(e, spec.PageTemplate, data, adminPageLayout(e, spec.PageLayout))
	})

	rg.GET("results/", func(e *core.RequestEvent) error {
		req, handled, err := requireAdminUserRedirect(e, true)
		if handled {
			return err
		}
		data, err := spec.BuildData(e, req, true, false)
		if err != nil {
			return respondErr(e, err, data)
		}
		if spec.IncludeCountOOB {
			data["include_count_oob"] = true
		}
		if spec.HeadersOnResults {
			writeAdminListHeaders(e, data)
		}
		return engine.Response200(e, spec.ResultsTemplate, data, pagemodels.LAYOUT_FRAGMENT)
	})

	rg.GET("more/", func(e *core.RequestEvent) error {
		req, handled, err := requireAdminUserRedirect(e, true)
		if handled {
			return err
		}
		data, err := spec.BuildData(e, req, false, false)
		if err != nil {
			return respondErr(e, err, data)
		}
		if spec.IncludeCountOOB {
			data["include_count_oob"] = false
		}
		writeAdminListHeaders(e, data)
		return engine.Response200(e, spec.MoreTemplate, data, pagemodels.LAYOUT_FRAGMENT)
	})

	if spec.BuildFilter != nil && spec.FilterTemplate != "" {
		rg.GET("filters/{kind}/", func(e *core.RequestEvent) error {
			if _, handled, err := requireAdminUserRedirect(e, false); handled {
				return err
			}
			data, err := spec.BuildFilter(e.Request.PathValue("kind"))
			if err != nil {
				return engine.Response404(e, err, nil)
			}
			return engine.Response200(e, spec.FilterTemplate, map[string]any{
				"Kind":        data.Kind,
				"Title":       data.Title,
				"Placeholder": data.Placeholder,
				"SpinnerID":   data.SpinnerID,
				"Options":     data.Options,
			}, pagemodels.LAYOUT_FRAGMENT)
		})
	}
}

func buildAdminYearLazyFilter(displayApp *musapp.App, spinnerID string) (*adminLazyFilterData, error) {
	cache, err := displayApp.EnsureBaendeCache()
	if err != nil {
		return nil, err
	}
	years := cache.Years
	if len(years) == 0 && len(cache.Entries) > 0 {
		years = buildYearFilters(cache.Entries)
	}
	options := make([]adminLazyFilterOption, 0, len(years))
	for _, year := range years {
		label := strconv.Itoa(year)
		if year == 0 {
			label = "ohne Jahr"
		}
		options = append(options, adminLazyFilterOption{Value: strconv.Itoa(year), Label: label})
	}
	return &adminLazyFilterData{
		Kind:        "year",
		Title:       "Jahr",
		Placeholder: "Jahre filtern...",
		SpinnerID:   spinnerID,
		Options:     options,
	}, nil
}

func loadAdminEditorNamesCached(app core.App, musenalmApp *musapp.App, editorIDs []string) (map[string]string, error) {
	if musenalmApp != nil {
		if cache, err := musenalmApp.EnsureBaendeCache(); err == nil && cache != nil && cache.Users != nil {
			names := make(map[string]string, len(editorIDs))
			for _, id := range editorIDs {
				if id == "" {
					continue
				}
				if _, done := names[id]; done {
					continue
				}
				if name := adminEditorDisplayName(cache.Users[id]); name != "" {
					names[id] = name
				}
			}
			return names, nil
		}
	}
	return loadAdminEditorNames(app, editorIDs)
}

const adminMainNavigationHeader = "X-Admin-Main-Nav"

func isAdminMainNavigationRequest(e *core.RequestEvent) bool {
	return strings.EqualFold(e.Request.Header.Get(adminMainNavigationHeader), "true")
}

func adminPageLayout(e *core.RequestEvent, defaultLayout string) string {
	if isAdminMainNavigationRequest(e) {
		return pagemodels.LAYOUT_FRAGMENT
	}
	return defaultLayout
}

func aggregatedDisplayLimit(offset, pageSize int) int {
	if offset > pageSize {
		return offset
	}
	return pageSize
}

func paginatedSliceBounds(offset, totalCount, pageSize int) (int, int) {
	start := offset
	if start < 0 {
		start = 0
	}
	if start > totalCount {
		start = totalCount
	}

	endIndex := start + pageSize
	if endIndex > totalCount {
		endIndex = totalCount
	}

	return start, endIndex
}

func paginatedQueryWindow(offset, totalCount, pageSize int, showAggregated bool) (int, int, int, int, bool) {
	if showAggregated {
		limit := aggregatedDisplayLimit(offset, pageSize)
		if limit > totalCount {
			limit = totalCount
		}
		if limit < 0 {
			limit = 0
		}

		return 0, limit, limit, limit, limit < totalCount
	}

	start, endIndex := paginatedSliceBounds(offset, totalCount, pageSize)
	limit := endIndex - start
	return start, limit, endIndex, endIndex, endIndex < totalCount
}

var validAdminLetters = func() map[string]bool {
	m := make(map[string]bool, len(adminAlphabet))
	for _, l := range adminAlphabet {
		m[l] = true
	}
	return m
}()

func anySliceFromStringSet(items map[string]struct{}) []any {
	if len(items) == 0 {
		return nil
	}

	result := make([]any, 0, len(items))
	for item := range items {
		result = append(result, item)
	}
	return result
}

func intersectStringSets(base map[string]struct{}, other map[string]struct{}) map[string]struct{} {
	if len(base) == 0 || len(other) == 0 {
		return map[string]struct{}{}
	}

	if len(other) < len(base) {
		base, other = other, base
	}

	result := make(map[string]struct{}, len(base))
	for key := range base {
		if _, ok := other[key]; ok {
			result[key] = struct{}{}
		}
	}
	return result
}

func applyAllowedIDs(allowedSets ...map[string]struct{}) map[string]struct{} {
	var filtered []map[string]struct{}
	for _, set := range allowedSets {
		if set == nil {
			continue
		}
		filtered = append(filtered, set)
	}
	if len(filtered) == 0 {
		return nil
	}

	current := filtered[0]
	for _, set := range filtered[1:] {
		current = intersectStringSets(current, set)
		if len(current) == 0 {
			return map[string]struct{}{}
		}
	}
	return current
}

func adminInitialVariants(letter string) []string {
	switch normalizeAdminLetter(letter) {
	case "A":
		return []string{"A", "Ä"}
	case "O":
		return []string{"O", "Ö"}
	case "U":
		return []string{"U", "Ü"}
	default:
		normalized := normalizeAdminLetter(letter)
		if normalized == "" {
			return nil
		}
		return []string{normalized}
	}
}

func adminInitialFilterExp(field, letter string) dbx.Expression {
	variants := adminInitialVariants(letter)
	if len(variants) == 0 {
		return dbx.NewExp("1 = 1")
	}

	conditions := make([]dbx.Expression, 0, len(variants))
	for _, variant := range variants {
		conditions = append(conditions, dbx.Like(field, variant).Match(false, true))
	}
	return dbx.Or(conditions...)
}

type adminRequestTimer struct {
	app     core.App
	started time.Time
	last    time.Time
	fields  []any
}

func newAdminRequestTimer(app core.App, e *core.RequestEvent, listName string, showAggregated bool) *adminRequestTimer {
	now := time.Now()
	return &adminRequestTimer{
		app:     app,
		started: now,
		last:    now,
		fields: []any{
			"list", listName,
			"path", e.Request.URL.Path,
			"query", e.Request.URL.RawQuery,
			"aggregated", showAggregated,
		},
	}
}

func (t *adminRequestTimer) Mark(stage string) {
	now := time.Now()
	t.fields = append(t.fields, stage+"_ms", now.Sub(t.last).Milliseconds())
	t.last = now
}

func (t *adminRequestTimer) Finish(err error, extra ...any) {
	t.fields = append(t.fields, "total_ms", time.Since(t.started).Milliseconds())
	if err != nil {
		t.fields = append(t.fields, "status", "error", "error", err.Error())
	} else {
		t.fields = append(t.fields, "status", "ok")
	}
	t.fields = append(t.fields, extra...)
	t.app.Logger().Info("admin list timing", t.fields...)
}

func adminEditorDisplayName(user *dbmodels.User) string {
	if user == nil {
		return ""
	}
	if name := strings.TrimSpace(user.Name()); name != "" {
		return name
	}
	return strings.TrimSpace(user.Email())
}

func loadAdminEditorNames(app core.App, editorIDs []string) (map[string]string, error) {
	names := map[string]string{}
	if len(editorIDs) == 0 {
		return names, nil
	}

	seen := map[string]struct{}{}
	ids := make([]any, 0, len(editorIDs))
	for _, editorID := range editorIDs {
		editorID = strings.TrimSpace(editorID)
		if editorID == "" {
			continue
		}
		if _, ok := seen[editorID]; ok {
			continue
		}
		seen[editorID] = struct{}{}
		ids = append(ids, editorID)
	}
	if len(ids) == 0 {
		return names, nil
	}

	users := []*dbmodels.User{}
	if err := app.RecordQuery(dbmodels.USERS_TABLE).
		Where(dbx.In(dbmodels.ID_FIELD, ids...)).
		All(&users); err != nil {
		return nil, err
	}

	for _, user := range users {
		if user == nil {
			continue
		}
		names[user.Id] = adminEditorDisplayName(user)
	}
	return names, nil
}
