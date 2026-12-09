package controllers

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"

	musenalmapp "github.com/Theodor-Springmann-Stiftung/musenalm/app"
	"github.com/Theodor-Springmann-Stiftung/musenalm/dbmodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/pagemodels"
	"github.com/Theodor-Springmann-Stiftung/musenalm/templating"
)

func TestBuildReihenPlaceOptionsFromCacheFiltersToDoAndSorts(t *testing.T) {
	t.Parallel()

	options := buildReihenPlaceOptionsFromCache([]*musenalmapp.PlaceDisplay{
		{ID: "2", Name: "Zuerich", EditState: "Edited"},
		{ID: "3", Name: "Berlin", EditState: "ToDo"},
		{ID: "1", Name: "Aachen", EditState: "Review"},
	})

	if len(options) != 2 {
		t.Fatalf("expected 2 visible place options, got %d", len(options))
	}

	if options[0].Value != "1" || options[0].Label != "Aachen" {
		t.Fatalf("expected Aachen first, got %#v", options[0])
	}
	if options[1].Value != "2" || options[1].Label != "Zuerich" {
		t.Fatalf("expected Zuerich second, got %#v", options[1])
	}
}

func TestBuildReihenPlaceOptionsFromCacheFallsBackToIDLabel(t *testing.T) {
	t.Parallel()

	options := buildReihenPlaceOptionsFromCache([]*musenalmapp.PlaceDisplay{
		{ID: "place-1", Name: "   ", EditState: "Edited"},
	})

	if len(options) != 1 {
		t.Fatalf("expected 1 place option, got %d", len(options))
	}
	if options[0].Label != "place-1" {
		t.Fatalf("expected fallback label from ID, got %q", options[0].Label)
	}
}

func TestBuildReihenAgentOptionsFromCacheFiltersToDoSortsAndKeepsMetadata(t *testing.T) {
	t.Parallel()

	options := buildReihenAgentOptionsFromCache([]*musenalmapp.AgentDisplay{
		{ID: "2", Name: "Zweite", EditState: "Edited", LifeDates: "1770-1830"},
		{ID: "3", Name: "Berliner Kreis", EditState: "ToDo", CorporateBody: true},
		{ID: "1", Name: "Aachen", EditState: "Review"},
		{ID: "4", Name: "Archivverein", EditState: "Edited", CorporateBody: true},
	})

	if len(options) != 3 {
		t.Fatalf("expected 3 visible agent options, got %d", len(options))
	}

	if options[0].Value != "1" || options[0].Label != "Aachen" {
		t.Fatalf("expected Aachen first, got %#v", options[0])
	}
	if options[1].Value != "4" || options[1].Label != "Archivverein" || !options[1].MetaIsBadge || options[1].Meta != "ORG" {
		t.Fatalf("expected corporate body metadata for Archivverein, got %#v", options[1])
	}
	if options[2].Value != "2" || options[2].Label != "Zweite" || options[2].Meta != "1770-1830" || options[2].MetaIsBadge {
		t.Fatalf("expected bio metadata for Zweite, got %#v", options[2])
	}
}

func TestBuildReihenAgentOptionsFromCacheFallsBackToIDLabel(t *testing.T) {
	t.Parallel()

	options := buildReihenAgentOptionsFromCache([]*musenalmapp.AgentDisplay{
		{ID: "agent-1", Name: "   ", EditState: "Edited"},
	})

	if len(options) != 1 {
		t.Fatalf("expected 1 agent option, got %d", len(options))
	}
	if options[0].Label != "agent-1" {
		t.Fatalf("expected fallback label from ID, got %q", options[0].Label)
	}
}

