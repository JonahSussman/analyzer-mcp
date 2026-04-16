package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newFlagsOnlyCommand returns a command with the same flags as newRootCommand
// but a no-op RunE, so we can parse flags without triggering the real RunE.
func newFlagsOnlyCommand() *cobra.Command {
	cmd := newRootCommand()
	cmd.RunE = func(cmd *cobra.Command, args []string) error { return nil }
	return cmd
}

func TestBuildConfig(t *testing.T) {
	cmd := newFlagsOnlyCommand()
	cmd.SetArgs([]string{
		"--rules", "/path/to/rules",
		"--provider-config", "/path/to/config.yaml",
		"--label-selector", "konveyor.io/target=eap8",
		"--incident-limit", "50",
		"--code-snip-limit", "100",
		"--context-lines", "5",
		"--transport", "http",
		"--http-addr", ":9090",
		"--oauth-token", "my-token",
		"--verbosity", "3",
	})
	require.NoError(t, cmd.Execute())

	cfg := buildConfig(cmd)

	assert.Equal(t, "/path/to/rules", cfg.Rules)
	assert.Equal(t, "/path/to/config.yaml", cfg.ProviderConfig)
	assert.Equal(t, "konveyor.io/target=eap8", cfg.LabelSelector)
	assert.Equal(t, 50, cfg.IncidentLimit)
	assert.Equal(t, 100, cfg.CodeSnipLimit)
	assert.Equal(t, 5, cfg.ContextLines)
	assert.Equal(t, "http", cfg.Transport)
	assert.Equal(t, ":9090", cfg.HTTPAddr)
	assert.Equal(t, "my-token", cfg.OAuthToken)
	assert.Equal(t, 3, cfg.Verbosity)
}

func TestBuildConfig_Defaults(t *testing.T) {
	cmd := newFlagsOnlyCommand()
	require.NoError(t, cmd.Execute())

	cfg := buildConfig(cmd)

	assert.Equal(t, "", cfg.Rules)
	assert.Equal(t, "", cfg.ProviderConfig)
	assert.Equal(t, 10, cfg.ContextLines)
	assert.Equal(t, "stdio", cfg.Transport)
	assert.Equal(t, ":8080", cfg.HTTPAddr)
}

func TestBuildConfig_OAuthFromEnv(t *testing.T) {
	cmd := newFlagsOnlyCommand()
	require.NoError(t, cmd.Execute())

	t.Setenv("MCP_OAUTH_TOKEN", "env-token")

	cfg := buildConfig(cmd)
	assert.Equal(t, "env-token", cfg.OAuthToken)
}

func TestBuildConfig_OAuthFlagOverridesEnv(t *testing.T) {
	cmd := newFlagsOnlyCommand()
	cmd.SetArgs([]string{"--oauth-token", "flag-token"})
	require.NoError(t, cmd.Execute())

	t.Setenv("MCP_OAUTH_TOKEN", "env-token")

	cfg := buildConfig(cmd)
	assert.Equal(t, "flag-token", cfg.OAuthToken)
}

func TestValidateConfig_Valid(t *testing.T) {
	cfg := Config{
		Rules:          "/path/to/rules",
		ProviderConfig: "/path/to/config.yaml",
	}
	assert.NoError(t, validateConfig(cfg))
}

func TestValidateConfig_MissingRules(t *testing.T) {
	cfg := Config{
		ProviderConfig: "/path/to/config.yaml",
	}
	err := validateConfig(cfg)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "--rules is required")
}

func TestValidateConfig_MissingProviderConfig(t *testing.T) {
	cfg := Config{
		Rules: "/path/to/rules",
	}
	err := validateConfig(cfg)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "--provider-config is required")
}

// --- newRootCommand tests ---

func TestNewRootCommand_MissingRules(t *testing.T) {
	cmd := newRootCommand()
	cmd.SetArgs([]string{"--provider-config", "/some/config.yaml"})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "--rules is required")
}

func TestNewRootCommand_MissingProviderConfig(t *testing.T) {
	cmd := newRootCommand()
	cmd.SetArgs([]string{"--rules", "/some/rules"})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "--provider-config is required")
}

func TestNewRootCommand_InvalidPaths(t *testing.T) {
	// Both flags provided but with nonexistent paths — NewPipeAnalyzer will fail
	cmd := newRootCommand()
	cmd.SetArgs([]string{
		"--rules", "/nonexistent/rules",
		"--provider-config", "/nonexistent/config.yaml",
	})
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to initialize analyzer")
}

// --- Run() tests ---

func TestRun_HTTPTransport(t *testing.T) {
	svc := &mockAnalyzerService{
		listProvidersFunc: func() []ProviderInfo {
			return []ProviderInfo{{Name: "java"}}
		},
	}

	cfg := Config{
		Transport: "http",
		HTTPAddr:  "127.0.0.1:19847",
	}

	go func() {
		_ = Run(cfg, svc)
	}()

	// Wait for the server to start, then connect a real MCP client to
	// exercise the HTTP handler factory inside Run().
	require.Eventually(t, func() bool {
		resp, err := http.Get("http://127.0.0.1:19847/")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return true
	}, 2*time.Second, 50*time.Millisecond, "HTTP server should start")

	ctx := context.Background()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{
		Name:    "run-test",
		Version: "1.0.0",
	}, nil)
	session, err := client.Connect(ctx, &mcpsdk.StreamableClientTransport{
		Endpoint: "http://127.0.0.1:19847",
	}, nil)
	require.NoError(t, err)
	defer session.Close()

	result, err := session.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "list_providers",
	})
	require.NoError(t, err)
	require.False(t, result.IsError)
	text := result.Content[0].(*mcpsdk.TextContent).Text
	assert.Contains(t, text, "java")
}

func TestRun_HTTPTransportWithAuth(t *testing.T) {
	svc := &mockAnalyzerService{}

	cfg := Config{
		Transport:  "http",
		HTTPAddr:   "127.0.0.1:19848",
		OAuthToken: "test-token",
	}

	go func() {
		_ = Run(cfg, svc)
	}()

	require.Eventually(t, func() bool {
		resp, err := http.Get("http://127.0.0.1:19848/")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusUnauthorized
	}, 2*time.Second, 50*time.Millisecond, "HTTP server with auth should start")
}
