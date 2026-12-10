// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

package wittyhello

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/wittywilla/wittymodule"
	"github.com/wittywilla/wittymodule/host"
	"github.com/wittywilla/wittymodule/sdui"
	"github.com/wittywilla/wittymodule/service"
)

// These tests are the kit's promise to anyone making a module: one built only from WittyModule's
// public packages, declaring what it adds in its three files, passes every check a server makes,
// and works through the same calls a server makes.

// offers is what a server of module API 7 offers (WittyMediaServer 0.9.5-alpha).
var offers = map[string]int{
	wittymodule.HostHTTP: 1, wittymodule.HostWeb: 6, wittymodule.HostSDUI: 8,
	wittymodule.HostAPI: host.Version, wittymodule.HostExt: 1, wittymodule.HostFeatures: 1,
}

func readFiles(t *testing.T) (*wittymodule.Manifest, *wittymodule.Integration) {
	t.Helper()
	m, err := wittymodule.ParseManifest(Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if ps := m.Problems(); len(ps) > 0 {
		t.Fatalf("module.json: %v", ps)
	}
	b, err := os.ReadFile(wittymodule.IntegrationFile)
	if err != nil {
		t.Fatal(err)
	}
	in, err := wittymodule.ParseIntegration(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Validate(m); err != nil {
		t.Fatalf("integration.json:\n%v", err)
	}
	return m, in
}

func TestTheFilesPassEveryCheck(t *testing.T) {
	m, in := readFiles(t)
	if m.API != wittymodule.API || m.MinServer != wittymodule.FirstServer {
		t.Fatalf("the template is for module API %d from %s, not %d from %s", wittymodule.API, wittymodule.FirstServer, m.API, m.MinServer)
	}
	ui, err := sdui.ReadFile(wittymodule.SDUIFile, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := sdui.Errors(sdui.Check(ui, m.ID)); err != nil {
		t.Fatalf("sdui.json:\n%v", err)
	}
	// Every extension point is used, so the template shows each one.
	e := in.Extends
	if e == nil || len(e.Menus) == 0 || len(e.Actions) == 0 || len(e.PlayerControls) == 0 || len(e.Jobs) == 0 ||
		len(in.Provides) == 0 || len(in.Uses) == 0 || len(in.HTTP) == 0 ||
		len(ui.Pages) == 0 || len(ui.Navigation) == 0 || len(ui.Inserts) == 0 || len(ui.Settings) == 0 {
		t.Fatal("the template leaves out an extension point")
	}
	if s := in.Summary(); s.Extends == nil || len(s.Extends.Provides) != 1 || s.Extends.Provides[0] != "hello.notes@1.0.0" {
		t.Fatalf("summary %+v", s.Extends)
	}
}

// The only thing a module needs from a server is the host features it names: a server that
// offers them runs it, one that offers less refuses it and says what is missing.
func TestItNeedsOnlyWhatItNames(t *testing.T) {
	_, in := readFiles(t)
	if err := host.Needs(in, offers); err != nil {
		t.Fatal(err)
	}
	older := map[string]int{}
	for k, v := range offers {
		older[k] = v
	}
	delete(older, wittymodule.HostExt)
	if err := host.Needs(in, older); err == nil || !strings.Contains(err.Error(), "ext") {
		t.Fatalf("a server without extension points: %v", err)
	}
}

// It imports nothing of anyone's but WittyModule's public packages (cmd/wittyhello only starts it).
func TestOnlyThePublicAPI(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "hello.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	public := map[string]bool{"github.com/wittywilla/wittymodule": true, "github.com/wittywilla/wittymodule/host": true,
		"github.com/wittywilla/wittymodule/service": true, "github.com/wittywilla/wittymodule/sdui": true}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if strings.Contains(p, ".") && !public[p] {
			t.Errorf("imports %s", p)
		}
	}
}

// asked is a request as the server passes it to a module route: who, and the item checked.
func asked(method, path, body string, user, item int64) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set(service.HeaderUser, strconv.FormatInt(user, 10))
	it, _ := json.Marshal(service.Item{ID: item, Library: 1, Kind: "movie", Title: "A title"})
	r.Header.Set(service.HeaderItem, base64.RawURLEncoding.EncodeToString(it))
	return r
}

