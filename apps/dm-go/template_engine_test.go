package main

import (
	"strings"
	"testing"
)

func newTestTemplateEngine(t *testing.T) *TemplateEngine {
	t.Helper()
	engine, err := NewTemplateEngine()
	if err != nil {
		t.Fatalf("NewTemplateEngine: %v", err)
	}
	return engine
}

func TestHomePageLinksToScenarioPicker(t *testing.T) {
	html, err := newTestTemplateEngine(t).RenderHomePage()
	if err != nil {
		t.Fatalf("RenderHomePage: %v", err)
	}
	// /scenarios is the JSON API, /scenarios-page is the page with the start forms.
	if !strings.Contains(html, `href="/scenarios-page"`) {
		t.Error("home page has no link to /scenarios-page")
	}
	if strings.Contains(html, `href="/scenarios"`) {
		t.Error("home page links to the JSON endpoint /scenarios")
	}
}
