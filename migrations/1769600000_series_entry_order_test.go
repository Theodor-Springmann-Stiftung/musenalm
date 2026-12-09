package migrations

import (
	"testing"

	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestEnsureSeriesEntryOrderFieldAddsJSONField(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	collection := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	collection.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
	)
	if err := pb.Save(collection); err != nil {
		t.Fatalf("save series collection: %v", err)
	}

	if err := ensureSeriesEntryOrderField(pb); err != nil {
		t.Fatalf("ensureSeriesEntryOrderField: %v", err)
	}

	saved, err := pb.FindCollectionByNameOrId(dbmodels.SERIES_TABLE)
	if err != nil {
		t.Fatalf("reload series collection: %v", err)
	}
	if saved.Fields.GetByName(dbmodels.SERIES_ENTRY_ORDER_FIELD) == nil {
		t.Fatal("expected entry_order field to be added")
	}
}

func TestEnsureSeriesEntryOrderFieldNoopWhenFieldExists(t *testing.T) {
	pb := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir()})
	if err := pb.Bootstrap(); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	collection := core.NewBaseCollection(dbmodels.SERIES_TABLE)
	collection.Fields = core.NewFieldsList(
		&core.TextField{Name: dbmodels.SERIES_TITLE_FIELD, Required: true},
		&core.JSONField{Name: dbmodels.SERIES_ENTRY_ORDER_FIELD},
	)
	if err := pb.Save(collection); err != nil {
		t.Fatalf("save series collection: %v", err)
	}

	if err := ensureSeriesEntryOrderField(pb); err != nil {
		t.Fatalf("ensureSeriesEntryOrderField: %v", err)
	}

	saved, err := pb.FindCollectionByNameOrId(dbmodels.SERIES_TABLE)
	if err != nil {
		t.Fatalf("reload series collection: %v", err)
	}
	if count := countFieldByName(saved.Fields, dbmodels.SERIES_ENTRY_ORDER_FIELD); count != 1 {
		t.Fatalf("expected exactly one entry_order field, got %d", count)
	}
}
