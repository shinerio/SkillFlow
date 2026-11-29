package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shinerio/skillflow/core/memorycatalog/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAntigravityAdapterAddsRuleFrontmatter(t *testing.T) {
	dir := t.TempDir()
	adapter := NewAntigravityAdapter()
	module := &domain.ModuleMemory{Name: "style", Content: "# Style\nAlways use gofmt.\n"}

	require.NoError(t, adapter.PushModuleMemory(module, dir))

	data, err := os.ReadFile(filepath.Join(dir, "sf-style.md"))
	require.NoError(t, err)
	content := string(data)
	assert.True(t, strings.HasPrefix(content, "---\ntrigger: always_on\n"))
	assert.Contains(t, content, "SkillFlow managed module: style")
	assert.Contains(t, content, "Always use gofmt.")
}

func TestAntigravityAdapterPatchesFrontmatterWithoutTrigger(t *testing.T) {
	dir := t.TempDir()
	adapter := NewAntigravityAdapter()
	body := "---\ndescription: my rule\n---\nbody\n"

	require.NoError(t, adapter.PushModuleMemory(&domain.ModuleMemory{Name: "style", Content: body}, dir))

	data, err := os.ReadFile(filepath.Join(dir, "sf-style.md"))
	require.NoError(t, err)
	content := string(data)
	assert.Equal(t, 1, strings.Count(content, "trigger: always_on"))
	assert.Contains(t, content, "description: my rule")
	assert.Contains(t, content, "body")
}

func TestAntigravityAdapterPreservesExistingTrigger(t *testing.T) {
	dir := t.TempDir()
	adapter := NewAntigravityAdapter()
	body := "---\ntrigger: model_decision\ndescription: my rule\n---\nbody\n"

	require.NoError(t, adapter.PushModuleMemory(&domain.ModuleMemory{Name: "style", Content: body}, dir))

	data, err := os.ReadFile(filepath.Join(dir, "sf-style.md"))
	require.NoError(t, err)
	assert.Equal(t, body, string(data))
}

func TestAntigravityAdapterUsesAutoDiscoveredRules(t *testing.T) {
	index := NewAntigravityAdapter().BuildRulesIndex([]*domain.ModuleMemory{{Name: "style"}}, "/tmp/rules")
	assert.Empty(t, index.Entries)
}
