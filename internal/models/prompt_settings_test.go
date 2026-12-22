package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPromptSettings_ReasoningEffortJSON(t *testing.T) {
	body, err := json.Marshal(PromptSettings{})
	require.NoError(t, err)
	assert.Contains(t, string(body), `"reasoning_effort":""`)

	var omitted, cleared UpdatePromptSettingsRequest
	require.NoError(t, json.Unmarshal([]byte(`{}`), &omitted))
	assert.Nil(t, omitted.ReasoningEffort)

	require.NoError(t, json.Unmarshal([]byte(`{"reasoning_effort": ""}`), &cleared))
	require.NotNil(t, cleared.ReasoningEffort)
	assert.Empty(t, *cleared.ReasoningEffort)
}
