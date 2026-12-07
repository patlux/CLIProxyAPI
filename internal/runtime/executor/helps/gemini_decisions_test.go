package helps

import (
	"testing"

	"github.com/MoeForge/moego/ojson"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func TestGeminiDecisionAction(t *testing.T) {
	req := cliproxyexecutor.Request{
		Metadata: map[string]any{cliproxyexecutor.RequestActionMetadataKey: " decisions "},
	}
	if got := GeminiDecisionAction(req); got != GeminiDecisionsAction {
		t.Fatalf("GeminiDecisionAction() = %q, want %q", got, GeminiDecisionsAction)
	}
	for _, nonDecision := range []cliproxyexecutor.Request{
		{},
		{Metadata: map[string]any{}},
		{Metadata: map[string]any{cliproxyexecutor.RequestActionMetadataKey: "generateContent"}},
		{Metadata: map[string]any{cliproxyexecutor.RequestActionMetadataKey: 42}},
	} {
		if got := GeminiDecisionAction(nonDecision); got != "" {
			t.Fatalf("GeminiDecisionAction(%+v) = %q, want empty", nonDecision, got)
		}
	}
}

func TestNormalizeGeminiModelResourceName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "gemini-decision-1", want: "gemini-decision-1"},
		{in: "models/gemini-decision-1", want: "gemini-decision-1"},
		{in: " models/google/gemini-decision-1 ", want: "google/gemini-decision-1"},
		{in: "models/", want: "models/"},
		{in: "  ", want: ""},
	}
	for _, tt := range tests {
		if got := NormalizeGeminiModelResourceName(tt.in); got != tt.want {
			t.Errorf("NormalizeGeminiModelResourceName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPrepareGeminiDecisionsDocValidAndNormalizesModel(t *testing.T) {
	payload := []byte(`{"model":"models/google/gemini-decision-1","input":[{"type":"text","text":"cracked mug"}],"questions":{"is_damaged":{"type":"noul","instructions":"Damaged?"}}}`)
	doc, err := PrepareGeminiDecisionsDoc(payload, "models/gemini-decision-1")
	if err != nil {
		t.Fatalf("PrepareGeminiDecisionsDoc() error = %v", err)
	}
	out := doc.Bytes()
	if got := ojson.GetBytes(out, "model").String(); got != "gemini-decision-1" {
		t.Fatalf("model = %q, want gemini-decision-1", got)
	}
	if got := ojson.GetBytes(out, "questions.is_damaged.type").String(); got != "noul" {
		t.Fatalf("question type = %q, want noul", got)
	}
	for _, forbidden := range []string{"contents", "safetySettings", "tools", "generationConfig"} {
		if ojson.GetBytes(out, forbidden).Exists() {
			t.Fatalf("decisions body must not contain %q: %s", forbidden, out)
		}
	}
}

func TestPrepareGeminiDecisionsDocValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		baseModel string
		payload   string
	}{
		{name: "empty model", baseModel: "", payload: `{"input":"hi","questions":{"q":{"type":"noul"}}}`},
		{name: "empty payload", baseModel: "gemini-decision-1", payload: ""},
		{name: "array payload", baseModel: "gemini-decision-1", payload: `[]`},
		{name: "invalid json", baseModel: "gemini-decision-1", payload: `{`},
		{name: "missing questions", baseModel: "gemini-decision-1", payload: `{"input":"hi"}`},
		{name: "empty questions", baseModel: "gemini-decision-1", payload: `{"input":"hi","questions":{}}`},
		{name: "questions array", baseModel: "gemini-decision-1", payload: `{"input":"hi","questions":[]}`},
		{name: "missing input", baseModel: "gemini-decision-1", payload: `{"questions":{"q":{"type":"noul"}}}`},
		{name: "null input", baseModel: "gemini-decision-1", payload: `{"input":null,"questions":{"q":{"type":"noul"}}}`},
		{name: "stream true", baseModel: "gemini-decision-1", payload: `{"input":"hi","questions":{"q":{"type":"noul"}},"stream":true}`},
		{name: "stream non-bool", baseModel: "gemini-decision-1", payload: `{"input":"hi","questions":{"q":{"type":"noul"}},"stream":"false"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := PrepareGeminiDecisionsDoc([]byte(tt.payload), tt.baseModel); err == nil {
				t.Fatalf("PrepareGeminiDecisionsDoc(%s) error = nil, want error", tt.name)
			}
		})
	}
}

func TestParseGeminiDecisionsUsage(t *testing.T) {
	body := []byte(`{"answers":{"q":{"type":"noul","noul":0.95,"confidence":0.95}},"usage":{"total_input_tokens":250,"input_tokens_by_modality":[{"modality":"text","tokens":250}],"total_output_tokens":0,"total_tokens":250}}`)
	detail := ParseGeminiDecisionsUsage(body)
	if detail.InputTokens != 250 {
		t.Fatalf("InputTokens = %d, want 250", detail.InputTokens)
	}
	if detail.OutputTokens != 0 {
		t.Fatalf("OutputTokens = %d, want 0", detail.OutputTokens)
	}
	if detail.TotalTokens != 250 {
		t.Fatalf("TotalTokens = %d, want 250", detail.TotalTokens)
	}
}
