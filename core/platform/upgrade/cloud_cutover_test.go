package upgrade_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/shinerio/skillflow/core/platform/upgrade"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunPrunesRemovedObjectStorageCloudProviders(t *testing.T) {
	dataDir := t.TempDir()

	shared := `{
  "defaultCategory": "Default",
  "logLevel": "info",
  "cloud": {
    "provider": "aliyun",
    "enabled": true,
    "bucketName": "legacy-bucket",
    "remotePath": "skillflow/"
  },
  "cloudProfiles": {
    "aliyun": {
      "bucketName": "legacy-bucket",
      "remotePath": "skillflow/",
      "credentials": {
        "endpoint": "oss-cn-hangzhou.aliyuncs.com"
      }
    },
    "git": {
      "remotePath": "skillflow/",
      "credentials": {
        "repo_url": "https://github.com/example/backup.git",
        "branch": "main"
      }
    }
  }
}`
	local := `{
  "repoCacheDir": "/tmp/repos",
  "cloudCredentialsByProvider": {
    "aliyun": {
      "access_key_id": "ak",
      "access_key_secret": "sk"
    },
    "git": {
      "token": "ghp_valid"
    }
  }
}`
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(shared), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "config_local.json"), []byte(local), 0o644))

	require.NoError(t, upgrade.Run(dataDir))

	var gotShared map[string]any
	rawShared, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawShared, &gotShared))

	cloud := gotShared["cloud"].(map[string]any)
	assert.Equal(t, "git", cloud["provider"])
	assert.Equal(t, false, cloud["enabled"])
	_, hasBucket := cloud["bucketName"]
	assert.False(t, hasBucket)

	profiles := gotShared["cloudProfiles"].(map[string]any)
	assert.Len(t, profiles, 1)
	assert.Contains(t, profiles, "git")
	assert.NotContains(t, profiles, "aliyun")

	var gotLocal map[string]any
	rawLocal, err := os.ReadFile(filepath.Join(dataDir, "config_local.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawLocal, &gotLocal))

	creds := gotLocal["cloudCredentialsByProvider"].(map[string]any)
	assert.Len(t, creds, 1)
	assert.Contains(t, creds, "git")
	assert.NotContains(t, creds, "aliyun")
}

func TestRunClearsRemovedCloudProviderWithoutGitProfile(t *testing.T) {
	dataDir := t.TempDir()

	shared := `{
  "cloud": {
    "provider": "aws",
    "enabled": true,
    "bucketName": "my-s3-bucket"
  },
  "cloudProfiles": {
    "aws": {
      "bucketName": "my-s3-bucket"
    }
  }
}`
	local := `{
  "repoCacheDir": "/tmp/repos",
  "cloudCredentialsByProvider": {
    "aws": {
      "access_key_id": "ak"
    }
  }
}`
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(shared), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dataDir, "config_local.json"), []byte(local), 0o644))

	require.NoError(t, upgrade.Run(dataDir))

	var gotShared map[string]any
	rawShared, err := os.ReadFile(filepath.Join(dataDir, "config.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawShared, &gotShared))

	cloud := gotShared["cloud"].(map[string]any)
	assert.Equal(t, "", cloud["provider"])
	assert.Equal(t, false, cloud["enabled"])
	_, hasProfiles := gotShared["cloudProfiles"]
	assert.False(t, hasProfiles)

	var gotLocal map[string]any
	rawLocal, err := os.ReadFile(filepath.Join(dataDir, "config_local.json"))
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(rawLocal, &gotLocal))
	_, hasCreds := gotLocal["cloudCredentialsByProvider"]
	assert.False(t, hasCreds)
}
