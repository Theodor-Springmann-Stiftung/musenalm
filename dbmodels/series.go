package dbmodels

import (
	"log/slog"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

var _ core.RecordProxy = (*Series)(nil)

type Series struct {
	core.BaseRecordProxy
}

func NewSeries(record *core.Record) *Series {
	i := &Series{}
	i.SetProxyRecord(record)
	return i
}

func (s Series) ID() string {
	return s.Id
}

func (s *Series) TableName() string {
	return SERIES_TABLE
}

func (s *Series) Title() string {
	return s.GetString(SERIES_TITLE_FIELD)
}

func (s *Series) SetTitle(title string) {
	s.Set(SERIES_TITLE_FIELD, title)
}

func (s *Series) Pseudonyms() string {
	return s.GetString(SERIES_PSEUDONYMS_FIELD)
}

func (s *Series) SetPseudonyms(pseudonyms string) {
	s.Set(SERIES_PSEUDONYMS_FIELD, pseudonyms)
}

func (s *Series) References() string {
	return s.GetString(REFERENCES_FIELD)
}

func (s *Series) SetReferences(references string) {
	s.Set(REFERENCES_FIELD, references)
}

func (s *Series) Annotation() string {
	return s.GetString(ANNOTATION_FIELD)
}

func (s *Series) SetAnnotation(annotation string) {
	s.Set(ANNOTATION_FIELD, annotation)
}

func (s *Series) MusenalmID() int {
	return s.GetInt(MUSENALMID_FIELD)
}

func (s *Series) SetMusenalmID(id int) {
	s.Set(MUSENALMID_FIELD, id)
}

func (s *Series) EditState() string {
	return s.GetString(EDITSTATE_FIELD)
}

func (s *Series) SetEditState(editState string) {
	s.Set(EDITSTATE_FIELD, editState)
}

func (s *Series) Comment() string {
	return s.GetString(COMMENT_FIELD)
}

func (s *Series) SetComment(comment string) {
	s.Set(COMMENT_FIELD, comment)
}

func (s *Series) Frequency() string {
	return s.GetString(SERIES_FREQUENCY_FIELD)
}

func (s *Series) SetFrequency(frequency string) {
	s.Set(SERIES_FREQUENCY_FIELD, frequency)
}

func (s *Series) Editor() string {
	return s.GetString(EDITOR_FIELD)
}

func (s *Series) SetEditor(editor string) {
	s.Set(EDITOR_FIELD, editor)
}

func (s *Series) Updated() types.DateTime {
	return s.GetDateTime(UPDATED_FIELD)
}

func (s *Series) EntryOrder() []string {
	if s == nil {
		return nil
	}
	val := s.Get(SERIES_ENTRY_ORDER_FIELD)
	if val == nil {
		return nil
	}
	switch raw := val.(type) {
	case []string:
		return NormalizeSeriesEntryOrder(raw, nil)
	case []any:
		ids := make([]string, 0, len(raw))
		for _, item := range raw {
			if str, ok := item.(string); ok {
				ids = append(ids, str)
			}
		}
		return NormalizeSeriesEntryOrder(ids, nil)
	}

	var ids []string
	if err := s.UnmarshalJSONField(SERIES_ENTRY_ORDER_FIELD, &ids); err != nil {
		slog.Error("Error unmarshalling series entry_order", "series_id", s.Id, "error", err)
		return nil
	}
	return NormalizeSeriesEntryOrder(ids, nil)
}

func (s *Series) SetEntryOrder(ids []string) {
	normalized := NormalizeSeriesEntryOrder(ids, nil)
	if len(normalized) == 0 {
		s.Set(SERIES_ENTRY_ORDER_FIELD, nil)
		return
	}
	s.Set(SERIES_ENTRY_ORDER_FIELD, normalized)
}

func (s *Series) HasCustomEntryOrder() bool {
	return len(s.EntryOrder()) > 0
}
