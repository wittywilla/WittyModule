# WittyHello: the template module

A complete module of module API 7 that uses every extension point
([docs/EXTENSION-POINTS.md](../../docs/EXTENSION-POINTS.md)) and only WittyModule's public packages. It keeps notes
on any title.

| File | What it shows |
|---|---|
| `module.json` | The manifest: API 7, `minServer` 0.9.5-alpha, a service with its own data |
| `integration.json` | Routes, SDUI ops, menus, actions, a player control, a job, a shared feature it offers and one it uses if it's there |
| `sdui.json` | Its page, its main-menu entry, a home row and its settings, drawn by every app |
| `hello.go` | The service: routes, the job, the shared feature, and asking for an optional feature |
| `cmd/wittyhello` | The program a server starts |
| `hello_test.go` | Every check a server makes, and every call a server makes, against a fake host |

To start a module of your own, copy this folder, rename `wittyhello` everywhere (the id is the folder's
name), and keep the tests: they are what a server will hold your module to. Then:

```bash
go run github.com/wittywilla/wittymodule/cmd/wittymodule check .
```

It keeps its notes in memory, so they're lost when the server restarts. A real module keeps them in its own
database (`data.store: sqlite`, in `WITTYMODULE_DATA`).
