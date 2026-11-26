package auth

import (
	"context"
	"net/http"
	"testing"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// xaiRefusalRules mirrors the homelab deployment rule: a Grok content refusal
// arrives as HTTP 403 permission-denied, but it is caused by the request, not
// by the credential, so it must not put the only xAI credential into the
// 30-minute 401/402/403 cooldown.
var xaiRefusalRules = map[string][]internalconfig.RequestScopedErrorRule{
	"xai": {
		{
			Status:      http.StatusForbidden,
			MatchRegexr: []string{"(?i)can.t help with that request"},
			Action:      "stop",
		},
	},
}

func runXAIForbiddenTwice(t *testing.T, cfg *internalconfig.Config, firstBody string) (execCount int, second error) {
	t.Helper()
	previous := quotaCooldownDisabled.Load()
	quotaCooldownDisabled.Store(false)
	t.Cleanup(func() { quotaCooldownDisabled.Store(previous) })

	m := NewManager(nil, nil, nil)
	m.SetConfig(cfg)

	auth := &Auth{
		ID:         "auth-xai-oauth-" + t.Name(),
		Provider:   "xai",
		Status:     StatusActive,
		Attributes: map[string]string{"auth_kind": "oauth"},
	}
	reg := registry.GetGlobalRegistry()
	reg.RegisterClient(auth.ID, "xai", []*registry.ModelInfo{{ID: "grok-4.6"}})
	t.Cleanup(func() { reg.UnregisterClient(auth.ID) })
	if _, err := m.Register(context.Background(), auth); err != nil {
		t.Fatalf("register auth: %v", err)
	}

	m.RegisterExecutor(&mockCustomErrorExecutor{
		identifier: "xai",
		executeFn: func(ctx context.Context, a *Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
			execCount++
			if execCount == 1 {
				return cliproxyexecutor.Response{}, customStatusError{code: http.StatusForbidden, msg: firstBody}
			}
			return cliproxyexecutor.Response{Payload: []byte(`{"ok":true}`)}, nil
		},
	})

	req := cliproxyexecutor.Request{Model: "grok-4.6"}
	if _, err := m.Execute(context.Background(), []string{"xai"}, req, cliproxyexecutor.Options{}); err == nil {
		t.Fatal("first request: expected the upstream 403, got nil")
	}
	_, second = m.Execute(context.Background(), []string{"xai"}, req, cliproxyexecutor.Options{})
	return execCount, second
}

func TestOAuthRequestScopedErrors_XAIRefusalDoesNotCoolCredential(t *testing.T) {
	for _, body := range []string{
		`{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`,
		`{"code":"permission-denied","error":"I’m sorry, I can’t help with that request."}`,
	} {
		t.Run(body, func(t *testing.T) {
			execCount, second := runXAIForbiddenTwice(t, &internalconfig.Config{OAuthRequestScopedErrors: xaiRefusalRules}, body)
			if second != nil {
				t.Fatalf("second request after refusal failed: %v", second)
			}
			if execCount != 2 {
				t.Fatalf("expected the credential to serve the second request, execCount=%d", execCount)
			}
		})
	}
}

func TestOAuthRequestScopedErrors_XAIRefusalWithoutRuleCoolsCredential(t *testing.T) {
	body := `{"code":"permission-denied","error":"I'm sorry, I can't help with that request."}`
	execCount, second := runXAIForbiddenTwice(t, &internalconfig.Config{}, body)
	if second == nil || execCount != 1 {
		t.Fatalf("expected the 403 to cool the only credential (second err=%v, execCount=%d)", second, execCount)
	}
}

func TestOAuthRequestScopedErrors_XAIOtherForbiddenStillCoolsCredential(t *testing.T) {
	body := `{"code":"permission-denied","error":"Your team is not allowed to use this model."}`
	execCount, second := runXAIForbiddenTwice(t, &internalconfig.Config{OAuthRequestScopedErrors: xaiRefusalRules}, body)
	if second == nil || execCount != 1 {
		t.Fatalf("expected a non-refusal 403 to keep cooling the credential (second err=%v, execCount=%d)", second, execCount)
	}
}
