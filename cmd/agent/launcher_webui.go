// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

//go:build webui

package agent

import "google.golang.org/adk/v2/cmd/launcher/web/webui"

func init() {
	webSublaunchers = append(webSublaunchers, webui.NewLauncher)
}
