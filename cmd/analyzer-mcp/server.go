package main

import (
	"context"
	"log"
	"net/http"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewMCPServer creates a new MCP server with all tools registered.
func NewMCPServer(svc AnalyzerService) *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "konveyor-analyzer",
		Version: "0.10.0",
	}, nil)

	registerAnalyzeTool(server, svc)
	registerGetAnalysisResultsTool(server, svc)
	registerNotifyFileChangesTool(server, svc)
	registerValidateRulesTool(server, svc)
	registerListRulesTool(server, svc)
	registerListProvidersTool(server, svc)
	registerGetDependenciesTool(server, svc)
	registerAnalyzeIncidentsTool(server, svc)
	registerGetMigrationContextTool(server, svc)

	return server
}

// Config holds the MCP server configuration parsed from CLI flags.
type Config struct {
	Rules          string
	ProviderConfig string
	LabelSelector  string
	IncidentLimit  int
	CodeSnipLimit  int
	ContextLines   int
	Transport      string // "stdio" or "http"
	HTTPAddr       string // address for HTTP transport
	Verbosity      int
	OAuthToken     string // Bearer token for HTTP transport auth
}

// Run starts the MCP server with the given configuration and service.
func Run(cfg Config, svc AnalyzerService) error {
	ctx := context.Background()

	server := NewMCPServer(svc)

	switch cfg.Transport {
	case "http":
		mcpHandler := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
			return server
		}, nil)
		var handler http.Handler = mcpHandler
		if cfg.OAuthToken != "" {
			handler = bearerAuthMiddleware(cfg.OAuthToken, mcpHandler)
			log.Printf("MCP server listening on %s (auth enabled)", cfg.HTTPAddr)
		} else {
			log.Printf("MCP server listening on %s (no auth)", cfg.HTTPAddr)
		}
		return http.ListenAndServe(cfg.HTTPAddr, handler)
	default: // stdio
		return server.Run(ctx, &mcpsdk.StdioTransport{})
	}
}

// bearerAuthMiddleware validates OAuth 2.1 Bearer tokens on HTTP transport.
func bearerAuthMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") || strings.TrimPrefix(auth, "Bearer ") != token {
			w.Header().Set("WWW-Authenticate", `Bearer`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
