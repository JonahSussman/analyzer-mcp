package main

import (
	"context"
	"strings"

	"github.com/go-logr/logr"
	"github.com/konveyor/analyzer-lsp/engine"
	konveyor "github.com/konveyor/analyzer-lsp/output/v1/konveyor"
	"github.com/konveyor/analyzer-lsp/provider"
	"github.com/konveyor/kai-analyzer/pkg/service"
)

// kaiAnalyzerService wraps kai-analyzer's service.Analyzer to implement
// the AnalyzerService interface used by MCP tool handlers.
type kaiAnalyzerService struct {
	analyzer      service.Analyzer
	labelSelector string
	logger        logr.Logger
}

func (s *kaiAnalyzerService) Analyze(params AnalyzeParams) ([]konveyor.RuleSet, error) {
	args := service.Args{
		LabelSelector: params.LabelSelector,
		IncludedPaths: params.IncludedPaths,
		ExcludedPaths: params.ExcludedPaths,
		ResetCache:    params.ResetCache,
	}

	var response service.Response
	if err := s.analyzer.Analyze(nil, args, &response); err != nil {
		return nil, err
	}
	return response.Rulesets, nil
}

func (s *kaiAnalyzerService) GetCachedResults() []konveyor.RuleSet {
	return s.analyzer.CachedRuleSets()
}

// NotifyFileChanges delegates to the kai-analyzer's NotifyFileChanges.
// Note: the upstream method always returns nil — per-provider errors are stored
// in NotifyFileChangesResponse.err (unexported), so they are not surfaced here.
// This is a known upstream limitation (see konveyor/kai#926).
func (s *kaiAnalyzerService) NotifyFileChanges(changes []provider.FileChange) error {
	args := service.NotifyFileChangesArgs{
		Changes: changes,
	}
	var response service.NotifyFileChangesResponse
	return s.analyzer.NotifyFileChanges(nil, args, &response)
}

func (s *kaiAnalyzerService) ListProviders() []ProviderInfo {
	providers := s.analyzer.Providers()
	result := make([]ProviderInfo, 0, len(providers))
	for name, p := range providers {
		caps := []string{}
		for _, c := range p.Capabilities() {
			caps = append(caps, c.Name)
		}
		result = append(result, ProviderInfo{
			Name:         name,
			Capabilities: caps,
		})
	}
	return result
}

func (s *kaiAnalyzerService) GetDependencies() ([]konveyor.DepsFlatItem, error) {
	ctx := context.Background()
	providers := s.analyzer.Providers()

	var depsFlat []konveyor.DepsFlatItem
	for name, p := range providers {
		deps, err := p.GetDependencies(ctx)
		if err != nil {
			s.logger.Error(err, "failed to get dependencies", "provider", name)
			continue
		}
		for u, ds := range deps {
			if len(ds) == 0 {
				continue
			}
			depsFlat = append(depsFlat, konveyor.DepsFlatItem{
				Provider:     name,
				FileURI:      string(u),
				Dependencies: ds,
			})
		}
	}
	return depsFlat, nil
}

func (s *kaiAnalyzerService) ListRules() []RuleInfo {
	discovery, violation := s.analyzer.RuleSets()
	var rules []RuleInfo
	for _, rulesets := range [][]engine.RuleSet{discovery, violation} {
		for _, rs := range rulesets {
			for _, r := range rs.Rules {
				rules = append(rules, RuleInfo{
					ID:          r.RuleID,
					Description: r.Description,
					Labels:      r.Labels,
					RuleSetName: rs.Name,
				})
			}
		}
	}
	return rules
}

func (s *kaiAnalyzerService) GetMigrationContext() MigrationContext {
	mc := MigrationContext{
		LabelSelector: s.labelSelector,
	}

	_, violation := s.analyzer.RuleSets()
	seen := map[string]bool{}
	for _, rs := range violation {
		for _, r := range rs.Rules {
			for _, label := range r.Labels {
				if seen[label] {
					continue
				}
				seen[label] = true
				if source, ok := strings.CutPrefix(label, konveyor.SourceTechnologyLabel+"="); ok {
					mc.Sources = append(mc.Sources, source)
				}
				if target, ok := strings.CutPrefix(label, konveyor.TargetTechnologyLabel+"="); ok {
					mc.Targets = append(mc.Targets, target)
				}
			}
		}
	}
	return mc
}

func (s *kaiAnalyzerService) Stop() error {
	s.analyzer.Stop()
	return nil
}