func TestRoutesActionsAndControls(t *testing.T) {
	m := &Module{}
	mux := http.NewServeMux()
	m.Config().HTTP(mux)
	// The item action's op (wittyhello.note.add → POST /items/{id}/notes) and the player control's.
	for _, c := range []struct{ path, body string }{{"/items/7/notes", `{"text":"Watch again"}`}, {"/items/7/bookmarks", `{"at":61.5}`}} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, asked("POST", c.path, c.body, 3, 7))
		if w.Code != http.StatusCreated {
			t.Fatalf("%s: %d %s", c.path, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, asked("GET", "/items/7/notes", "", 3, 7))
	var got struct{ Notes []Note }
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Notes) != 2 || got.Notes[1].At != 61.5 {
		t.Fatalf("notes %s", w.Body)
	}
	// Someone else's notes are their own.
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, asked("GET", "/items/7/notes", "", 4, 7))
	if strings.Contains(w.Body.String(), "Watch again") {
		t.Fatal("another person sees the notes")
	}
}

// fakeHost answers the host API the way a server does: items 1 and 7 exist, the tv.guide feature
// is offered when guide is true.
func fakeHost(t *testing.T, guide bool) *host.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Witty-Host", "1")
		if r.Header.Get(host.HeaderToken) != "secret" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.URL.Path == host.Base+"/items/1", r.URL.Path == host.Base+"/items/7":
			_, _ = w.Write([]byte(`{"id":1}`))
		case r.URL.Path == host.Base+"/features/tv.guide" && guide:
			_, _ = w.Write([]byte(`{"name":"tv.guide","version":"1.3.0","module":"wittytv","calls":["now"]}`))
		case r.URL.Path == host.Base+"/features/tv.guide/now" && guide && r.Method == "POST":
			_, _ = w.Write([]byte(`{"channels":[]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not here"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return host.NewAt(srv.URL, "secret", offers)
}

func TestTheJobTidiesThroughTheHost(t *testing.T) {
	m := &Module{Host: fakeHost(t, false)}
	for _, item := range []int64{1, 2, 7} {
		m.notes.add(Note{Item: item, User: 3, Text: "x"})
	}
	job := m.Config().Jobs["wittyhello-tidy"]
	if job == nil {
		t.Fatal("no tidy job")
	}
	if err := job(context.Background(), wittymodule.JobArgs{ID: "wittyhello-tidy", Why: "schedule"}); err != nil {
		t.Fatal(err)
	}
	if len(m.notes.of(2, 3)) != 0 || len(m.notes.of(1, 3)) != 1 || len(m.notes.of(7, 3)) != 1 {
		t.Fatalf("after tidying: %+v", m.notes.list)
	}
}

func TestItOffersASharedFeature(t *testing.T) {
	m := &Module{}
	m.notes.add(Note{Item: 7, User: 3, Text: "x"})
	f := m.Config().Features["hello.notes"]
	out, err := f(context.Background(), wittymodule.FeatureCall{Name: "hello.notes", Call: "count", From: "wittyother", User: 3, Body: []byte(`{"items":[7,8]}`)})
	if err != nil || string(out) != `{"7":1,"8":0}` {
		t.Fatalf("%s %v", out, err)
	}
}

func TestItUsesAnOptionalFeatureOnlyWhenThere(t *testing.T) {
	m := &Module{Host: fakeHost(t, false)}
	if _, err := m.guideNow(context.Background(), host.On{User: 3}); !errors.Is(err, host.ErrNoFeature) {
		t.Fatalf("without a guide: %v", err)
	}
	m.Host = fakeHost(t, true)
	if out, err := m.guideNow(context.Background(), host.On{User: 3}); err != nil || string(out) != `{"channels":[]}` {
		t.Fatalf("with a guide: %s %v", out, err)
	}
}
