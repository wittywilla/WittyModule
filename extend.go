// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

package wittymodule

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	core "github.com/wittywilla/wittymodule/sdui/core"
)

// Module API 7: extension points and shared features (docs/EXTENSION-POINTS.md).
//
// Every module, this project's or anyone else's, reaches the host the same way: through named
// extension points that integration.json declares, and through shared features that one module
// offers and others use by name and version, through the host's registry. A module needs
// nothing from a server beyond the host features its integration.json names with a range; a
// server that offers less refuses it, and says why.
//
// The extension points and where each is declared:
//
//	menus and menu items  sdui.json navigation (the main menu); extends.menus (every other menu)
//	navigation and pages  sdui.json pages; integration.json web.routes (the web app's own screens)
//	settings sections     sdui.json settings (every app); web.settings (a web screen of its own)
//	item actions          extends.actions
//	home rows             sdui.json inserts with page "home"
//	player controls       extends.playerControls
//	background jobs       extends.jobs
//	API routes            http
//	shared features       provides and uses

// Host features of module API 7, beside HostHTTP, HostWeb, HostSDUI and HostAPI.
const (
	HostExt      = "ext"      // the extension points in extends: menus, actions, player controls, jobs
	HostFeatures = "features" // the shared-feature registry: provides, uses, and the host API's /features calls
)

// Extends is what a module adds to the host's extension points beyond its pages, routes and
// settings. The server resolves it for each person (GET /api/v1/extensions) and every app draws
// it with its own components, the same way on every platform.
type Extends struct {
	Menus          []MenuEntry     `json:"menus,omitempty"`
	Actions        []Action        `json:"actions,omitempty"`
	PlayerControls []PlayerControl `json:"playerControls,omitempty"`
	Jobs           []Job           `json:"jobs,omitempty"`
}

// Run is what happens when a person chooses a menu entry, an action or a control: exactly one of
// Op, Route and Page.
type Run struct {
	// Op is one of the module's SDUI ops (sdui.ops): the server calls its route for the person,
	// with the item's id as the route's item parameter where there is an item.
	Op string `json:"op,omitempty"`
	// Route is a place in the app, such as /tv/guide; {id} is the item's id.
	Route string `json:"route,omitempty"`
	// Page is one of the module's SDUI pages, opened in every app.
	Page string `json:"page,omitempty"`
}

// Menus a module may add to with extends.menus. The main menu is sdui.json's navigation.
const (
	MenuAccount = "account" // the person's own menu: profile, sign out
	MenuAdd     = "add"     // the Add menu: a library, a person, a recording
	MenuAdmin   = "admin"   // the administrator's tools
)

// Menus is every menu extends.menus may name.
var Menus = []string{MenuAccount, MenuAdd, MenuAdmin}

// MenuEntry is one entry in one of the host's menus.
type MenuEntry struct {
	ID    string `json:"id"`   // <module> or <module>-…
	Menu  string `json:"menu"` // one of Menus
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"` // one of the host's icons (sdui/core Icons), drawn the same in every app
	Admin bool   `json:"admin,omitempty"`
	Run   Run    `json:"run"`
}

// Where an action shows.
const (
	OnItem    = "item"    // a title's menu, its page and its card's long press
	OnLibrary = "library" // a library's menu
)

// Action is something a person can do to an item or a library, offered in its menu in every app.
type Action struct {
	ID    string `json:"id"` // <module> or <module>-…
	On    string `json:"on"` // OnItem or OnLibrary
	Label string `json:"label"`
	Icon  string `json:"icon,omitempty"`
	// MediaKinds narrows an item action to items of these kinds; LibraryKinds to items in (or
	// libraries of) these kinds. Empty is every kind.
	MediaKinds   []string `json:"mediaKinds,omitempty"`
	LibraryKinds []string `json:"libraryKinds,omitempty"`
	Admin        bool     `json:"admin,omitempty"`
	// Confirm is a question asked before it runs, for something that can't be undone.
	Confirm string `json:"confirm,omitempty"`
	Run     Run    `json:"run"`
}

// Where a player control goes.
const (
	PlaceBar  = "bar"  // the player's own row of buttons
	PlaceMenu = "menu" // the player's menu (… or the remote's menu button)
)

// PlayerControl is a button the module adds to the player, for items of some kinds.
type PlayerControl struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Icon       string   `json:"icon,omitempty"`
	MediaKinds []string `json:"mediaKinds,omitempty"` // empty: every kind the player plays
	Place      string   `json:"place"`                // PlaceBar or PlaceMenu
	Admin      bool     `json:"admin,omitempty"`
	// Run is an op (given the item, and the position as "at" in seconds) or a page; a control
	// never leaves the player for a route.
	Run Run `json:"run"`
}

