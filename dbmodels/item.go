package dbmodels

import "ganigeorgiev.com/pocketbase/pocketbase/core"

var _ core.RecordProxy = (*Item)(nil)

type Item struct {
	core.BaseRecordProxy
	// Entry      string `json:",omitempty" db:"entries"`
	// Identifier string `json:",omitempty" db:"identifier"`
	// Location   string `json:",omitempty" db:"location"`
	// Owner      string `json:",omitempty" db:"owner"`
	// Media      string `json:",omitempty" db:"media"`
	// Condition  string `json:",omitempty" db:"condition"`
	// Scans      string `json:",omitempty" db:"scans"`
	// Uri        string `json:",omitempty" db:"uri"`
}

func NewItem(record *core.Record) *Item {
	i := &Item{}
	i.SetProxyRecord(record)
	return i
}

func (i *Item) TableName() string {
	return ITEMS_TABLE
}

func (a *Item) Entry() string {
	return a.GetString(ENTRIES_TABLE)
}

func (i *Item) Entries() []string {
	// Get the raw string value of the 'entries' field
	raw := i.GetString(ENTRIES_TABLE)

	// Check if it's likely a JSON array (starts with '[')
	if len(raw) > 0 && raw[0] == '[' {
		// If it is JSON, GetStringSlice will handle unmarshalling it
		return i.GetStringSlice(ENTRIES_TABLE)
	}

	// If it's not a JSON array, it's a single ID. Return it as a slice.
	if raw != "" {
		return []string{raw}
	}

	// Return an empty slice if the field is empty
	return []string{}
}

func (a *Item) SetEntry(entry string) {
	a.Set(ENTRIES_TABLE, entry)
}

func (a *Item) Identifier() string {
	return a.GetString(ITEMS_IDENTIFIER_FIELD)
}

func (a *Item) SetIdentifier(identifier string) {
	a.Set(ITEMS_IDENTIFIER_FIELD, identifier)
}

func (a *Item) Location() string {
	return a.GetString(ITEMS_LOCATION_FIELD)
}

func (a *Item) SetLocation(location string) {
	a.Set(ITEMS_LOCATION_FIELD, location)
}

func (a *Item) Owner() string {
	return a.GetString(ITEMS_OWNER_FIELD)
}

func (a *Item) SetOwner(owner string) {
	a.Set(ITEMS_OWNER_FIELD, owner)
}

func (a *Item) Media() []string {
	return a.GetStringSlice(ITEMS_MEDIA_FIELD)
}

func (a *Item) SetMedia(media []string) {
	a.Set(ITEMS_MEDIA_FIELD, media)
}

func (a *Item) Condition() string {
	return a.GetString(ITEMS_CONDITION_FIELD)
}

func (a *Item) SetCondition(condition string) {
	a.Set(ITEMS_CONDITION_FIELD, condition)
}

func (a *Item) Scans() string {
	return a.GetString(SCAN_FIELD)
}

func (a *Item) SetScans(scans string) {
	a.Set(SCAN_FIELD, scans)
}

func (a *Item) Uri() string {
	return a.GetString(URI_FIELD)
}

func (a *Item) SetUri(uri string) {
	a.Set(URI_FIELD, uri)
}

func (a *Item) Notes() string {
	return a.GetString(COMMENT_FIELD)
}

func (a *Item) SetNotes(notes string) {
	a.Set(COMMENT_FIELD, notes)
}

func (a *Item) Annotation() string {
	return a.GetString(ANNOTATION_FIELD)
}

func (a *Item) SetAnnotation(annotation string) {
	a.Set(ANNOTATION_FIELD, annotation)
}

func (a *Item) EditState() string {
	return a.GetString(EDITSTATE_FIELD)
}

func (a *Item) SetEditState(editState string) {
	a.Set(EDITSTATE_FIELD, editState)
}

func (a *Item) Comment() string {
	return a.GetString(COMMENT_FIELD)
}

func (a *Item) SetComment(comments string) {
	a.Set(COMMENT_FIELD, comments)
}

func (a *Item) Editor() string {
	return a.GetString(EDITOR_FIELD)
}

func (a *Item) SetEditor(editor string) {
	a.Set(EDITOR_FIELD, editor)
}

func (a *Item) Public() bool {
	return a.GetBool(ITEMS_PUBLIC_FIELD)
}

func (a *Item) SetPublic(public bool) {
	a.Set(ITEMS_PUBLIC_FIELD, public)
}

func (a *Item) Basis() bool {
	return a.GetBool(ITEMS_BASIS_FIELD)
}

func (a *Item) SetBasis(basis bool) {
	a.Set(ITEMS_BASIS_FIELD, basis)
}
