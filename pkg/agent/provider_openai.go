// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

//go:build openai

package agent

import (
	"context"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
)

func init() {
	openaiEnabled = true
	newOpenAIModel = func(ctx context.Context, cfg Config) (model.LLM, error) {
		return openaimodel.NewModel(
			ctx, cfg.Model, &openaimodel.ClientConfig{
				APIKey:  cfg.APIKey,
				BaseURL: cfg.BaseURL,
			},
		)
	}
}
