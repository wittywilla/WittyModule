// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

package main

import (
	"github.com/wittywilla/wittymodule"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func webModule(t *testing.T, api int, ui string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "wittyx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	man := `{"id":"wittyx","name":"X","version":"0.1.0","repo":"wittywilla/WittyX","delivery":"web","entry":"index.js","api":` + string(rune('0'+api)) + `,"minServer":"0.9.5-alpha","maxServer":"0.9.x","status":"stable"}`
	files := map[string]string{"module.json": man, "LICENSE": "l", "NOTICE": "n",
		"integration.json": `{"format":"wittymodule-integration","formatVersion":2,"module":"wittyx","host":{"web":">=5"}}`}
	if ui != "" {
		files["sdui.json"] = ui
	}
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const smallUI = `{"format":"wittymodule-sdui","formatVersion":1,"module":"wittyx","catalog":2,"theme":{"scope":"wittyx"}}`

func TestCheckWantsSDUI(t *testing.T) {
	if err := checkOne(webModule(t, wittymodule.API, ""), ""); err == nil || !strings.Contains(err.Error(), "sdui.json") {
		t.Errorf("without sdui.json: %v", err)
	}
	if err := checkOne(webModule(t, wittymodule.API, smallUI), ""); err != nil {
		t.Errorf("with sdui.json: %v", err)
	}
	if err := checkOne(webModule(t, 5, smallUI), ""); err == nil || !strings.Contains(err.Error(), "api 5") {
		t.Errorf("API 5: %v", err)
	}
}

func TestPackWebCarriesSDUI(t *testing.T) {
	dir := webModule(t, wittymodule.API, smallUI)
	built := t.TempDir()
	_ = os.WriteFile(filepath.Join(built, "index.js"), []byte("export default 1"), 0o644)
	out := t.TempDir()
	if err := packWeb([]string{dir}, out, built); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "wittyx-0.1.0-SHA256SUMS"))
	if err != nil {
		matches, _ := filepath.Glob(filepath.Join(out, "*SUMS*"))
		if len(matches) == 0 {
			t.Fatal("no checksum list")
		}
		b, _ = os.ReadFile(matches[0])
	}
	if !strings.Contains(string(b), "/sdui.json") {
		t.Errorf("sdui.json isn't in the release: %s", b)
	}
}

func TestCheckRefusesSourcesOnAWebBundle(t *testing.T) {
	ui := strings.Replace(smallUI, `"theme":{"scope":"wittyx"}`, `"theme":{"scope":"wittyx"},"sources":[{"type":"wittyx.picks","label":"Picks","yields":["game"],"cardStyle":"square","paged":false,"since":2}]`, 1)
	if err := checkOne(webModule(t, wittymodule.API, ui), ""); err == nil || !strings.Contains(err.Error(), "only a helper") {
		t.Errorf("a web bundle with sources: %v", err)
	}
}
