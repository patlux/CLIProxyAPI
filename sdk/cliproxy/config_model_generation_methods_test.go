package cliproxy

import (
	"reflect"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
)

// TestBuildGeminiConfigModelsKeepsNativeGenerationMethods guards the native capability
// metadata when an API-key config supplies an explicit models list: configured entries
// otherwise lose SupportedGenerationMethods and the catalog advertises them as
// generateContent only.
func TestBuildGeminiConfigModelsKeepsNativeGenerationMethods(t *testing.T) {
	models := buildGeminiConfigModels(&config.GeminiKey{Models: []config.GeminiModel{
		{Name: "gemini-decision-1"},
		{Name: "gemini-4-neon"},
	}})
	if len(models) != 2 {
		t.Fatalf("got %d configured models, want 2", len(models))
	}
	for _, info := range models {
		switch info.ID {
		case "gemini-decision-1":
			want := []string{"decisions"}
			if !reflect.DeepEqual(info.SupportedGenerationMethods, want) {
				t.Errorf("%s supportedGenerationMethods = %v, want %v", info.ID, info.SupportedGenerationMethods, want)
			}
			if info.SupportsDecisions {
				t.Errorf("%s SupportsDecisions = true, want false (OpenAI /v1/decisions flag)", info.ID)
			}
		case "gemini-4-neon":
			if len(info.SupportedGenerationMethods) != 0 {
				t.Errorf("%s supportedGenerationMethods = %v, want none so chat entries keep the default surface",
					info.ID, info.SupportedGenerationMethods)
			}
		}
	}
}

func TestNativeModelGenerationMethods(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   []string
		want []string
	}{
		{name: "decisions", in: []string{"decisions"}, want: []string{"decisions"}},
		{name: "chat only", in: []string{"generateContent", "countTokens"}},
		{name: "mixed", in: []string{"generateContent", "decisions"}, want: []string{"decisions"}},
		{name: "empty"},
		{name: "padded", in: []string{"  decisions  "}, want: []string{"decisions"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := registry.NativeModelGenerationMethods(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("registry.NativeModelGenerationMethods(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
