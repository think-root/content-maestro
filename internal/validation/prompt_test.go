package validation

import (
	"content-maestro/internal/models"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidatePromptSettings_ReasoningEffort(t *testing.T) {
	assert.NoError(t, ValidatePromptSettings(&models.UpdatePromptSettingsRequest{}))

	for _, effort := range []string{"", "minimal", "low", "medium", "high", "xhigh"} {
		assert.NoError(t, ValidatePromptSettings(&models.UpdatePromptSettingsRequest{ReasoningEffort: &effort}), "effort %q", effort)
	}

	for _, effort := range []string{"none", "ultra", "HIGH", " low"} {
		assert.Error(t, ValidatePromptSettings(&models.UpdatePromptSettingsRequest{ReasoningEffort: &effort}), "effort %q", effort)
	}
}
