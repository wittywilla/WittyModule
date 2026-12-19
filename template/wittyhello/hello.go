// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

// Package wittyhello is the template module: notes on any title. It uses every extension point of module
// API 7 (docs/EXTENSION-POINTS.md) and nothing but WittyModule's public packages, so a module of
// anyone's can start from a copy of this folder.
//
//   - API routes (integration.json http) answer GET and POST /items/{id}/notes and the rest;
//   - an item action, a library action, two menu entries and a player control (extends) run
//     the module's SDUI ops or open its page;
//   - a background job (extends.jobs) tidies notes on titles that were removed;
//   - a shared feature (provides: hello.notes) answers other modules' calls;
//   - an optional shared feature of another module (uses: tv.guide) is asked for, never assumed;
//   - its page, its menu entry, its home row and its settings are in sdui.json.
//
// A real module keeps its notes in its own database (data.store sqlite, in WITTYMODULE_DATA);
// this one keeps them in memory so the template has no dependency beyond WittyModule.
package wittyhello

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"sync"

	"github.com/wittywilla/wittymodule"
	"github.com/wittywilla/wittymodule/host"
	"github.com/wittywilla/wittymodule/service"
)

// Manifest is module.json, built into the program.
//
//go:embed module.json
var Manifest []byte

// Note is one note on a title.
type Note struct {
	Item int64   `json:"item"`
	User int64   `json:"user"`
	Text string  `json:"text"`
	At   float64 `json:"at,omitempty"` // a bookmark's position, in seconds
}

type notes struct {
	mu   sync.Mutex
	list []Note
}

func (n *notes) add(x Note) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.list = append(n.list, x)
}

func (n *notes) of(item, user int64) []Note {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := []Note{}
	for _, x := range n.list {
		if x.Item == item && x.User == user {
			out = append(out, x)
		}
	}
	return out
}

// keep drops notes on items no longer there.
func (n *notes) keep(there func(int64) bool) (dropped int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	kept := n.list[:0]
	for _, x := range n.list {
		if there(x.Item) {
			kept = append(kept, x)
		} else {
			dropped++
		}
	}
	n.list = kept
	return dropped
}

// Module is the module's state and its host API client.
type Module struct {
	notes notes
	// Host is the host API; left nil, it is made from what the server says when it starts the
	// service (tests set it to a fake host).
	Host *host.Client
}

// host is the host API client, once the server has said where it is.
func (m *Module) host() (*host.Client, error) {
	if m.Host != nil {
		return m.Host, nil
	}
	return host.New()
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// routes are the module's own API: the server checked who may call each, and the item.
func (m *Module) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /items/{id}/notes", func(w http.ResponseWriter, r *http.Request) {
		who := service.Who(r)
		if who.Item == nil {
			http.Error(w, "no item", http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"notes": m.notes.of(who.Item.ID, who.User)})
	})
	mux.HandleFunc("POST /items/{id}/notes", func(w http.ResponseWriter, r *http.Request) {
		who := service.Who(r)
		var in struct {
			Text string `json:"text"`
		}
		if who.Item == nil || json.NewDecoder(r.Body).Decode(&in) != nil || in.Text == "" {
			http.Error(w, "a note needs text", http.StatusBadRequest)
			return
		}
		m.notes.add(Note{Item: who.Item.ID, User: who.User, Text: in.Text})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /items/{id}/bookmarks", func(w http.ResponseWriter, r *http.Request) {
		who := service.Who(r)
		var in struct {
			At float64 `json:"at"`
		}
		if who.Item == nil || json.NewDecoder(r.Body).Decode(&in) != nil || in.At < 0 {
			http.Error(w, "a bookmark needs a position", http.StatusBadRequest)
			return
		}
		m.notes.add(Note{Item: who.Item.ID, User: who.User, Text: "Bookmark", At: in.At})
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /notes/tidy", func(w http.ResponseWriter, r *http.Request) {
		n, err := m.tidy(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, map[string]any{"dropped": n})
	})
}

// tidy asks the host which titles are still there and drops notes on the rest.
func (m *Module) tidy(ctx context.Context) (int, error) {
	h, err := m.host()
	if err != nil {
		return 0, err
	}
	m.notes.mu.Lock()
	ids := map[int64]bool{}
	for _, x := range m.notes.list {
		ids[x.Item] = true
	}
	m.notes.mu.Unlock()
	there := map[int64]bool{}
	for id := range ids {
		_, err := h.Item(ctx, host.On{}, id)
		if err == nil {
			there[id] = true
		} else if !host.IsNotFound(err) {
			return 0, err
		}
	}
	return m.notes.keep(func(id int64) bool { return there[id] }), nil
}

// count answers the shared feature hello.notes' one call: how many notes a person has on titles.
func (m *Module) count(_ context.Context, c wittymodule.FeatureCall) (json.RawMessage, error) {
	var in struct {
		Items []int64 `json:"items"`
	}
	if len(c.Body) > 0 {
		if err := json.Unmarshal(c.Body, &in); err != nil {
			return nil, err
		}
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i] < in.Items[j] })
	out := map[string]int{}
	for _, id := range in.Items {
		out[strconv.FormatInt(id, 10)] = len(m.notes.of(id, c.User))
	}
	return json.Marshal(out)
}

// guideNow shows using another module's shared feature that may not be there: ask, then call.
func (m *Module) guideNow(ctx context.Context, on host.On) (json.RawMessage, error) {
	h, err := m.host()
	if err != nil {
		return nil, err
	}
	if _, err := h.Feature(ctx, "tv.guide"); err != nil {
		return nil, err // ErrNoFeature: no guide on this server; go on without it
	}
	var now json.RawMessage
	return now, h.CallFeature(ctx, on, "tv.guide", "now", nil, &now)
}

// Config is the module's whole service.
func (m *Module) Config() service.Config {
	return service.Config{
		Manifest: Manifest,
		HTTP:     m.routes,
		Lifecycle: func(_ context.Context, call string, a wittymodule.LifecycleArgs) error {
			// install creates the database, upgrade migrates it, uninstall keeps or removes it.
			return nil
		},
		Jobs: map[string]func(context.Context, wittymodule.JobArgs) error{
			"wittyhello-tidy": func(ctx context.Context, _ wittymodule.JobArgs) error {
				_, err := m.tidy(ctx)
				return err
			},
		},
		Features: map[string]func(context.Context, wittymodule.FeatureCall) (json.RawMessage, error){
			"hello.notes": m.count,
		},
	}
}
