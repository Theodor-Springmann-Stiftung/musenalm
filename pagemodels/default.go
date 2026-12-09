package pagemodels

import (
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

type DefaultPage[T IPageCollection] struct {
	Record   T
	Name     string
	Template string
	Layout   string
	URL      string
}

func (r *DefaultPage[T]) Up(app IApp, engine *templating.Engine) error {
	return nil
}

func (r *DefaultPage[T]) Down(app IApp, engine *templating.Engine) error {
	return nil
}

func (p *DefaultPage[T]) Setup(router *router.Router[*core.RequestEvent], app IApp, engine *templating.Engine) error {
	router.GET(p.URL, func(e *core.RequestEvent) error {
		data := make(map[string]interface{})
		return engine.Response200(e, p.Template, data, p.Layout)
	})
	return nil
}

func (p *DefaultPage[T]) Get(e *core.RequestEvent, engine *templating.Engine, data map[string]interface{}) error {
	return engine.Response200(e, p.Template, data, p.Layout)
}

func (p *DefaultPage[T]) SetCommonData(app core.App, data map[string]interface{}) error {
	return nil
}

func (p *DefaultPage[T]) GetLatestData(app core.App) (*core.Record, error) {
	return nil, nil
}
