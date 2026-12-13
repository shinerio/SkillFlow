package main

import (
	"testing"

	backupdomain "github.com/shinerio/skillflow/core/backup/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterProvidersIncludesOnlyGitProvider(t *testing.T) {
	registerProviders()

	provider, ok := cloudProvider(backupdomain.GitProviderName)
	require.True(t, ok)
	require.NotNil(t, provider)
	assert.Equal(t, backupdomain.GitProviderName, provider.Name())

	registered := allCloudProviders()
	require.Len(t, registered, 1)
	assert.Equal(t, backupdomain.GitProviderName, registered[0].Name())
}