// Job is background work the server runs for the module on its job runner: on a schedule, at
// start, or when an administrator runs it from Tasks. The server calls the module's service
// (CallJobRun), shows its progress in Tasks (the host API's /tasks) and never runs two at once.
type Job struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Every is how often it runs, from 1m to 168h; empty runs it only at start or by hand.
	Every   string `json:"every,omitempty"`
	AtStart bool   `json:"atStart,omitempty"`
	// Time is the most a run may take before the server stops it; 1h when left out, at most 24h.
	Time string `json:"time,omitempty"`
}

// CallJobRun runs a job, on the service's call protocol, with JobArgs.
const CallJobRun = "job.run"

// JobArgs is what a job's run is given.
type JobArgs struct {
	ID string `json:"id"`
	// Why: "schedule", "start" or "admin".
	Why string `json:"why"`
}

// Feature is a shared feature the module offers through the host's registry, for other modules
// to use: a channel guide, a picture-in-picture player, a credits finder.
type Feature struct {
	// Name is dotted lower case, such as tv.guide or player.pip. One module in use offers a name:
	// a second can't be turned on while the first is.
	Name string `json:"name"`
	// Version is the contract's semantic version: a change that breaks callers raises the major.
	Version string `json:"version"`
	// Calls are the calls it answers (CallFeature), through the host's /features/{name}/{call}.
	Calls []string `json:"calls,omitempty"`
	// Web is true when the module's web bundle registers the feature for other bundles
	// (host.features.get in the web host API).
	Web   bool   `json:"web,omitempty"`
	Label string `json:"label,omitempty"`
}

// FeatureUse is a shared feature the module uses, with the versions it works with.
type FeatureUse struct {
	Name  string `json:"name"`
	Range string `json:"range"` // ">=1.2.0 <2.0.0"
	// Optional: the module runs without it and asks the host (host API /features/{name}) whether
	// it's there. Otherwise it isn't turned on without a module that offers it.
	Optional bool `json:"optional,omitempty"`
}

// CallFeature answers a call on a shared feature, on the service's call protocol, with
// FeatureCall.
const CallFeature = "feature.call"

// FeatureCall is one call on a shared feature.
type FeatureCall struct {
	Name string `json:"name"`
	Call string `json:"call"`
	From string `json:"from"` // the module calling
	// User and Profile are the person it's for, when there is one; the provider asks the host
	// what they may see, never takes the caller's word.
	User    int64  `json:"user,omitempty"`
	Profile string `json:"profile,omitempty"`
	Body    []byte `json:"body,omitempty"` // the caller's JSON
}