func TestReihenTemplatesRenderInlineAndOOBNav(t *testing.T) {
	var layoutsFS fs.FS = os.DirFS("../views/layouts")
	var routesFS fs.FS = os.DirFS("../views/routes")
	engine := templating.NewEngine(&layoutsFS, &routesFS)
	engine.AddFunc("data", func(string) any { return nil })
	engine.AddFunc("dataPrefix", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("html", func(string) any { return "" })
	engine.AddFunc("htmlPrefix", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("help", func(string, ...string) string { return "" })
	engine.AddFunc("helpOr", func(_, _, fallback string) string { return fallback })
	engine.AddFunc("pageMeta", func(string) map[string]any { return map[string]any{} })
	engine.AddFunc("pageMetaField", func(string, string) string { return "" })
	engine.AddFunc("pageHtml", func(string, ...string) string { return "" })
	engine.AddFunc("imagePath", func(string, ...bool) string { return "" })
	engine.AddFunc("agentDisplay", func(id string) *musenalmapp.AgentDisplay { return &musenalmapp.AgentDisplay{ID: id, Name: id} })
	engine.AddFunc("seriesDisplay", func(id string) *musenalmapp.SeriesDisplay { return &musenalmapp.SeriesDisplay{ID: id, Name: id} })
	engine.AddFunc("placeDisplay", func(id string) *musenalmapp.PlaceDisplay { return &musenalmapp.PlaceDisplay{ID: id, Name: id} })
	engine.AddFunc("contentDisplay", func(id string) *musenalmapp.ContentDisplay { return &musenalmapp.ContentDisplay{ID: id, Title: id} })
	engine.AddFunc("entryDisplay", func(id string) *musenalmapp.EntryDisplay {
		return &musenalmapp.EntryDisplay{ID: id, Id: id, MusenalmID: 42, PreferredTitle: "Testband 1800", Year: 1800, EditState: "Edited"}
	})
	engine.Load()

	data := map[string]any{
		"letter": "A",
		"common": CommonReihenData{
			Letters: []string{"A", "B"},
			Years:   []int{1800},
			Agents:  []musenalmapp.ReihenFilterAgent{{ID: "a1", MusenalmID: 7, Name: "Cotta", CorporateBody: true}},
			Places:  []musenalmapp.ReihenFilterPlace{{ID: "p1", MusenalmID: 3, Name: "Leipzig"}},
		},
		"result": &SeriesListResult{
			Series:          []*dbmodels.Series{},
			OrderedEntryIDs: map[string][]string{},
		},
		"request": map[string]any{"query": "letter=A"},
	}

	var pageBuf bytes.Buffer
	if err := engine.Render(&pageBuf, URL_REIHEN, data, pagemodels.LAYOUT_FRAGMENT); err != nil {
		t.Fatalf("render /reihen/: %v", err)
	}
	pageHTML := pageBuf.String()
	if strings.Contains(pageHTML, `hx-trigger="load"`) {
		t.Fatalf("expected /reihen/ to render results inline without hx-trigger=\"load\"")
	}
	if !strings.Contains(pageHTML, `id="reihenresults"`) {
		t.Fatalf("expected /reihen/ to include #reihenresults inline")
	}
	if !strings.Contains(pageHTML, `hx-get="/reihen/results/?letter=A&amp;nav=1"`) && !strings.Contains(pageHTML, `hx-get="/reihen/results/?letter=A&nav=1"`) {
		t.Fatalf("expected alphabet links to navigate via /reihen/results/?letter=...&nav=1")
	}
	if !strings.Contains(pageHTML, `data-htmx-target="#reihenresults"`) {
		t.Fatalf("expected sidebar filter-list to target #reihenresults")
	}

	// Render /reihen/results/ with oob_nav=true (letter/filter navigation)
	data["oob_nav"] = true
	var navBuf bytes.Buffer
	if err := engine.Render(&navBuf, URL_REIHEN_RESULTS, data, pagemodels.LAYOUT_FRAGMENT); err != nil {
		t.Fatalf("render /reihen/results/ with oob_nav: %v", err)
	}
	navHTML := navBuf.String()
	for _, want := range []string{
		`id="reihenresults"`,
		`id="reihennotifier"`,
		`id="alphabet"`,
		`id="reihen-search-context"`,
		`hx-swap-oob="outerHTML"`,
	} {
		if !strings.Contains(navHTML, want) {
			t.Fatalf("expected oob_nav response to contain %s", want)
		}
	}

	// Render /reihen/results/ without oob_nav (live search)
	data["oob_nav"] = false
	var searchBuf bytes.Buffer
	if err := engine.Render(&searchBuf, URL_REIHEN_RESULTS, data, pagemodels.LAYOUT_FRAGMENT); err != nil {
		t.Fatalf("render /reihen/results/ without oob_nav: %v", err)
	}
	if strings.Contains(searchBuf.String(), `hx-swap-oob`) {
		t.Fatalf("expected search results fragment not to emit OOB nav swaps")
	}
}
