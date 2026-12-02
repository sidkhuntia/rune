package config

import "testing"

func TestFromEnvAndAPIKeyPrecedence(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	if FromEnv() != nil {
		t.Fatal("expected nil config with no env keys")
	}

	t.Setenv("OPENROUTER_API_KEY", "or-key")
	c := FromEnv()
	if c == nil || c.Provider != ProviderOpenRouter || c.Model != DefaultModels[ProviderOpenRouter] || !c.StagedOnly {
		t.Fatalf("unexpected config: %+v", c)
	}
	if key, err := c.GetAPIKey(); err != nil || key != "or-key" || !c.HasAPIKey() {
		t.Fatalf("GetAPIKey = %q, %v", key, err)
	}

	t.Setenv("OPENROUTER_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "g-key")
	if c := FromEnv(); c == nil || c.Provider != ProviderGemini {
		t.Fatalf("expected gemini fallback, got %+v", c)
	}
}

func TestOpenAIProvider(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	c := &Config{Provider: ProviderOpenAI}
	if c.ResolvedBaseURL() != DefaultOpenAIBaseURL {
		t.Errorf("default base = %q", c.ResolvedBaseURL())
	}
	t.Setenv("OPENAI_BASE_URL", "http://localhost:11434/v1")
	if !c.KeyOptional() || !c.HasAPIKey() {
		t.Error("a local endpoint should not need a key")
	}
	c.BaseURL = "https://api.groq.com/openai/v1"
	if c.ResolvedBaseURL() != c.BaseURL || c.KeyOptional() {
		t.Error("saved base URL should win and remote needs a key")
	}
	m, err := c.ResolveModel("some-model:7b")
	if err != nil || m.ID != "some-model:7b" || m.Provider != ProviderOpenAI {
		t.Errorf("model = %+v, %v", m, err)
	}
	if got := (&Config{Provider: ProviderOpenRouter}).GetEnvVarName(); got != "OPENROUTER_API_KEY" {
		t.Errorf("env var %q", got)
	}
	or := &Config{Provider: ProviderOpenRouter}
	if m, err := or.ResolveModel("anthropic/claude-sonnet-4"); err != nil || m.ID != "anthropic/claude-sonnet-4" {
		t.Errorf("openrouter slug: %+v, %v", m, err)
	}
}
