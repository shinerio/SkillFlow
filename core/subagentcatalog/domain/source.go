package domain

// Builtin agent source language identifiers. The empty string means "auto",
// i.e. follow the active UI language.
const (
	BuiltinAgentSourceLangAuto = ""
	BuiltinAgentSourceLangEN   = "en"
	BuiltinAgentSourceLangZH   = "zh"
)

// BuiltinAgentRepo describes one built-in agent collection repository that
// ships hundreds of ready-to-use AI agent persona markdown files organized
// by department.
type BuiltinAgentRepo struct {
	Lang   string // BuiltinAgentSourceLangEN | BuiltinAgentSourceLangZH
	URL    string
	Name   string
	Source string // provenance identifier recorded on imported cards
}

// builtinRepos is the fixed list of built-in agent collection repositories.
// English is the historical default and stays first so BuiltinRepoByLang
// falls back to it for unknown languages.
var builtinRepos = []BuiltinAgentRepo{
	{
		Lang:   BuiltinAgentSourceLangEN,
		URL:    "https://github.com/msitarzewski/agency-agents.git",
		Name:   "agency-agents",
		Source: "github.com/msitarzewski/agency-agents",
	},
	{
		Lang:   BuiltinAgentSourceLangZH,
		URL:    "https://github.com/jnMetaCode/agency-agents-zh.git",
		Name:   "agency-agents-zh",
		Source: "github.com/jnMetaCode/agency-agents-zh",
	},
}

// BuiltinRepoByLang returns the built-in repo for the given language.
// Unknown or empty lang falls back to English.
func BuiltinRepoByLang(lang string) BuiltinAgentRepo {
	for _, repo := range builtinRepos {
		if repo.Lang == lang {
			return repo
		}
	}
	return builtinRepos[0]
}

// BuiltinRepos returns all built-in agent repositories.
func BuiltinRepos() []BuiltinAgentRepo {
	return append([]BuiltinAgentRepo(nil), builtinRepos...)
}

// ResolveBuiltinSourceLang resolves the effective built-in source language.
// When configLang is empty (auto), uiLang is used. Unknown values fall back
// to English.
func ResolveBuiltinSourceLang(configLang, uiLang string) string {
	if configLang == BuiltinAgentSourceLangEN || configLang == BuiltinAgentSourceLangZH {
		return configLang
	}
	if uiLang == BuiltinAgentSourceLangEN || uiLang == BuiltinAgentSourceLangZH {
		return uiLang
	}
	return BuiltinAgentSourceLangEN
}

// AgentFileCandidate is an agent markdown file discovered inside a source
// directory, ready to be imported as a subagent card. Name is the slug
// derived from the file base name and Category is the first path segment
// under the scan root (Default for files at the root).
type AgentFileCandidate struct {
	Name     string
	Category string
	Path     string
	Content  string
}
