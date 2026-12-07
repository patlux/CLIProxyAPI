package gemini

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	coreexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdkconfig "github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

type decisionsCaptureExecutor struct {
	provider string
	gotReq   coreexecutor.Request
	gotOpts  coreexecutor.Options
	respBody []byte
}

func (e *decisionsCaptureExecutor) Identifier() string { return e.provider }

func (e *decisionsCaptureExecutor) Execute(_ context.Context, _ *coreauth.Auth, req coreexecutor.Request, opts coreexecutor.Options) (coreexecutor.Response, error) {
	e.gotReq = req
	e.gotOpts = opts
	return coreexecutor.Response{Payload: e.respBody}, nil
}

func (e *decisionsCaptureExecutor) ExecuteStream(context.Context, *coreauth.Auth, coreexecutor.Request, coreexecutor.Options) (*coreexecutor.StreamResult, error) {
	return nil, nil
}

func (e *decisionsCaptureExecutor) Refresh(_ context.Context, a *coreauth.Auth) (*coreauth.Auth, error) {
	return a, nil
}

func (e *decisionsCaptureExecutor) CountTokens(context.Context, *coreauth.Auth, coreexecutor.Request, coreexecutor.Options) (coreexecutor.Response, error) {
	return coreexecutor.Response{}, nil
}

func (e *decisionsCaptureExecutor) HttpRequest(context.Context, *coreauth.Auth, *http.Request) (*http.Response, error) {
	return nil, nil
}

func TestDecisionsHandlerValidationErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewGeminiAPIHandler(handlers.NewBaseAPIHandlers(&sdkconfig.SDKConfig{}, nil))

	for _, tt := range []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{`},
		{name: "non-object", body: `[]`},
		{name: "missing model", body: `{"input":"hi","questions":{"q":{"type":"noul"}}}`},
		{name: "stream true", body: `{"model":"gemini-decision-1","input":"hi","questions":{"q":{"type":"noul"}},"stream":true}`},
		{name: "stream string", body: `{"model":"gemini-decision-1","input":"hi","questions":{"q":{"type":"noul"}},"stream":"true"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", strings.NewReader(tt.body))
			ctx.Request.Header.Set("Content-Type", "application/json")
			h.Decisions(ctx)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
		})
	}
}

func TestDecisionsHandlerNormalizesModelAndSetsActionMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const modelID = "decisions-handler-test-model"
	const respJSON = `{"answers":{"q":{"type":"noul","noul":0.8,"confidence":0.8}},"usage":{"total_input_tokens":10,"total_output_tokens":0,"total_tokens":10}}`

	manager := coreauth.NewManager(nil, nil, nil)
	exec := &decisionsCaptureExecutor{provider: "gemini", respBody: []byte(respJSON)}
	manager.RegisterExecutor(exec)
	cred := &coreauth.Auth{ID: "decisions-handler-auth", Provider: "gemini", Status: coreauth.StatusActive}
	if _, err := manager.Register(context.Background(), cred); err != nil {
		t.Fatalf("register auth: %v", err)
	}
	registry.GetGlobalRegistry().RegisterClient(cred.ID, "gemini", []*registry.ModelInfo{{ID: modelID, Type: "gemini", OwnedBy: "google"}})
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(cred.ID) })

	h := NewGeminiAPIHandler(handlers.NewBaseAPIHandlers(&sdkconfig.SDKConfig{}, manager))

	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", strings.NewReader(`{"model":"models/`+modelID+`","input":"hi","questions":{"q":{"type":"noul","instructions":"ok?"}}}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	h.Decisions(ctx)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if rec.Body.String() != respJSON {
		t.Fatalf("body = %q, want %q", rec.Body.String(), respJSON)
	}
	if exec.gotReq.Model != modelID {
		t.Fatalf("req.Model = %q, want %q", exec.gotReq.Model, modelID)
	}
	if got, _ := exec.gotReq.Metadata[coreexecutor.RequestActionMetadataKey].(string); got != helps.GeminiDecisionsAction {
		t.Fatalf("req.Metadata[action] = %#v, want %q", exec.gotReq.Metadata[coreexecutor.RequestActionMetadataKey], helps.GeminiDecisionsAction)
	}
}
