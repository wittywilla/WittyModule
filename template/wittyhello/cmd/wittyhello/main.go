// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 WittyWilla and contributors

// Command wittyhello is the template module's service, which WittyMediaServer starts by itself.
package main

import (
	"github.com/wittywilla/wittymodule/service"
	"github.com/wittywilla/wittymodule/template/wittyhello"
)

func main() {
	m := &wittyhello.Module{}
	service.Main(m.Config())
}
