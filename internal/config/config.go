package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sidkhuntia/rune/internal/models"
	"github.com/zalando/go-keyring"
)

// Config represents the application configuration
type Config struct {
	Provider       string `json:"provider"` // "gemini", "openrouter" or "openai"
	Model          string `json:"model"`
	BaseURL        string `json:"base_url,omitempty"`        // OpenAI-format API base, for provider "openai"
	StagedOnly     bool   `json:"staged_only"`               // true for staged only, false for all changes
	AutoStageAll   bool   `json:"auto_stage_all"`            // if true, automatically stage all changes when staged_only=false
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"` // configurable timeout, defaults to 60
}

// Provider constants
const (
	ProviderGemini     = "gemini"
	ProviderOpenRouter = "openrouter"
	// ProviderOpenAI is any OpenAI-format API: OpenAI itself, Ollama,
	// LM Studio, Groq, Together, a company gateway, and so on.
	ProviderOpenAI = "openai"

	DefaultOpenAIBaseURL = "https://api.openai.com/v1"

	// File permissions
	configDirPerm  = 0755
	configFilePerm = 0600
)

// Default models for each provider
var DefaultModels = map[string]string{
	ProviderGemini:     "gemini-2.0-flash-exp",
	ProviderOpenRouter: "nvidia/nemotron-3-ultra-550b-a55b:free",
	ProviderOpenAI:     "gpt-4o-mini",
}

// getConfigPath returns the path to the configuration file
func getConfigPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	configDir := filepath.Join(homeDir, ".config", "rune")
	if err := os.MkdirAll(configDir, configDirPerm); err != nil {
		return "", fmt.Errorf("failed to create config directory: %w", err)
	}

	return filepath.Join(configDir, "config.json"), nil
}

// Load loads the configuration from file
func Load() (*Config, error) {
	configPath, err := getConfigPath()
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, nil // Config doesn't exist yet
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	return &config, nil
}

