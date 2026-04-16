package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/go-logr/stdr"
	"github.com/konveyor/analyzer-lsp/progress"
	"github.com/konveyor/kai-analyzer/pkg/service"
	"github.com/spf13/cobra"
)

// buildConfig extracts CLI flags into a Config struct.
func buildConfig(cmd *cobra.Command) Config {
	rules, _ := cmd.Flags().GetString("rules")
	providerConfig, _ := cmd.Flags().GetString("provider-config")
	labelSelector, _ := cmd.Flags().GetString("label-selector")
	incidentLimit, _ := cmd.Flags().GetInt("incident-limit")
	codeSnipLimit, _ := cmd.Flags().GetInt("code-snip-limit")
	contextLines, _ := cmd.Flags().GetInt("context-lines")
	transport, _ := cmd.Flags().GetString("transport")
	httpAddr, _ := cmd.Flags().GetString("http-addr")
	oauthToken, _ := cmd.Flags().GetString("oauth-token")
	if oauthToken == "" {
		oauthToken = os.Getenv("MCP_OAUTH_TOKEN")
	}
	verbosity, _ := cmd.Flags().GetInt("verbosity")

	return Config{
		Rules:          rules,
		ProviderConfig: providerConfig,
		LabelSelector:  labelSelector,
		IncidentLimit:  incidentLimit,
		CodeSnipLimit:  codeSnipLimit,
		ContextLines:   contextLines,
		Transport:      transport,
		HTTPAddr:       httpAddr,
		OAuthToken:     oauthToken,
		Verbosity:      verbosity,
	}
}

// validateConfig checks that required fields are set.
func validateConfig(cfg Config) error {
	if cfg.Rules == "" {
		return fmt.Errorf("--rules is required")
	}
	if cfg.ProviderConfig == "" {
		return fmt.Errorf("--provider-config is required")
	}
	return nil
}

func newRootCommand() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "analyzer-mcp",
		Short: "Konveyor Analyzer MCP Server",
		Long:  "Model Context Protocol server that exposes Konveyor static analysis capabilities to AI assistants.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := buildConfig(cmd)

			if err := validateConfig(cfg); err != nil {
				return err
			}

			// Log to stderr so stdout stays clean for stdio MCP transport.
			stdr.SetVerbosity(cfg.Verbosity)
			logger := stdr.New(log.New(os.Stderr, "", log.LstdFlags|log.Lshortfile))

			ctx := context.Background()
			analyzer, err := service.NewPipeAnalyzer(
				ctx,
				cfg.IncidentLimit,
				cfg.CodeSnipLimit,
				cfg.ContextLines,
				cfg.Rules,
				cfg.ProviderConfig,
				logger,
				progress.NewNoopReporter(),
			)
			if err != nil {
				return fmt.Errorf("failed to initialize analyzer: %w", err)
			}

			svc := &kaiAnalyzerService{
				analyzer:      analyzer,
				labelSelector: cfg.LabelSelector,
				logger:        logger,
			}
			defer svc.Stop()

			return Run(cfg, svc)
		},
	}

	rootCmd.Flags().String("rules", "", "Comma-separated list of rule file/directory paths (required)")
	rootCmd.Flags().String("provider-config", "", "Path to provider configuration file (required)")
	rootCmd.Flags().String("label-selector", "", "Label selector to filter rules (e.g. konveyor.io/target=eap8)")
	rootCmd.Flags().Int("incident-limit", 0, "Maximum incidents per rule (0 = unlimited)")
	rootCmd.Flags().Int("code-snip-limit", 0, "Maximum code snippet characters (0 = unlimited)")
	rootCmd.Flags().Int("context-lines", 10, "Context lines around incidents")
	rootCmd.Flags().String("transport", "stdio", "Transport type: stdio or http")
	rootCmd.Flags().String("http-addr", ":8080", "HTTP listen address (when transport=http)")
	rootCmd.Flags().String("oauth-token", "", "Bearer token for OAuth 2.1 auth on HTTP transport (env: MCP_OAUTH_TOKEN)")
	rootCmd.Flags().Int("verbosity", 0, "Log verbosity level")

	return rootCmd
}

func main() {
	if err := newRootCommand().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
