package dbmodels

import "ganigeorgiev.com/pocketbase/pocketbase/core"

type HTML struct {
	core.BaseRecordProxy
}

func (h *HTML) Key() string {
	return h.GetString(KEY_FIELD)
}

func (h *HTML) SetKey(key string) {
	h.Set(KEY_FIELD, key)
}

func (h *HTML) HTML() any {
	return h.GetRaw(HTML_FIELD)
}

func (h *HTML) SetHTML(html string) {
	h.Set(HTML_FIELD, html)
}