// Save saves the configuration to file
func (c *Config) Save() error {
	configPath, err := getConfigPath()
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(configPath, data, configFilePerm); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// InteractiveSetup guides the user through initial setup
func InteractiveSetup() (*Config, error) {
	reader := bufio.NewReader(os.Stdin)

	// Use UI package for better formatting
	fmt.Printf("\n\033[1m\033[36m🚀 Welcome to Rune!\033[0m\033[0m\n")
	fmt.Printf("\033[2mLet's set up your AI provider for generating commit messages.\033[0m\n\n")

	// Choose provider
	fmt.Println("Choose your AI provider:")
	fmt.Println("1. Google Gemini")
	fmt.Println("2. OpenRouter (Multiple models) - https://openrouter.ai/")
	fmt.Println("3. OpenAI-compatible API (OpenAI, Ollama, LM Studio, Groq, any custom endpoint)")
	fmt.Print("\nEnter your choice (1, 2 or 3): ")

	choice, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read input: %w", err)
	}
	choice = strings.TrimSpace(choice)

	var provider string
	var model string
	var apiKeyPrompt string
	var setupURL string
	var baseURL string

	switch choice {
	case "1":
		provider = ProviderGemini
		model = DefaultModels[ProviderGemini]
		apiKeyPrompt = "Please enter your Google Gemini API key"
		setupURL = "Get your API key at: https://makersuite.google.com/app/apikey"
	case "2":
		provider = ProviderOpenRouter
		model = setupOpenRouterModel(reader)
		apiKeyPrompt = "Please enter your OpenRouter API key"
		setupURL = "Get your API key at: https://openrouter.ai/keys"
	case "3":
		provider = ProviderOpenAI
		baseURL, model = setupOpenAICompatible(reader)
		apiKeyPrompt = "API key (press Enter to skip for a local server)"
		setupURL = "Examples: https://api.openai.com/v1 · http://localhost:11434/v1 (Ollama) · https://api.groq.com/openai/v1"
	default:
		return nil, fmt.Errorf("invalid choice: %s", choice)
	}

	apiKey := ""
	if provider == ProviderOpenAI && IsLocalURL(baseURL) {
		fmt.Printf("\nLocal server detected (%s): no API key needed unless yours asks for one.\n", baseURL)
		fmt.Printf("%s: ", apiKeyPrompt)
	} else {
		fmt.Printf("\n%s\n", setupURL)
		fmt.Printf("%s: ", apiKeyPrompt)
	}
	apiKey, err = reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read API key: %w", err)
	}
	apiKey = strings.TrimSpace(apiKey)

	if apiKey == "" && !(provider == ProviderOpenAI && IsLocalURL(baseURL)) {
		return nil, fmt.Errorf("API key cannot be empty")
	}

	// Ask about commit scope preference (mutually exclusive)
	fmt.Println("\nHow do you want to generate commit messages by default?")
	fmt.Println("1. Only for staged changes (recommended for precise commits)")
	fmt.Println("2. For all tracked changes (stages everything before committing)")
	fmt.Print("Enter your choice (1 or 2): ")
	commitScopeChoice, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("failed to read commit scope preference: %w", err)
	}
	commitScopeChoice = strings.TrimSpace(commitScopeChoice)

	var stagedOnly bool
	var autoStageAll bool

	switch commitScopeChoice {
	case "1":
		stagedOnly = true
		autoStageAll = false
	case "2":
		stagedOnly = false
		autoStageAll = true
		fmt.Println("\n⚠️  All tracked changes will be staged and included in every commit by default.")
	default:
		return nil, fmt.Errorf("invalid choice: %s", commitScopeChoice)
	}

	config := &Config{
		Provider:     provider,
		Model:        model,
		BaseURL:      baseURL,
		StagedOnly:   stagedOnly,
		AutoStageAll: autoStageAll,
	}

	// Store API key securely
	if apiKey != "" {
		if err := config.SetAPIKey(apiKey); err != nil {
			return nil, fmt.Errorf("failed to store API key securely: %w", err)
		}
	}

	if err := config.Save(); err != nil {
		return nil, fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Printf("\n✅ Configuration saved! Using %s with model %s\n\n", provider, model)

	return config, nil
}

// IsConfigured checks if the application is already configured
func IsConfigured() bool {
	config, err := Load()
	if err != nil || config == nil || config.Provider == "" {
		return false
	}

	return config.HasAPIKey()
}

// GetEnvVarName returns the appropriate environment variable name for the provider
func (c *Config) GetEnvVarName() string {
	switch c.Provider {
	case ProviderGemini:
		return "GEMINI_API_KEY"
	case ProviderOpenRouter:
		return "OPENROUTER_API_KEY"
	case ProviderOpenAI:
		return "OPENAI_API_KEY"
	default:
		return ""
	}
}

// IsLocalURL reports whether a base URL points at this machine, where an API
// key is normally not required.
func IsLocalURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "localhost" || h == "127.0.0.1" || h == "::1" || h == "0.0.0.0" || strings.HasSuffix(h, ".localhost")
}

// ResolvedBaseURL is the API base for the openai provider: the saved value,
// then OPENAI_BASE_URL, then OpenAI's own.
func (c *Config) ResolvedBaseURL() string {
	if strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimSpace(c.BaseURL)
	}
	if v := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL")); v != "" {
		return v
	}
	return DefaultOpenAIBaseURL
}

// KeyOptional reports whether the provider can run without an API key.
func (c *Config) KeyOptional() bool {
	return c.Provider == ProviderOpenAI && IsLocalURL(c.ResolvedBaseURL())
}

