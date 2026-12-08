package externals

import (
	"context"
	"strings"

	"github.com/MixinNetwork/bot-api-go-client/v4"
	"github.com/MixinNetwork/supergroup.mixin.one/config"
	"github.com/MixinNetwork/supergroup.mixin.one/session"
)

func UserMeFromCode(ctx context.Context, code string) (*bot.UserMeView, *bot.OAuthUser, error) {
	mixin := config.AppConfig.Mixin
	ou, err := bot.OAuthExchangeCode(ctx, mixin.ClientId, mixin.ClientSecret, code, "")
	if err != nil {
		return nil, nil, parseError(ctx, err)
	}
	if !strings.Contains(ou.Scope, "PROFILE:READ") {
		return nil, nil, session.ForbiddenError(ctx)
	}
	me, err := bot.UserMeForOAuth(ctx, ou)
	if err != nil {
		return nil, nil, parseError(ctx, err)
	}
	return me, ou, nil
}

func UserMe(ctx context.Context, authorizationID, private, scope string) (*bot.UserMeView, error) {
	if authorizationID == "" {
		return nil, session.AuthorizationError(ctx)
	}
	mixin := config.AppConfig.Mixin
	return bot.UserMeForOAuth(ctx, &bot.OAuthUser{
		AppID:           mixin.ClientId,
		AuthorizationID: authorizationID,
		PrivateKey:      config.SDKPrivateKey(private),
		Scope:           scope,
	})
}
