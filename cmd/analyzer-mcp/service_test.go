package main

import (
	"context"
	"testing"

	rpc "github.com/cenkalti/rpc2"
	"github.com/go-logr/logr"
	"github.com/konveyor/analyzer-lsp/engine"
	konveyor "github.com/konveyor/analyzer-lsp/output/v1/konveyor"
	"github.com/konveyor/analyzer-lsp/provider"
	"github.com/konveyor/kai-analyzer/pkg/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/uri"
)

// mockKaiAnalyzer implements service.Analyzer for testing.
type mockKaiAnalyzer struct {
	analyzeFunc           func(client *rpc.Client, args service.Args, response *service.Response) error
	notifyFileChangesFunc func(client *rpc.Client, changes service.NotifyFileChangesArgs, response *service.NotifyFileChangesResponse) error
	stopFunc              func()
	providersFunc         func() map[string]provider.InternalProviderClient
	ruleSetsFunc          func() ([]engine.RuleSet, []engine.RuleSet)
	cacheFunc             func() service.IncidentsCache
	cachedRuleSetsFunc    func() []konveyor.RuleSet
}

func (m *mockKaiAnalyzer) Analyze(client *rpc.Client, args service.Args, response *service.Response) error {
	if m.analyzeFunc != nil {
		return m.analyzeFunc(client, args, response)
	}
	return nil
}

func (m *mockKaiAnalyzer) NotifyFileChanges(client *rpc.Client, changes service.NotifyFileChangesArgs, response *service.NotifyFileChangesResponse) error {
	if m.notifyFileChangesFunc != nil {
		return m.notifyFileChangesFunc(client, changes, response)
	}
	return nil
}

func (m *mockKaiAnalyzer) Stop() {
	if m.stopFunc != nil {
		m.stopFunc()
	}
}

func (m *mockKaiAnalyzer) Providers() map[string]provider.InternalProviderClient {
	if m.providersFunc != nil {
		return m.providersFunc()
	}
	return nil
}

func (m *mockKaiAnalyzer) RuleSets() ([]engine.RuleSet, []engine.RuleSet) {
	if m.ruleSetsFunc != nil {
		return m.ruleSetsFunc()
	}
	return nil, nil
}

func (m *mockKaiAnalyzer) Cache() service.IncidentsCache {
	if m.cacheFunc != nil {
		return m.cacheFunc()
	}
	return nil
}

func (m *mockKaiAnalyzer) CachedRuleSets() []konveyor.RuleSet {
	if m.cachedRuleSetsFunc != nil {
		return m.cachedRuleSetsFunc()
	}
	return nil
}

// mockProviderClient implements provider.InternalProviderClient for testing.
type mockProviderClient struct {
	provider.InternalProviderClient
	capabilities    []provider.Capability
	dependencies    map[uri.URI][]*provider.Dep
	getDepsErr      error
	notifyErr       error
	notifiedChanges []provider.FileChange
}

func (m *mockProviderClient) Capabilities() []provider.Capability {
	return m.capabilities
}

func (m *mockProviderClient) GetDependencies(ctx context.Context) (map[uri.URI][]*provider.Dep, error) {
	return m.dependencies, m.getDepsErr
}

func (m *mockProviderClient) NotifyFileChanges(ctx context.Context, changes ...provider.FileChange) error {
	m.notifiedChanges = append(m.notifiedChanges, changes...)
	return m.notifyErr
}

// --- Tests ---

