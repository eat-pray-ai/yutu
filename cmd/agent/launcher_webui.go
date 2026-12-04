// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

//go:build webui

package agent

import (
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
)

func init() {
	newLauncher = func() launcher.Launcher {
		return full.NewLauncher()
	}
}
