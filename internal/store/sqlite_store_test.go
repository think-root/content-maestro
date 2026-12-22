package store

import (
	"content-maestro/internal/models"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestStore(t *testing.T) *SQLiteStore {
	store, err := NewSQLiteStore(":memory:")
	require.NoError(t, err)
	return store
}

func TestNewSQLiteStore(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	assert.NotNil(t, store)
	assert.NotNil(t, store.db)
}

func TestNewSQLiteStore_InvalidPath(t *testing.T) {
	_, err := NewSQLiteStore("/nonexistent/path/that/should/fail/db.sqlite")
	assert.Error(t, err)
}

func TestSQLiteStore_Close(t *testing.T) {
	store := setupTestStore(t)
	err := store.Close()
	assert.NoError(t, err)
}

func TestSQLiteStore_GetCronSetting(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	setting, err := store.GetCronSetting("collect")
	require.NoError(t, err)
	assert.NotNil(t, setting)
	assert.Equal(t, "collect", setting.Name)
	assert.Equal(t, "13 13 * * 6", setting.Schedule)
	assert.False(t, setting.IsActive)
}

func TestSQLiteStore_GetCronSetting_NotFound(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	setting, err := store.GetCronSetting("nonexistent")
	assert.NoError(t, err)
	assert.Nil(t, setting)
}

func TestSQLiteStore_GetAllCronSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	settings, err := store.GetAllCronSettings()
	require.NoError(t, err)
	assert.Len(t, settings, 2)

	assert.Equal(t, "collect", settings[0].Name)
	assert.Equal(t, "message", settings[1].Name)
}

func TestSQLiteStore_UpdateCronSetting(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	updated, err := store.UpdateCronSetting("collect", "0 0 * * *", false)
	require.NoError(t, err)
	assert.Equal(t, "collect", updated.Name)
	assert.Equal(t, "0 0 * * *", updated.Schedule)
	assert.False(t, updated.IsActive)

	setting, err := store.GetCronSetting("collect")
	require.NoError(t, err)
	assert.Equal(t, "0 0 * * *", setting.Schedule)
	assert.False(t, setting.IsActive)
}

func TestSQLiteStore_UpdateCronSetting_NewSetting(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	created, err := store.UpdateCronSetting("new_cron", "30 8 * * 1-5", true)
	require.NoError(t, err)
	assert.Equal(t, "new_cron", created.Name)
	assert.Equal(t, "30 8 * * 1-5", created.Schedule)
	assert.True(t, created.IsActive)

	setting, err := store.GetCronSetting("new_cron")
	require.NoError(t, err)
	assert.NotNil(t, setting)
}

func TestSQLiteStore_InitializeDefaultSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	_, err := store.db.Exec("DELETE FROM cron_settings")
	require.NoError(t, err)

	err = store.InitializeDefaultSettings()
	require.NoError(t, err)

	settings, err := store.GetAllCronSettings()
	require.NoError(t, err)
	assert.Len(t, settings, 2)

	collectSettings, err := store.GetCollectSettings()
	require.NoError(t, err)
	assert.NotNil(t, collectSettings)
}

func TestSQLiteStore_LogCronExecution(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	err := store.LogCronExecution("test_job", 1, "Test output")
	require.NoError(t, err)

	history, err := store.GetCronHistory("test_job", nil, 0, 10, "desc", nil, nil)
	require.NoError(t, err)
	assert.Len(t, history, 1)
	assert.Equal(t, "test_job", history[0].Name)
	assert.Equal(t, 1, history[0].Success)
	assert.Equal(t, "Test output", history[0].Output)
}

func TestSQLiteStore_LogCronExecutionDetails(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	details := &models.MessageRunDetails{
		URL:    "https://github.com/resemble-ai/chatterbox",
		Sent:   []string{"bluesky"},
		Failed: []string{"threads"},
		Manual: true,
	}

	require.NoError(t, store.LogCronExecutionDetails("message", 2, "Manual retry: partial", details))
	// A run logged without details must read back without them, which is also how
	// every row written before the column existed behaves.
	require.NoError(t, store.LogCronExecution("message", 1, "Scheduled run"))

	history, err := store.GetCronHistory("message", nil, 0, 10, "asc", nil, nil)
	require.NoError(t, err)
	require.Len(t, history, 2)

	require.NotNil(t, history[0].Details)
	assert.Equal(t, *details, *history[0].Details)
	assert.Nil(t, history[1].Details)
}

func TestSQLiteStore_LogCronExecution_EmptyName(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	err := store.LogCronExecution("", 1, "output")
	assert.Error(t, err)
}

