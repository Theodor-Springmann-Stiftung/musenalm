package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

type SuchePage struct {
	pagemodels.DefaultPage[*pagemodels.DefaultPageRecord]
}

const (
	PARAM_EXTENDED    = "extended"
	PARAM_QUERY       = "q"
	PARAM_PLACEHOLDER = "p"
)

var availableTypes = []string{"baende", "beitraege"}

func init() {
	rp := &SuchePage{
		DefaultPage: pagemodels.DefaultPage[*pagemodels.DefaultPageRecord]{
			Record:   &pagemodels.DefaultPageRecord{},
			Name:     pagemodels.P_SUCHE_NAME,
			Template: TEMPLATE_SUCHE,
			Layout:   templating.DEFAULT_LAYOUT_NAME,
			URL:      URL_SUCHE,
		},
	}
	app.Register(rp)
}

func (p *SuchePage) Setup(router *router.Router[*core.RequestEvent], ia pagemodels.IApp, engine *templating.Engine) error {
	musenalmApp, ok := ia.(*app.App)
	if !ok {
		return fmt.Errorf("unexpected app implementation %T", ia)
	}
	router.GET(URL_SUCHE_ALT, func(e *core.RequestEvent) error {
		return e.Redirect(http.StatusPermanentRedirect, DEFAULT_SUCHE)
	})

	router.GET(URL_SUCHE, func(e *core.RequestEvent) error {
		paras, err := NewParameters(e)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		allparas, err := NewSearchParameters(e, *paras)
		if err != nil {
			return engine.Response404(e, err, nil)
		}

		if allparas.IsBaendeSearch() {
			return p.SearchBaendeRequest(musenalmApp, engine, e, *allparas)
		}

		if allparas.IsBeitraegeSearch() {
			return p.SearchBeitraegeRequest(musenalmApp, engine, e, *allparas)
		}

		data := make(map[string]any)
		data["parameters"] = allparas
		data["types"] = dbmodels.MUSENALM_TYPE_VALUES
		return engine.Response200(e, p.Template+paras.Collection+"/", data, p.Layout)
	})

	return nil
}

func (p *SuchePage) SimpleSearchReihenRequest(app core.App, engine *templating.Engine, e *core.RequestEvent) error {
	return engine.Response404(e, nil, nil)
}

func (p *SuchePage) SearchBeitraegeRequest(app *app.App, engine *templating.Engine, e *core.RequestEvent, params SearchParameters) error {
	data := make(map[string]any)
	filterparams := NewBeitraegeFilterParameters(e)
	result, err := NewSearchBeitraege(app.Core(), params, filterparams)
	if err != nil {
		return engine.Response404(e, err, nil)
	}

	data["filters"] = filterparams
	data["parameters"] = params
	data["result"] = result
	data["types"] = dbmodels.MUSENALM_TYPE_VALUES
	return engine.Response200(e, p.Template+params.Collection+"/", data, p.Layout)
}

func (p *SuchePage) SearchBaendeRequest(app *app.App, engine *templating.Engine, e *core.RequestEvent, params SearchParameters) error {
	data := make(map[string]any)

	result, err := NewSearchBaende(app, params)
	if err != nil {
		return engine.Response404(e, err, nil)
	}

	data["parameters"] = params
	data["result"] = result
	return engine.Response200(e, p.Template+params.Collection+"/", data, p.Layout)
}

var ErrInvalidCollectionType = errors.New("invalid collection type")

type Parameters struct {
	Extended    bool
	Collection  string
	Query       string
	Placeholder string
}

func NewParameters(e *core.RequestEvent) (*Parameters, error) {
	collection := e.Request.PathValue("type")
	if !slices.Contains(availableTypes, collection) {
		return nil, ErrInvalidCollectionType
	}

	extended := false
	if e.Request.URL.Query().Get(PARAM_EXTENDED) == "true" {
		extended = true
	}

	query := e.Request.URL.Query().Get(PARAM_QUERY)
	placeholder := query
	if query == "" {
		placeholder = e.Request.URL.Query().Get(PARAM_PLACEHOLDER)
	}

	return &Parameters{
		Collection:  collection,
		Extended:    extended,
		Query:       query,
		Placeholder: placeholder,
	}, nil
}

func (p *Parameters) NormalizeQuery() dbmodels.Query {
	return dbmodels.NormalizeQuery(p.Query)
}
