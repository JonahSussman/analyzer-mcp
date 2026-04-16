package main

import (
	konveyor "github.com/konveyor/analyzer-lsp/output/v1/konveyor"
	"github.com/konveyor/analyzer-lsp/provider"
)

// AnalyzerService defines the interface that the MCP tool handlers use
// to interact with the analysis engine. This decouples tool handlers
// from the concrete service.Analyzer implementation, enabling testing
// with mocks.
type AnalyzerService interface {
	// Analyze runs analysis with the given parameters.
	Analyze(params AnalyzeParams) ([]konveyor.RuleSet, error)

	// GetCachedResults returns the current cached analysis results
	// without running a new analysis.
	GetCachedResults() []konveyor.RuleSet

	// NotifyFileChanges notifies all providers of file changes
	// for incremental analysis support.
	NotifyFileChanges(changes []provider.FileChange) error

	// ListProviders returns information about available providers.
	ListProviders() []ProviderInfo

	// GetDependencies returns the project dependencies.
	GetDependencies() ([]konveyor.DepsFlatItem, error)

	// ListRules returns metadata about loaded rules.
	ListRules() []RuleInfo

	// GetMigrationContext returns the current migration context
	// (active label selectors, source/target info).
	GetMigrationContext() MigrationContext

	// Stop cleans up all resources.
	Stop() error
}

// AnalyzeParams are the parameters for an analysis run.
type AnalyzeParams struct {
	LabelSelector    string   `json:"label_selector,omitempty"`
	IncidentSelector string   `json:"incident_selector,omitempty"`
	IncludedPaths    []string `json:"included_paths,omitempty"`
	ExcludedPaths    []string `json:"excluded_paths,omitempty"`
	ResetCache       bool     `json:"reset_cache,omitempty"`
}

// ProviderInfo describes an available analysis provider.
type ProviderInfo struct {
	Name         string   `json:"name"`
	Capabilities []string `json:"capabilities"`
}

// RuleInfo describes a loaded rule.
type RuleInfo struct {
	ID          string   `json:"id"`
	Description string   `json:"description,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	RuleSetName string   `json:"ruleset_name,omitempty"`
}

// MigrationContext describes the current migration configuration.
type MigrationContext struct {
	LabelSelector string   `json:"label_selector,omitempty"`
	Sources       []string `json:"sources,omitempty"`
	Targets       []string `json:"targets,omitempty"`
}