func TestSQLiteStore_LogCronExecution_TruncateOutput(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	longOutput := make([]byte, 15000)
	for i := range longOutput {
		longOutput[i] = 'a'
	}

	err := store.LogCronExecution("truncate_test", 1, string(longOutput))
	require.NoError(t, err)

	history, err := store.GetCronHistory("truncate_test", nil, 0, 10, "desc", nil, nil)
	require.NoError(t, err)

	truncationMarker := "... [truncated due to length]"
	expectedLength := 10000 - 50 + len(truncationMarker)

	assert.Equal(t, expectedLength, len(history[0].Output),
		"truncaled output should be exactly %d bytes (9950 content + %d marker)", expectedLength, len(truncationMarker))
	assert.True(t, len(history[0].Output) > 0 && history[0].Output[len(history[0].Output)-len(truncationMarker):] == truncationMarker,
		"truncated output should end with truncation marker: %q", truncationMarker)
}

func TestSQLiteStore_GetCronHistoryCount(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	store.LogCronExecution("count_test", 1, "success")
	store.LogCronExecution("count_test", 0, "failure")
	store.LogCronExecution("other_job", 1, "output")

	count, err := store.GetCronHistoryCount("count_test", nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	statusSuccess := 1
	count, err = store.GetCronHistoryCount("count_test", &statusSuccess, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	count, err = store.GetCronHistoryCount("", nil, nil, nil)
	require.NoError(t, err)
	assert.Equal(t, 3, count)
}

func TestSQLiteStore_GetCronHistory_Pagination(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	for i := 0; i < 5; i++ {
		store.LogCronExecution("pagination_test", 1, "output")
		time.Sleep(10 * time.Millisecond)
	}

	history, err := store.GetCronHistory("pagination_test", nil, 0, 2, "desc", nil, nil)
	require.NoError(t, err)
	assert.Len(t, history, 2)

	history, err = store.GetCronHistory("pagination_test", nil, 2, 2, "desc", nil, nil)
	require.NoError(t, err)
	assert.Len(t, history, 2)

	history, err = store.GetCronHistory("pagination_test", nil, 4, 2, "desc", nil, nil)
	require.NoError(t, err)
	assert.Len(t, history, 1)
}

func TestSQLiteStore_GetCronHistory_SortOrder(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	store.db.Exec("DELETE FROM cron_history")

	store.LogCronExecution("sort_test", 1, "first")
	time.Sleep(50 * time.Millisecond)
	store.LogCronExecution("sort_test", 1, "second")

	historyDesc, err := store.GetCronHistory("sort_test", nil, 0, 10, "desc", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "second", historyDesc[0].Output)

	historyAsc, err := store.GetCronHistory("sort_test", nil, 0, 10, "asc", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, "first", historyAsc[0].Output)
}

func TestSQLiteStore_GetCronHistory_DateFilter(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	store.db.Exec("DELETE FROM cron_history")

	store.LogCronExecution("date_test", 1, "output")

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	tomorrow := now.AddDate(0, 0, 1)

	history, err := store.GetCronHistory("date_test", nil, 0, 10, "desc", &yesterday, &tomorrow)
	require.NoError(t, err)
	assert.Len(t, history, 1)

	pastStart := now.AddDate(0, 0, -10)
	pastEnd := now.AddDate(0, 0, -5)
	history, err = store.GetCronHistory("date_test", nil, 0, 10, "desc", &pastStart, &pastEnd)
	require.NoError(t, err)
	assert.Len(t, history, 0)
}

func TestSQLiteStore_GetCollectSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	settings, err := store.GetCollectSettings()
	require.NoError(t, err)
	assert.NotNil(t, settings)
	assert.Equal(t, 5, settings.MaxRepos)
	assert.Equal(t, "github", settings.Resource)
	assert.Equal(t, "daily", settings.Since)
	assert.Equal(t, "en", settings.SpokenLanguageCode)
	assert.Equal(t, "past_24_hours", settings.Period)
	assert.Equal(t, "All", settings.Language)
}

func TestSQLiteStore_UpdateCollectSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	newSettings := &CollectSettings{
		MaxRepos:           10,
		Resource:           "ossinsight",
		Since:              "weekly",
		SpokenLanguageCode: "uk",
		Period:             "past_month",
		Language:           "Python",
	}

	err := store.UpdateCollectSettings(newSettings)
	require.NoError(t, err)

	settings, err := store.GetCollectSettings()
	require.NoError(t, err)
	assert.Equal(t, 10, settings.MaxRepos)
	assert.Equal(t, "ossinsight", settings.Resource)
	assert.Equal(t, "weekly", settings.Since)
	assert.Equal(t, "uk", settings.SpokenLanguageCode)
	assert.Equal(t, "past_month", settings.Period)
	assert.Equal(t, "Python", settings.Language)
}

