// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"golang.org/x/oauth2"
	goauth2 "google.golang.org/api/oauth2/v2"
	"google.golang.org/api/option"
)

func fetchTokenInfo(
	ctx context.Context, accessToken string,
) (*goauth2.Tokeninfo, error) {
	oauthSvc, err := goauth2.NewService(ctx, option.WithHTTPClient(oauth2.NewClient(ctx, nil)))
	if err != nil {
		return nil, err
	}
	return oauthSvc.Tokeninfo().AccessToken(accessToken).Context(ctx).Do()
}

func GoogleTokenVerifier(
	ctx context.Context, token string, req *http.Request,
) (*sdkauth.TokenInfo, error) {
	result, err := fetchTokenInfo(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", sdkauth.ErrInvalidToken, err)
	}

	return &sdkauth.TokenInfo{
		Scopes:     strings.Fields(result.Scope),
		Expiration: time.Now().Add(time.Duration(result.ExpiresIn) * time.Second),
		UserID:     result.UserId,
		Extra:      map[string]any{"access_token": token},
	}, nil
}
