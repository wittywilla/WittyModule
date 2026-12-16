// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

package wittymodule

import (
	"strings"
	"testing"
)

func extManifest() *Manifest {
	return &Manifest{ID: "wittyx", Name: "X", Version: "0.1.0", Delivery: DeliveryHelper, Entry: "wittyx",
		API: API, MinServer: FirstServer, MaxServer: "0.9.x", Status: StatusStable}
}

func extFile(body string) string {
	return `{"format":"wittymodule-integration","formatVersion":2,"module":"wittyx",` + body + `}`
}

func problemsOf(t *testing.T, body string) string {
	t.Helper()
	in, err := ParseIntegration([]byte(extFile(body)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range in.Check(extManifest()) {
		b.WriteString(p.String() + "\n")
	}
	return b.String()
}

func TestExtendsGood(t *testing.T) {
	got := problemsOf(t, `"host":{"http":">=1","host":">=3","ext":">=1 <2","features":">=1 <2"},
	  "http":[{"path":"/items/{id}/x","methods":["POST"],"auth":"user","item":"id"}],
	  "sdui":{"ops":[{"id":"wittyx.do","http":"POST /items/{id}/x"}]},
	  "extends":{
	    "menus":[{"id":"wittyx","menu":"add","label":"Add an x","icon":"plus","run":{"page":"wittyx"}}],
	    "actions":[{"id":"wittyx-do","on":"item","label":"Do it","mediaKinds":["movie"],"confirm":"Sure?","run":{"op":"wittyx.do"}}],
	    "playerControls":[{"id":"wittyx-c","label":"Mark","icon":"star","place":"bar","run":{"op":"wittyx.do"}}],
	    "jobs":[{"id":"wittyx-j","label":"Refresh","every":"6h","atStart":true,"time":"30m"}]},
	  "provides":[{"name":"x.things","version":"1.2.0","calls":["list"]}],
	  "uses":[{"name":"tv.guide","range":">=1.0.0 <2.0.0","optional":true}]`)
	if got != "" {
		t.Fatalf("a good file has problems:\n%s", got)
	}
}

func TestExtendsRefusals(t *testing.T) {
	host := `"host":{"host":">=3","ext":">=1","features":">=1"},`
	for _, c := range []struct{ body, want string }{
		{`"extends":{"jobs":[{"id":"wittyx","label":"J"}]}`, "host.ext: needs a range"},
		{`"host":{"host":">=3"},"provides":[{"name":"x.y","version":"1.0.0","calls":["a"]}]`, "host.features: needs a range"},
		{host + `"extends":{"menus":[{"id":"other","menu":"add","label":"L","run":{"page":"wittyx"}}]}`, "must be wittyx or wittyx-"},
		{host + `"extends":{"menus":[{"id":"wittyx","menu":"main","label":"L","run":{"page":"wittyx"}}]}`, "the main menu is sdui.json's navigation"},
		{host + `"extends":{"menus":[{"id":"wittyx","menu":"admin","label":"L","run":{"page":"wittyx"}}]}`, "set admin"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"item","label":"L","run":{}}]}`, "exactly one of op, route and page"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"item","label":"L","run":{"op":"wittyx.nope"}}]}`, "isn't one of this module's sdui.ops"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"item","label":"L","run":{"page":"wittyother"}}]}`, "one of this module's pages"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"library","label":"L","mediaKinds":["movie"],"run":{"page":"wittyx"}}]}`, "narrowed by libraryKinds"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"item","label":"L","icon":"unicorn","run":{"page":"wittyx"}}]}`, "isn't one of the host's icons"},
		{host + `"extends":{"actions":[{"id":"wittyx","on":"item","label":"","run":{"page":"wittyx"}}]}`, "plain text"},
		{host + `"extends":{"playerControls":[{"id":"wittyx","label":"L","place":"bar","run":{"page":"wittyx"}}]}`, "drawn as an icon"},
		{host + `"extends":{"playerControls":[{"id":"wittyx","label":"L","icon":"star","place":"menu","run":{"route":"/x"}}]}`, "can't leave the player"},
		{host + `"extends":{"jobs":[{"id":"wittyx","label":"J","every":"10s"}]}`, "from 1m to 168h"},
		{host + `"extends":{"jobs":[{"id":"wittyx","label":"J","time":"48h"}]}`, "from 1s to 24h"},
		{host + `"extends":{"jobs":[{"id":"wittyx","label":"J"},{"id":"wittyx","label":"K"}]}`, "used twice"},
		{host + `"provides":[{"name":"Guide","version":"1.0.0","calls":["a"]}]`, "isn't a feature name"},
		{host + `"provides":[{"name":"x.y","version":"one","calls":["a"]}]`, "isn't a version"},
		{host + `"provides":[{"name":"x.y","version":"1.0.0"}]`, "offers nothing"},
		{host + `"provides":[{"name":"x.y","version":"1.0.0","web":true}]`, "has no web part"},
		{host + `"uses":[{"name":"x.y","range":"~1"}]`, "isn't a range"},
		{host + `"provides":[{"name":"x.y","version":"1.0.0","calls":["a"]}],"uses":[{"name":"x.y","range":">=1.0.0"}]`, "this module's own"},
	} {
		if got := problemsOf(t, c.body); !strings.Contains(got, c.want) {
			t.Errorf("%s\nwant %q, got:\n%s", c.body, c.want, got)
		}
	}
}

func TestFeatureInRange(t *testing.T) {
	for _, c := range []struct {
		v, r string
		ok   bool
	}{
		{"1.2.0", ">=1.0.0 <2.0.0", true},
		{"2.0.0", ">=1.0.0 <2.0.0", false},
		{"1.0.0", "1.0.0", true},
		{"1.0.1", "=1.0.0", false},
		{"1.0.0-alpha", ">=1.0.0", false},
		{"0.9.0", ">0.8.0 <=0.9.0", true},
		{"1.0.0", "", false},
		{"1.0.0", ">=1.0.0 <2.0.0 <3.0.0", false},
		{"x", ">=1.0.0", false},
	} {
		if got := FeatureInRange(c.v, c.r); got != c.ok {
			t.Errorf("FeatureInRange(%q, %q) = %v", c.v, c.r, got)
		}
	}
}
