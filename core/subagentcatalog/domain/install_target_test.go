package domain

import "testing"

func TestResolveInstallTargetsUsesConfigDir(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "claude-code", AgentsDir: "/custom/agents", Enabled: true},
		{AgentName: "antigravity", AgentsDir: "/gemini/agents", Enabled: true},
	}
	targets := ResolveInstallTargets(configs, nil)
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	if targets[0].Dir != "/custom/agents" {
		t.Fatalf("expected custom dir, got %q", targets[0].Dir)
	}
}

func TestResolveInstallTargetsFallsBackToDefaultForBuiltin(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "claude-code", AgentsDir: "", Enabled: true},
	}
	targets := ResolveInstallTargets(configs, nil)
	if len(targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(targets))
	}
	if targets[0].Dir == "" {
		t.Fatal("expected fallback to default dir for builtin agent with empty AgentsDir")
	}
}

func TestResolveInstallTargetsSkipsCustomAgentWithoutDir(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "claude-code", AgentsDir: "/agents", Enabled: true},
		{AgentName: "my-custom-agent", AgentsDir: "", Enabled: true},
	}
	targets := ResolveInstallTargets(configs, nil)
	if len(targets) != 1 {
		t.Fatalf("expected 1 target (custom without dir skipped), got %d", len(targets))
	}
	if targets[0].AgentName != "claude-code" {
		t.Fatalf("expected claude-code, got %q", targets[0].AgentName)
	}
}

func TestResolveInstallTargetsSkipsDisabled(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "claude-code", AgentsDir: "/agents", Enabled: true},
		{AgentName: "antigravity", AgentsDir: "/gemini/agents", Enabled: false},
	}
	targets := ResolveInstallTargets(configs, nil)
	if len(targets) != 1 || targets[0].AgentName != "claude-code" {
		t.Fatalf("expected only enabled claude-code, got %+v", targets)
	}
}

func TestResolveInstallTargetsFiltersByAgentNames(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "claude-code", AgentsDir: "/a", Enabled: true},
		{AgentName: "antigravity", AgentsDir: "/b", Enabled: true},
		{AgentName: "opencode", AgentsDir: "/c", Enabled: true},
	}
	targets := ResolveInstallTargets(configs, []string{"antigravity"})
	if len(targets) != 1 || targets[0].AgentName != "antigravity" {
		t.Fatalf("expected only antigravity, got %+v", targets)
	}
}

func TestResolveInstallTargetsIncludesCustomAgentWithDir(t *testing.T) {
	configs := []InstallTargetConfig{
		{AgentName: "my-tool", AgentsDir: "/opt/my-tool/agents", Enabled: true},
	}
	targets := ResolveInstallTargets(configs, nil)
	if len(targets) != 1 || targets[0].AgentName != "my-tool" || targets[0].Dir != "/opt/my-tool/agents" {
		t.Fatalf("expected custom agent target, got %+v", targets)
	}
}