func TestSQLiteStore_GetPromptSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	settings, err := store.GetPromptSettings()
	require.NoError(t, err)
	assert.NotNil(t, settings)
	assert.True(t, settings.UseDirectURL)
	assert.Equal(t, "openrouter", settings.LlmProvider)
	assert.Equal(t, 0.2, settings.Temperature)
	assert.Equal(t, "openai/gpt-4o-mini-search-preview", settings.Model)
	assert.Equal(t, "en,uk", settings.LlmOutputLanguage)
	assert.Empty(t, settings.ReasoningEffort)
}

func TestSQLiteStore_UpdatePromptSettings(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	newProvider := "anthropic"
	newTemp := 0.5
	updateReq := &models.UpdatePromptSettingsRequest{
		LlmProvider: &newProvider,
		Temperature: &newTemp,
	}

	err := store.UpdatePromptSettings(updateReq)
	require.NoError(t, err)

	settings, err := store.GetPromptSettings()
	require.NoError(t, err)
	assert.Equal(t, "anthropic", settings.LlmProvider)
	assert.Equal(t, 0.5, settings.Temperature)
	assert.True(t, settings.UseDirectURL)
}

func TestSQLiteStore_UpdatePromptSettings_ReasoningEffort(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	effort := "low"
	require.NoError(t, store.UpdatePromptSettings(&models.UpdatePromptSettingsRequest{ReasoningEffort: &effort}))

	// A partial update of another field must not touch the effort
	temperature := 0.7
	require.NoError(t, store.UpdatePromptSettings(&models.UpdatePromptSettingsRequest{Temperature: &temperature}))

	settings, err := store.GetPromptSettings()
	require.NoError(t, err)
	assert.Equal(t, "low", settings.ReasoningEffort)
	assert.Equal(t, 0.7, settings.Temperature)

	providerDefault := ""
	require.NoError(t, store.UpdatePromptSettings(&models.UpdatePromptSettingsRequest{ReasoningEffort: &providerDefault}))

	settings, err = store.GetPromptSettings()
	require.NoError(t, err)
	assert.Empty(t, settings.ReasoningEffort)
}

func TestNewSQLiteStore_AddsReasoningEffortToExistingPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")

	db, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	_, err = db.Exec(`
		CREATE TABLE prompt (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			use_direct_url INTEGER NOT NULL DEFAULT 1,
			llm_provider TEXT NOT NULL DEFAULT 'openrouter',
			temperature REAL NOT NULL DEFAULT 0.2,
			content TEXT NOT NULL,
			model TEXT NOT NULL DEFAULT 'openai/gpt-4o-mini-search-preview',
			llm_output_language TEXT NOT NULL DEFAULT 'en,uk',
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		INSERT INTO prompt (use_direct_url, temperature, content, model) VALUES (0, 0.1, 'custom prompt', 'custom/model')`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	store, err := NewSQLiteStore(path)
	require.NoError(t, err)

	settings, err := store.GetPromptSettings()
	require.NoError(t, err)
	assert.Empty(t, settings.ReasoningEffort)
	assert.Equal(t, "custom prompt", settings.Content)
	assert.Equal(t, "custom/model", settings.Model)
	assert.Equal(t, 0.1, settings.Temperature)
	assert.False(t, settings.UseDirectURL)

	effort := "high"
	require.NoError(t, store.UpdatePromptSettings(&models.UpdatePromptSettingsRequest{ReasoningEffort: &effort}))
	require.NoError(t, store.Close())

	// Reopening must not run the migration again or lose the saved value
	store, err = NewSQLiteStore(path)
	require.NoError(t, err)
	defer store.Close()

	settings, err = store.GetPromptSettings()
	require.NoError(t, err)
	assert.Equal(t, "high", settings.ReasoningEffort)
}

func TestSQLiteStore_HasMigrationFlag(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	hasMigration, err := store.HasMigrationFlag()
	require.NoError(t, err)
	assert.False(t, hasMigration)
}

func TestSQLiteStore_SetMigrationFlag(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	err := store.SetMigrationFlag()
	require.NoError(t, err)

	hasMigration, err := store.HasMigrationFlag()
	require.NoError(t, err)
	assert.True(t, hasMigration)
}

func TestSQLiteStore_InterfaceImplementation(t *testing.T) {
	store := setupTestStore(t)
	defer store.Close()

	var _ StoreInterface = store
}