var (
	featureName = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9-]*){1,3}$`)
	callName    = regexp.MustCompile(`^[a-z][a-zA-Z0-9-]{0,47}$`)
	appRoute    = regexp.MustCompile(`^(/([a-z0-9][a-z0-9._-]*|\{id\}))+$`)
)

// FeatureInRange reports whether a feature's version is within a range such as ">=1.2.0 <2.0.0"
// or "1.4.0". Parts are separated by spaces and all must hold.
func FeatureInRange(v, r string) bool {
	if !Valid(v) || !validFeatureRange(r) {
		return false
	}
	for _, part := range strings.Fields(r) {
		want := strings.TrimLeft(part, "<>=")
		c := Compare(v, want)
		ok := map[string]bool{"": c == 0, "=": c == 0, ">=": c >= 0, "<=": c <= 0, ">": c > 0, "<": c < 0}[part[:len(part)-len(want)]]
		if !ok {
			return false
		}
	}
	return true
}

func validFeatureRange(r string) bool {
	parts := strings.Fields(r)
	if len(parts) == 0 || len(parts) > 2 {
		return false
	}
	for _, p := range parts {
		want := strings.TrimLeft(p, "<>=")
		op := p[:len(p)-len(want)]
		if !slices.Contains([]string{"", "=", ">=", "<=", ">", "<"}, op) || !Valid(want) {
			return false
		}
	}
	return true
}

func ownID(id, module string) bool { return id == module || strings.HasPrefix(id, module+"-") }

// checkRun checks one Run against the module's ops and pages; routeOK allows a place in the app.
func (in *Integration) checkRun(f string, r Run, module string, routeOK bool, add func(string, string, ...any)) {
	n := 0
	for _, s := range []string{r.Op, r.Route, r.Page} {
		if s != "" {
			n++
		}
	}
	if n != 1 {
		add(f+".run", "needs exactly one of op, route and page")
		return
	}
	switch {
	case r.Op != "":
		if in.SDUI == nil || !slices.ContainsFunc(in.SDUI.Ops, func(o Op) bool { return o.ID == r.Op }) {
			add(f+".run.op", "%q isn't one of this module's sdui.ops", r.Op)
		}
	case r.Route != "":
		if !routeOK {
			add(f+".run.route", "a player control can't leave the player: use an op or a page")
		} else if !appRoute.MatchString(r.Route) {
			add(f+".run.route", "%q isn't a place in the app such as /tv/guide or /item/{id}/credits", r.Route)
		}
	case r.Page != "":
		if !ownID(r.Page, module) {
			add(f+".run.page", "must be one of this module's pages (%s or %s-…)", module, module)
		}
	}
}

// checkExtends reports the problems with the extension points and shared features.
func (in *Integration) checkExtends(m *Manifest, add func(string, string, ...any)) {
	label := func(f, s string, max int) {
		if s == "" || len([]rune(s)) > max || !plainText(s, max*4, false) {
			add(f, "needs one line of plain text, at most %d characters", max)
		}
	}
	icon := func(f, s string) {
		if s != "" && !slices.Contains(core.Icons, s) {
			add(f, "%q isn't one of the host's icons (%s)", s, strings.Join(core.Icons, ", "))
		}
	}
	kinds := func(f string, ks []string) {
		for i, k := range ks {
			if !kindName.MatchString(k) {
				add(fmt.Sprintf("%s[%d]", f, i), "%q isn't a kind", k)
			}
		}
	}
	// Ids are unique within each kind of extension point: a menu entry and the job it runs may
	// share one.
	ids := map[string]bool{}
	id := func(f, s string) {
		kind, _, _ := strings.Cut(f, "[")
		if !idName.MatchString(s) || !ownID(s, m.ID) {
			add(f, "must be %s or %s-…", m.ID, m.ID)
		} else if ids[kind+" "+s] {
			add(f, "%q is used twice", s)
		}
		ids[kind+" "+s] = true
	}

	if e := in.Extends; e != nil {
		for i, x := range e.Menus {
			f := fmt.Sprintf("extends.menus[%d]", i)
			id(f+".id", x.ID)
			if !slices.Contains(Menus, x.Menu) {
				add(f+".menu", "must be %s (the main menu is sdui.json's navigation)", strings.Join(Menus, ", "))
			}
			if x.Menu == MenuAdmin && !x.Admin {
				add(f+".admin", "an entry in the admin menu is for administrators: set admin")
			}
			label(f+".label", x.Label, 40)
			icon(f+".icon", x.Icon)
			in.checkRun(f, x.Run, m.ID, true, add)
		}
		for i, x := range e.Actions {
			f := fmt.Sprintf("extends.actions[%d]", i)
			id(f+".id", x.ID)
			if x.On != OnItem && x.On != OnLibrary {
				add(f+".on", "must be item or library")
			}
			if x.On == OnLibrary && len(x.MediaKinds) > 0 {
				add(f+".mediaKinds", "a library action is narrowed by libraryKinds")
			}
			label(f+".label", x.Label, 40)
			icon(f+".icon", x.Icon)
			kinds(f+".mediaKinds", x.MediaKinds)
			kinds(f+".libraryKinds", x.LibraryKinds)
			if x.Confirm != "" && (len([]rune(x.Confirm)) > 200 || !plainText(x.Confirm, 800, false)) {
				add(f+".confirm", "at most 200 characters of plain text")
			}
			in.checkRun(f, x.Run, m.ID, true, add)
		}
		for i, x := range e.PlayerControls {
			f := fmt.Sprintf("extends.playerControls[%d]", i)
			id(f+".id", x.ID)
			label(f+".label", x.Label, 40)
			icon(f+".icon", x.Icon)
			if x.Place == PlaceBar && x.Icon == "" {
				add(f+".icon", "a control on the player's bar is drawn as an icon: name one")
			}
			if x.Place != PlaceBar && x.Place != PlaceMenu {
				add(f+".place", "must be bar or menu")
			}
			kinds(f+".mediaKinds", x.MediaKinds)
			in.checkRun(f, x.Run, m.ID, false, add)
		}
		if len(e.Jobs) > 0 && m.Delivery != DeliveryHelper {
			add("extends.jobs", "jobs need a module with a service (delivery helper)")
		}
		for i, x := range e.Jobs {
			f := fmt.Sprintf("extends.jobs[%d]", i)
			id(f+".id", x.ID)
			label(f+".label", x.Label, 60)
			if x.Every != "" {
				if d, err := time.ParseDuration(x.Every); err != nil || d < time.Minute || d > 168*time.Hour {
					add(f+".every", "%q isn't a time from 1m to 168h", x.Every)
				}
			}
			if x.Time != "" {
				if d, err := time.ParseDuration(x.Time); err != nil || d < time.Second || d > 24*time.Hour {
					add(f+".time", "%q isn't a time from 1s to 24h", x.Time)
				}
			}
		}
		n := len(e.Menus) + len(e.Actions) + len(e.PlayerControls) + len(e.Jobs)
		if n > 64 {
			add("extends", "at most 64 entries in all")
		}
	}

	names := map[string]bool{}
	for i, p := range in.Provides {
		f := fmt.Sprintf("provides[%d]", i)
		if !featureName.MatchString(p.Name) {
			add(f+".name", "%q isn't a feature name such as tv.guide", p.Name)
		} else if names[p.Name] {
			add(f+".name", "%q is offered twice", p.Name)
		}
		names[p.Name] = true
		if !Valid(p.Version) {
			add(f+".version", "%q isn't a version such as 1.0.0", p.Version)
		}
		if len(p.Calls) == 0 && !p.Web {
			add(f, "offers nothing: list its calls, or set web")
		}
		if len(p.Calls) > 0 && m.Delivery != DeliveryHelper {
			add(f+".calls", "calls are answered by a service (delivery helper)")
		}
		if p.Web && !m.HasWeb() {
			add(f+".web", "the module has no web part")
		}
		seen := map[string]bool{}
		for j, c := range p.Calls {
			if !callName.MatchString(c) || seen[c] {
				add(fmt.Sprintf("%s.calls[%d]", f, j), "%q isn't a call name, or is listed twice", c)
			}
			seen[c] = true
		}
		if p.Label != "" && (len([]rune(p.Label)) > 60 || !plainText(p.Label, 240, false)) {
			add(f+".label", "at most 60 characters of plain text")
		}
	}
	used := map[string]bool{}
	for i, u := range in.Uses {
		f := fmt.Sprintf("uses[%d]", i)
		if !featureName.MatchString(u.Name) {
			add(f+".name", "%q isn't a feature name such as tv.guide", u.Name)
		} else if used[u.Name] {
			add(f+".name", "%q is listed twice", u.Name)
		} else if names[u.Name] {
			add(f+".name", "%q is this module's own: use it directly", u.Name)
		}
		used[u.Name] = true
		if !validFeatureRange(u.Range) {
			add(f+".range", "%q isn't a range such as \">=1.2.0 <2.0.0\"", u.Range)
		}
	}
}

// checkHostRanges enforces API 7's promise: a module needs nothing beyond the host features it
// names, so it names a range for every one it uses.
func (in *Integration) checkHostRanges(m *Manifest, add func(string, string, ...any)) {
	need := func(feature, why string) {
		if _, ok := in.Host[feature]; !ok {
			add("host."+feature, "needs a range: the module uses %s", why)
		}
	}
	if len(in.HTTP) > 0 {
		need(HostHTTP, "routes")
	}
	if in.Web != nil || m.HasWeb() {
		need(HostWeb, "a web part")
	}
	if m.Delivery == DeliveryHelper {
		need(HostAPI, "a service, which calls the host API")
	}
	if e := in.Extends; e != nil && len(e.Menus)+len(e.Actions)+len(e.PlayerControls)+len(e.Jobs) > 0 {
		need(HostExt, "extension points (extends)")
	}
	if len(in.Provides) > 0 || len(in.Uses) > 0 {
		need(HostFeatures, "shared features (provides, uses)")
	}
}

// ExtendsSummary is what a catalogue says of the extension points and features, for the store.
type ExtendsSummary struct {
	Menus    []string `json:"menus,omitempty"`
	Actions  []string `json:"actions,omitempty"`
	Controls []string `json:"controls,omitempty"`
	Jobs     []string `json:"jobs,omitempty"`
	Provides []string `json:"provides,omitempty"` // name@version
	Uses     []string `json:"uses,omitempty"`     // name range
}

func (in *Integration) extendsSummary() *ExtendsSummary {
	var s ExtendsSummary
	if e := in.Extends; e != nil {
		for _, x := range e.Menus {
			s.Menus = append(s.Menus, x.Label)
		}
		for _, x := range e.Actions {
			s.Actions = append(s.Actions, x.Label)
		}
		for _, x := range e.PlayerControls {
			s.Controls = append(s.Controls, x.Label)
		}
		for _, x := range e.Jobs {
			s.Jobs = append(s.Jobs, x.Label)
		}
	}
	for _, p := range in.Provides {
		s.Provides = append(s.Provides, p.Name+"@"+p.Version)
	}
	for _, u := range in.Uses {
		s.Uses = append(s.Uses, u.Name+" "+u.Range)
	}
	if len(s.Menus)+len(s.Actions)+len(s.Controls)+len(s.Jobs)+len(s.Provides)+len(s.Uses) == 0 {
		return nil
	}
	return &s
}
