package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/config"
	personaapp "github.com/shinerio/skillflow/core/personacatalog/app"
	personadomain "github.com/shinerio/skillflow/core/personacatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAppVaultAndPersonaLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	app := NewApp()
	app.config = config.NewService(dataDir)

	st := app.GetVaultStatus()
	assert.False(t, st.Initialized)
	assert.False(t, st.Unlocked)

	st, err := app.InitializeVault("super-secret-pass")
	require.NoError(t, err)
	assert.True(t, st.Initialized)
	assert.True(t, st.Unlocked)

	botDir := filepath.Join(t.TempDir(), "orca-bot")
	require.NoError(t, os.MkdirAll(filepath.Join(botDir, ".orca"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(botDir, "bot.json"), []byte(`{"id":"1","name":"Reviewer","agent":"pi"}`), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(botDir, "SOUL.md"), []byte("# Reviewer Soul"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(botDir, ".orca", "bot-tools.json"), []byte(`{"servers":[{"name":"test"}]}`), 0600))

	res, err := app.AdoptPersona(personaapp.AdoptPersonaCommand{
		Platform:  personadomain.PlatformOrca,
		LocalPath: botDir,
	})
	require.NoError(t, err)
	assert.Equal(t, "Reviewer", res.Persona.Name)
	assert.Equal(t, personadomain.SyncStatusSynced, res.Persona.SyncStatus)

	// Lock vault -> reading encrypted bot-tools.json must fail until unlocked.
	st = app.LockVault()
	assert.False(t, st.Unlocked)
	_, err = app.ReadPersonaFile(res.Persona.ID, ".orca/bot-tools.json")
	assert.Error(t, err)

	// Unlock -> reading succeeds again.
	st, err = app.UnlockVault("super-secret-pass")
	require.NoError(t, err)
	assert.True(t, st.Unlocked)
	content, err := app.ReadPersonaFile(res.Persona.ID, ".orca/bot-tools.json")
	require.NoError(t, err)
	assert.Contains(t, content, `"test"`)

	// Local bot update -> collectPersonasForBackup mirrors it automatically.
	require.NoError(t, os.WriteFile(filepath.Join(botDir, "SOUL.md"), []byte("# Updated Reviewer Soul"), 0644))
	app.collectPersonasForBackup()
	mirrorSoul, err := os.ReadFile(filepath.Join(dataDir, "personas", res.Persona.ID, "files", "SOUL.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Updated Reviewer Soul", string(mirrorSoul))
}