func TestKaiAnalyzerService_Analyze(t *testing.T) {
	effort := 5
	mock := &mockKaiAnalyzer{
		analyzeFunc: func(client *rpc.Client, args service.Args, response *service.Response) error {
			assert.Equal(t, "konveyor.io/target=eap8", args.LabelSelector)
			assert.Equal(t, []string{"/src/"}, args.IncludedPaths)
			assert.Equal(t, []string{"/test/"}, args.ExcludedPaths)
			assert.True(t, args.ResetCache)
			response.Rulesets = []konveyor.RuleSet{
				{
					Name: "eap-rules",
					Violations: map[string]konveyor.Violation{
						"eap8-001": {
							Description: "EJB to CDI",
							Effort:      &effort,
						},
					},
				},
			}
			return nil
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result, err := svc.Analyze(AnalyzeParams{
		LabelSelector: "konveyor.io/target=eap8",
		IncludedPaths: []string{"/src/"},
		ExcludedPaths: []string{"/test/"},
		ResetCache:    true,
	})

	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, "eap-rules", result[0].Name)
}

func TestKaiAnalyzerService_Analyze_Error(t *testing.T) {
	mock := &mockKaiAnalyzer{
		analyzeFunc: func(client *rpc.Client, args service.Args, response *service.Response) error {
			return assert.AnError
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result, err := svc.Analyze(AnalyzeParams{})
	assert.Error(t, err)
	assert.Nil(t, result)
}

func TestKaiAnalyzerService_GetCachedResults(t *testing.T) {
	mock := &mockKaiAnalyzer{
		cachedRuleSetsFunc: func() []konveyor.RuleSet {
			return []konveyor.RuleSet{
				{Name: "cached-ruleset"},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result := svc.GetCachedResults()
	require.Len(t, result, 1)
	assert.Equal(t, "cached-ruleset", result[0].Name)
}

func TestKaiAnalyzerService_NotifyFileChanges(t *testing.T) {
	var receivedChanges service.NotifyFileChangesArgs
	mock := &mockKaiAnalyzer{
		notifyFileChangesFunc: func(client *rpc.Client, changes service.NotifyFileChangesArgs, response *service.NotifyFileChangesResponse) error {
			receivedChanges = changes
			return nil
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	err := svc.NotifyFileChanges([]provider.FileChange{
		{Path: "/src/main.java", Saved: true},
	})

	require.NoError(t, err)
	require.Len(t, receivedChanges.Changes, 1)
	assert.Equal(t, "/src/main.java", receivedChanges.Changes[0].Path)
}

func TestKaiAnalyzerService_ListProviders(t *testing.T) {
	mock := &mockKaiAnalyzer{
		providersFunc: func() map[string]provider.InternalProviderClient {
			return map[string]provider.InternalProviderClient{
				"java": &mockProviderClient{
					capabilities: []provider.Capability{
						{Name: "referenced"},
						{Name: "dependency"},
					},
				},
				"builtin": &mockProviderClient{
					capabilities: []provider.Capability{
						{Name: "filecontent"},
					},
				},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result := svc.ListProviders()
	assert.Len(t, result, 2)

	provMap := map[string]ProviderInfo{}
	for _, p := range result {
		provMap[p.Name] = p
	}

	assert.Contains(t, provMap, "java")
	assert.ElementsMatch(t, []string{"referenced", "dependency"}, provMap["java"].Capabilities)
	assert.Contains(t, provMap, "builtin")
	assert.ElementsMatch(t, []string{"filecontent"}, provMap["builtin"].Capabilities)
}

func TestKaiAnalyzerService_ListRules(t *testing.T) {
	mock := &mockKaiAnalyzer{
		ruleSetsFunc: func() ([]engine.RuleSet, []engine.RuleSet) {
			discovery := []engine.RuleSet{
				{
					Name: "discovery-rules",
					Rules: []engine.Rule{
						{RuleMeta: engine.RuleMeta{RuleID: "disc-001", Description: "Discovery rule", Labels: []string{"konveyor.io/target=discovery"}}},
					},
				},
			}
			violation := []engine.RuleSet{
				{
					Name: "eap-rules",
					Rules: []engine.Rule{
						{RuleMeta: engine.RuleMeta{RuleID: "eap8-001", Description: "EJB migration", Labels: []string{"konveyor.io/target=eap8"}}},
						{RuleMeta: engine.RuleMeta{RuleID: "eap8-002", Description: "JMS migration", Labels: []string{"konveyor.io/target=eap8"}}},
					},
				},
			}
			return discovery, violation
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result := svc.ListRules()
	assert.Len(t, result, 3)

	ruleMap := map[string]RuleInfo{}
	for _, r := range result {
		ruleMap[r.ID] = r
	}

	assert.Contains(t, ruleMap, "disc-001")
	assert.Equal(t, "discovery-rules", ruleMap["disc-001"].RuleSetName)
	assert.Contains(t, ruleMap, "eap8-001")
	assert.Equal(t, "eap-rules", ruleMap["eap8-001"].RuleSetName)
	assert.Contains(t, ruleMap, "eap8-002")
}

func TestKaiAnalyzerService_GetDependencies(t *testing.T) {
	mock := &mockKaiAnalyzer{
		providersFunc: func() map[string]provider.InternalProviderClient {
			return map[string]provider.InternalProviderClient{
				"java": &mockProviderClient{
					dependencies: map[uri.URI][]*provider.Dep{
						uri.URI("file:///pom.xml"): {
							{Name: "org.springframework:spring-core", Version: "5.3.0"},
						},
					},
				},
				"builtin": &mockProviderClient{
					dependencies: map[uri.URI][]*provider.Dep{},
				},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result, err := svc.GetDependencies()
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, "java", result[0].Provider)
	assert.Equal(t, "file:///pom.xml", result[0].FileURI)
	require.Len(t, result[0].Dependencies, 1)
	assert.Equal(t, "org.springframework:spring-core", result[0].Dependencies[0].Name)
}

func TestKaiAnalyzerService_GetDependencies_EmptyDeps(t *testing.T) {
	mock := &mockKaiAnalyzer{
		providersFunc: func() map[string]provider.InternalProviderClient {
			return map[string]provider.InternalProviderClient{
				"java": &mockProviderClient{
					dependencies: map[uri.URI][]*provider.Dep{
						uri.URI("file:///pom.xml"): {},
					},
				},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result, err := svc.GetDependencies()
	require.NoError(t, err)
	assert.Empty(t, result, "should skip file URIs with empty dependency lists")
}

func TestKaiAnalyzerService_GetDependencies_PartialError(t *testing.T) {
	mock := &mockKaiAnalyzer{
		providersFunc: func() map[string]provider.InternalProviderClient {
			return map[string]provider.InternalProviderClient{
				"java": &mockProviderClient{
					dependencies: map[uri.URI][]*provider.Dep{
						uri.URI("file:///pom.xml"): {
							{Name: "spring-core", Version: "5.3.0"},
						},
					},
				},
				"broken": &mockProviderClient{
					getDepsErr: assert.AnError,
				},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	result, err := svc.GetDependencies()
	// Should still succeed — broken provider is skipped, java results returned
	require.NoError(t, err)
	require.Len(t, result, 1)
	assert.Equal(t, "java", result[0].Provider)
}

func TestKaiAnalyzerService_GetMigrationContext(t *testing.T) {
	mock := &mockKaiAnalyzer{
		ruleSetsFunc: func() ([]engine.RuleSet, []engine.RuleSet) {
			return nil, []engine.RuleSet{
				{
					Name: "eap-rules",
					Rules: []engine.Rule{
						{RuleMeta: engine.RuleMeta{Labels: []string{"konveyor.io/source=eap6", "konveyor.io/target=eap8"}}},
						{RuleMeta: engine.RuleMeta{Labels: []string{"konveyor.io/target=eap8"}}},
						{RuleMeta: engine.RuleMeta{Labels: []string{"konveyor.io/source=spring5", "konveyor.io/target=spring6"}}},
					},
				},
			}
		},
	}

	svc := &kaiAnalyzerService{
		analyzer:      mock,
		labelSelector: "konveyor.io/target=eap8",
		logger:        logr.Discard(),
	}

	result := svc.GetMigrationContext()
	assert.Equal(t, "konveyor.io/target=eap8", result.LabelSelector)
	assert.ElementsMatch(t, []string{"eap6", "spring5"}, result.Sources)
	assert.ElementsMatch(t, []string{"eap8", "spring6"}, result.Targets)
}

func TestKaiAnalyzerService_Stop(t *testing.T) {
	stopped := false
	mock := &mockKaiAnalyzer{
		stopFunc: func() {
			stopped = true
		},
	}

	svc := &kaiAnalyzerService{
		analyzer: mock,
		logger:   logr.Discard(),
	}

	err := svc.Stop()
	require.NoError(t, err)
	assert.True(t, stopped)
}
