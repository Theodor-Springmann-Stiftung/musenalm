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
