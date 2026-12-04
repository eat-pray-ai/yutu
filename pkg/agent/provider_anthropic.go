// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

//go:build anthropic

package agent

import (
	"context"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/anthropicmodel"
)

func init() {
	anthropicEnabled = true
	newAnthropicModel = func(ctx context.Context, cfg Config) (model.LLM, error) {
		return anthropicmodel.NewModel(
			ctx, cfg.Model, anthropicmodel.ClientConfig{
				APIKey:  cfg.APIKey,
				BaseURL: cfg.BaseURL,
			},
		)
	}
}