// FromEnv builds an in-memory config from provider API key environment
// variables, so rune works in CI and scripts without running setup.
// It returns nil when no supported variable is set.
func FromEnv() *Config {
	for _, provider := range []string{ProviderOpenRouter, ProviderOpenAI, ProviderGemini} {
		c := &Config{Provider: provider, Model: DefaultModels[provider], StagedOnly: true}
		if os.Getenv(c.GetEnvVarName()) != "" {
			return c
		}
	}
	// A local OpenAI-format server (Ollama, LM Studio) needs no key.
	if base := os.Getenv("OPENAI_BASE_URL"); IsLocalURL(base) {
		return &Config{Provider: ProviderOpenAI, Model: DefaultModels[ProviderOpenAI], StagedOnly: true}
	}
	return nil
}

// HasAPIKey reports whether an API key is available for the current provider.
func (c *Config) HasAPIKey() bool {
	if c.KeyOptional() {
		return true
	}
	_, err := c.GetAPIKey()
	return err == nil
}

// GetAPIKey returns the API key from the provider's environment variable,
// falling back to secure storage.
func (c *Config) GetAPIKey() (string, error) {
	if envVar := c.GetEnvVarName(); envVar != "" {
		if key := strings.TrimSpace(os.Getenv(envVar)); key != "" {
			return key, nil
		}
	}

	service := "rune-cli"
	user := c.Provider

	apiKey, err := keyring.Get(service, user)
	if err != nil {
		return "", fmt.Errorf("failed to retrieve API key from secure storage: %w", err)
	}

	return apiKey, nil
}

// SetAPIKey stores the API key in secure storage
func (c *Config) SetAPIKey(apiKey string) error {
	service := "rune-cli"
	user := c.Provider

	if err := keyring.Set(service, user, apiKey); err != nil {
		return fmt.Errorf("failed to store API key in secure storage: %w", err)
	}

	return nil
}

// DeleteAPIKey removes the API key from secure storage
func (c *Config) DeleteAPIKey() error {
	service := "rune-cli"
	user := c.Provider

	if err := keyring.Delete(service, user); err != nil {
		return fmt.Errorf("failed to delete API key from secure storage: %w", err)
	}

	return nil
}

// SetEnvVar sets the appropriate environment variable for the current session
func (c *Config) SetEnvVar() error {
	envVar := c.GetEnvVarName()
	if envVar == "" {
		return fmt.Errorf("unknown provider: %s", c.Provider)
	}

	apiKey, err := c.GetAPIKey()
	if err != nil {
		if c.KeyOptional() {
			return nil
		}
		return fmt.Errorf("failed to get API key: %w", err)
	}

	return os.Setenv(envVar, apiKey)
}

// customModel describes a model the registry does not know, which is the
// normal case for OpenAI-format endpoints and OpenRouter's thousands of slugs.
func customModel(provider, id string) *models.ModelInfo {
	return &models.ModelInfo{ID: id, ShortName: id, Name: id, Provider: provider, Company: "custom"}
}

// ResolveModel resolves a model string to full model info and updates config if needed
func (c *Config) ResolveModel(modelInput string) (*models.ModelInfo, error) {
	modelInput = strings.TrimSpace(modelInput)

	// An OpenAI-format endpoint serves whatever models it serves: use the name as given.
	if c.Provider == ProviderOpenAI {
		if modelInput == "" {
			modelInput = c.Model
		}
		if modelInput == "" {
			modelInput = DefaultModels[ProviderOpenAI]
		}
		return customModel(ProviderOpenAI, modelInput), nil
	}

	if modelInput == "" {
		// Use configured model
		if c.Model == "" {
			return models.GetDefaultModel(c.Provider)
		}
		if m, err := models.FindModel(c.Model); err == nil {
			return m, nil
		}
		return customModel(c.Provider, c.Model), nil
	}

	model, err := models.FindModel(modelInput)
	if err != nil {
		// Any OpenRouter slug (vendor/model) works even if it is not in the registry.
		if c.Provider == ProviderOpenRouter && strings.Contains(modelInput, "/") {
			return customModel(ProviderOpenRouter, modelInput), nil
		}
		return nil, fmt.Errorf("%w (run rune --list-models, or use a full vendor/model slug with OpenRouter)", err)
	}
	return model, nil
}

