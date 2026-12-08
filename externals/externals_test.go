package externals

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	bot "github.com/MixinNetwork/bot-api-go-client/v4"
	"github.com/MixinNetwork/supergroup.mixin.one/config"
	"github.com/MixinNetwork/supergroup.mixin.one/session"
	"github.com/golang-jwt/jwt/v5"
)

func parseJWTClaims(t *testing.T, authHeader string, pub ed25519.PublicKey) jwt.MapClaims {
	t.Helper()
	if !strings.HasPrefix(authHeader, "Bearer ") {
		t.Fatalf("missing Bearer prefix: %q", authHeader)
	}
	token, err := jwt.Parse(strings.TrimPrefix(authHeader, "Bearer "), func(token *jwt.Token) (any, error) {
		return pub, nil
	})
	if err != nil {
		t.Fatalf("jwt.Parse failed: %v", err)
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("unexpected claims type %T", token.Claims)
	}
	return claims
}

func TestUserMeFromCodeAndUserMe(t *testing.T) {
	var registeredPub ed25519.PublicKey
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]string
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			pub, err := base64.RawURLEncoding.DecodeString(payload["ed25519"])
			if err != nil || len(pub) != ed25519.PublicKeySize {
				t.Fatalf("invalid ed25519 public key: %v", err)
			}
			registeredPub = ed25519.PublicKey(pub)
			_, _ = w.Write([]byte(`{"data":{"ed25519":"server-key","scope":"PROFILE:READ","authorization_id":"auth-1"}}`))
		case "/safe/me":
			claims := parseJWTClaims(t, r.Header.Get("Authorization"), registeredPub)
			if got := r.Header.Get("X-Request-Id"); got == "" || got != claims["jti"] {
				t.Errorf("X-Request-Id = %q, jti = %v", got, claims["jti"])
			}
			if claims["iss"] != "client-1" || claims["aid"] != "auth-1" || claims["scp"] != "PROFILE:READ" {
				t.Errorf("unexpected claims: %v", claims)
			}
			_, _ = w.Write([]byte(`{"data":{"user_id":"user-1","full_name":"Alice","has_safe":true}}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	oldCfg := config.AppConfig
	config.AppConfig = &config.Config{}
	config.AppConfig.Mixin.ClientId = "client-1"
	config.AppConfig.Mixin.ClientSecret = "secret-1"
	t.Cleanup(func() { config.AppConfig = oldCfg })

	bot.SetBaseUri(server.URL)
	t.Cleanup(func() { bot.SetBaseUri(bot.DefaultApiHost) })

	me, ou, err := UserMeFromCode(context.Background(), "code-1")
	if err != nil {
		t.Fatal(err)
	}
	if me.UserId != "user-1" || ou.AuthorizationID != "auth-1" || ou.Scope != "PROFILE:READ" {
		t.Fatalf("unexpected result: me=%+v ou=%+v", me, ou)
	}

	me, err = UserMe(context.Background(), ou.AuthorizationID, ou.PrivateKey, ou.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if me.UserId != "user-1" {
		t.Fatalf("UserMe user_id = %q, want user-1", me.UserId)
	}

	if _, err := UserMe(context.Background(), "", "legacy-token", ""); !session.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized for empty authorizationID, got %v", err)
	}
}

func TestReadConversation(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	key := ed25519.NewKeyFromSeed(seed)
	pub := key.Public().(ed25519.PublicKey)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/conversations/conv-1" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		claims := parseJWTClaims(t, r.Header.Get("Authorization"), pub)
		if got := r.Header.Get("X-Request-Id"); got == "" || got != claims["jti"] {
			t.Errorf("X-Request-Id = %q, jti = %v", got, claims["jti"])
		}
		_, _ = w.Write([]byte(`{"data":{"conversation_id":"conv-1"}}`))
	}))
	defer server.Close()

	oldCfg := config.AppConfig
	config.AppConfig = &config.Config{}
	config.AppConfig.Mixin.ClientId = "client-1"
	config.AppConfig.Mixin.SessionId = "session-1"
	config.AppConfig.Mixin.SessionKey = base64.RawURLEncoding.EncodeToString(key)
	t.Cleanup(func() { config.AppConfig = oldCfg })

	bot.SetBaseUri(server.URL)
	t.Cleanup(func() { bot.SetBaseUri(bot.DefaultApiHost) })

	conv, err := ReadConversation(context.Background(), "conv-1")
	if err != nil {
		t.Fatal(err)
	}
	if conv.ConversationId != "conv-1" {
		t.Fatalf("conversation_id = %q, want conv-1", conv.ConversationId)
	}
}
