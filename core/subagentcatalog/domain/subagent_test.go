package domain

import (
	"testing"
)

func TestParseFrontmatterExtractsAgentFields(t *testing.T) {
	content := "---\nname: Backend Architect\ndescription: Senior backend architect specializing in scalable system design\ncolor: blue\nemoji: 🏗️\nvibe: Designs the systems that hold everything up.\n---\n\n# Backend Architect Agent Personality\n"
	fm, ok := ParseFrontmatter(content)
	if !ok {
		t.Fatal("expected frontmatter to parse")
	}
	if fm.Name != "Backend Architect" {
		t.Fatalf("unexpected name: %q", fm.Name)
	}
	if fm.Description != "Senior backend architect specializing in scalable system design" {
		t.Fatalf("unexpected description: %q", fm.Description)
	}
	if fm.Color != "blue" || fm.Emoji != "🏗️" {
		t.Fatalf("unexpected extra fields: %+v", fm)
	}
}

func TestParseFrontmatterRejectsContentWithoutBlock(t *testing.T) {
	if _, ok := ParseFrontmatter("# Just a heading\n\nNo frontmatter here."); ok {
		t.Fatal("expected no frontmatter")
	}
	if _, ok := ParseFrontmatter("---\nname: unclosed\n"); ok {
		t.Fatal("expected unclosed block to be rejected")
	}
}

func TestIsAgentMarkdownRequiresNameAndDescription(t *testing.T) {
	valid := "---\nname: Frontend Developer\ndescription: Builds accessible interfaces.\n---\nbody\n"
	if !IsAgentMarkdown(valid) {
		t.Fatal("expected valid agent markdown")
	}
	missingDescription := "---\nname: Frontend Developer\n---\nbody\n"
	if IsAgentMarkdown(missingDescription) {
		t.Fatal("expected missing description to be rejected")
	}
	if IsAgentMarkdown("# No frontmatter") {
		t.Fatal("expected plain markdown to be rejected")
	}
}

func TestSlugFromFileBase(t *testing.T) {
	if got := SlugFromFileBase("engineering-backend-architect.md"); got != "engineering-backend-architect" {
		t.Fatalf("unexpected slug: %q", got)
	}
	if got := SlugFromFileBase("Agent.MD"); got != "Agent" {
		t.Fatalf("unexpected slug: %q", got)
	}
	if got := SlugFromFileBase("no-extension"); got != "no-extension" {
		t.Fatalf("unexpected slug: %q", got)
	}
}

func TestNormalizeSubagentName(t *testing.T) {
	if got, err := NormalizeSubagentName("  backend-architect "); err != nil || got != "backend-architect" {
		t.Fatalf("unexpected result: %q, %v", got, err)
	}
	if _, err := NormalizeSubagentName(""); err != ErrInvalidName {
		t.Fatalf("expected ErrInvalidName, got %v", err)
	}
	if _, err := NormalizeSubagentName("a/b"); err != ErrInvalidName {
		t.Fatalf("expected ErrInvalidName for separator, got %v", err)
	}
	if _, err := NormalizeSubagentName("CON"); err != ErrInvalidName {
		t.Fatalf("expected ErrInvalidName for reserved name, got %v", err)
	}
}

func TestNormalizeCategoryNameDefaults(t *testing.T) {
	if got, err := NormalizeCategoryName(""); err != nil || got != DefaultCategoryName {
		t.Fatalf("unexpected default: %q, %v", got, err)
	}
	if got, err := NormalizeCategoryName(" default "); err != nil || got != DefaultCategoryName {
		t.Fatalf("expected case-insensitive default, got %q, %v", got, err)
	}
	if got, err := NormalizeCategoryName("engineering"); err != nil || got != "engineering" {
		t.Fatalf("unexpected category: %q, %v", got, err)
	}
}