// SetDefaultModel sets the default model in config
func (c *Config) SetDefaultModel(modelInput string) error {
	model, err := c.ResolveModel(modelInput)
	if err != nil {
		return err
	}

	c.Model = model.ID
	c.Provider = model.Provider

	return c.Save()
}

// EnsureAPIKeyForProvider ensures API key exists for the given provider
func (c *Config) EnsureAPIKeyForProvider(provider string) error {
	// Temporarily switch provider to check API key
	originalProvider := c.Provider
	c.Provider = provider

	_, err := c.GetAPIKey()
	if err != nil {
		// API key doesn't exist, prompt user
		fmt.Printf("\n🔑 API key required for %s\n", provider)
		apiKey, err := c.promptForAPIKey(provider)
		if err != nil {
			c.Provider = originalProvider // restore
			return err
		}

		if err := c.SetAPIKey(apiKey); err != nil {
			c.Provider = originalProvider // restore
			return err
		}
	}

	// Don't restore provider - we want to keep the new one
	return nil
}

// promptForAPIKey prompts user to enter API key for a provider
func (c *Config) promptForAPIKey(provider string) (string, error) {
	reader := bufio.NewReader(os.Stdin)

	var setupURL string
	switch provider {
	case ProviderGemini:
		setupURL = "Get your API key at: https://makersuite.google.com/app/apikey"
	case ProviderOpenRouter:
		setupURL = "Get your API key at: https://openrouter.ai/keys"
	case ProviderOpenAI:
		setupURL = "Enter the API key for your OpenAI-compatible endpoint"
	default:
		return "", fmt.Errorf("unknown provider: %s", provider)
	}

	fmt.Printf("%s\n", setupURL)
	fmt.Printf("Please enter your %s API key: ", provider)

	apiKey, err := reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("failed to read API key: %w", err)
	}

	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return "", fmt.Errorf("API key cannot be empty")
	}

	return apiKey, nil
}

// setupOpenRouterModel allows user to select from available OpenRouter models
func setupOpenRouterModel(reader *bufio.Reader) string {
	fmt.Println("\nAvailable OpenRouter models:")

	openRouterModels := models.GetModelsByProvider("openrouter")

	for i, model := range openRouterModels {
		fmt.Printf("%d. %s (%s) - %dk context - %s\n",
			i+1, model.Name, model.Company, model.ContextSize/1000, model.Description)
	}

	fmt.Printf("\nEnter your choice (1-%d): ", len(openRouterModels))
	modelChoice, err := reader.ReadString('\n')
	if err != nil {
		return DefaultModels[ProviderOpenRouter] // fallback to default
	}

	modelChoice = strings.TrimSpace(modelChoice)

	// Parse choice
	if choice := parseInt(modelChoice); choice > 0 && choice <= len(openRouterModels) {
		return openRouterModels[choice-1].ID
	}

	fmt.Printf("Invalid choice, using default: %s\n", DefaultModels[ProviderOpenRouter])
	return DefaultModels[ProviderOpenRouter]
}

// parseInt safely parses an integer string
func parseInt(s string) int {
	if s == "" {
		return 0
	}

	value, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}

	return value
}

// setupOpenAICompatible asks for the endpoint and model of an OpenAI-format API.
func setupOpenAICompatible(reader *bufio.Reader) (baseURL, model string) {
	def := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
	if def == "" {
		def = DefaultOpenAIBaseURL
	}
	fmt.Printf("\nAPI base URL [%s]: ", def)
	in, _ := reader.ReadString('\n')
	baseURL = strings.TrimSpace(in)
	if baseURL == "" {
		baseURL = def
	}

	def = DefaultModels[ProviderOpenAI]
	fmt.Printf("Model name [%s]: ", def)
	in, _ = reader.ReadString('\n')
	model = strings.TrimSpace(in)
	if model == "" {
		model = def
	}
	return baseURL, model
}
