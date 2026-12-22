package schedule

import (
	"content-maestro/internal/models"
	"content-maestro/internal/store"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewGenerateRequest_JSON(t *testing.T) {
	collect := &store.CollectSettings{
		MaxRepos: 5, Resource: "github", Since: "daily", SpokenLanguageCode: "en", Period: "past_24_hours", Language: "All",
	}
	prompt := models.PromptSettings{
		UseDirectURL: true, LlmProvider: "openrouter", Temperature: 0.1, Content: "prompt", Model: "some/model", LlmOutputLanguage: "en,uk",
	}

	body, err := json.Marshal(newGenerateRequest(collect, &prompt))
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"max_repos": 5, "resource": "github", "since": "daily", "spoken_language_code": "en",
		"period": "past_24_hours", "language": "All", "use_direct_url": true,
		"llm_provider": "openrouter", "llm_output_language": "en,uk",
		"llm_config": {
			"model": "some/model", "temperature": 0.1,
			"messages": [{"role": "system", "content": "prompt"}]
		}
	}`, string(body), "an empty effort must be omitted")

	prompt.ReasoningEffort = "low"
	body, err = json.Marshal(newGenerateRequest(collect, &prompt))
	require.NoError(t, err)
	var sent struct {
		LlmConfig map[string]any `json:"llm_config"`
	}
	require.NoError(t, json.Unmarshal(body, &sent))
	assert.Equal(t, "low", sent.LlmConfig["reasoning_effort"])
}

func TestGetContentAlchemistTimeout(t *testing.T) {
	originalTimeout := os.Getenv("CONTENT_ALCHEMIST_TIMEOUT")
	defer func() {
		if originalTimeout == "" {
			os.Unsetenv("CONTENT_ALCHEMIST_TIMEOUT")
		} else {
			os.Setenv("CONTENT_ALCHEMIST_TIMEOUT", originalTimeout)
		}
	}()

	tests := []struct {
		name           string
		envValue       string
		expectedResult time.Duration
	}{
		{
			name:           "Default timeout when env var is empty",
			envValue:       "",
			expectedResult: 5 * time.Minute,
		},
		{
			name:           "Custom timeout from env var",
			envValue:       "120",
			expectedResult: 120 * time.Second,
		},
		{
			name:           "Invalid env var value falls back to default",
			envValue:       "invalid",
			expectedResult: 5 * time.Minute,
		},
		{
			name:           "Zero timeout from env var",
			envValue:       "0",
			expectedResult: 0 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envValue == "" {
				os.Unsetenv("CONTENT_ALCHEMIST_TIMEOUT")
			} else {
				os.Setenv("CONTENT_ALCHEMIST_TIMEOUT", tt.envValue)
			}

			result := getContentAlchemistTimeout()
			if result != tt.expectedResult {
				t.Errorf("getContentAlchemistTimeout() = %v, want %v", result, tt.expectedResult)
			}
		})
	}
}
