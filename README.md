# analyzer-mcp

Model Context Protocol (MCP) server that exposes [Konveyor](https://www.konveyor.io/) static analysis capabilities to AI assistants.

This is the canonical MCP server for Konveyor. It wraps [`kai-analyzer-rpc`](https://github.com/konveyor/kai) as its analysis backend, giving MCP clients (Claude Code, VS Code Copilot, etc.) access to rule-based analysis, incremental re-analysis, dependency extraction, and more.

## Prerequisites

- Go 1.25+
- [analyzer-lsp](https://github.com/konveyor/analyzer-lsp) provider binaries on `$PATH` (e.g. the Java provider)
- A provider configuration file (see [provider config docs](https://github.com/konveyor/analyzer-lsp#provider-configuration))
- Konveyor rule YAML files

## Build

```bash
make build        # → build/analyzer-mcp
make test         # run all tests
make lint         # golangci-lint
make image-build  # container image via podman (blocked until kai#926 merges)
```

> **Note:** `make image-build` requires the `go.mod` `replace` directive to be removed first (it points to a local path that doesn't exist inside the container). This will be resolved once [konveyor/kai#926](https://github.com/konveyor/kai/pull/926) merges and a proper version is pinned.

## Usage

```bash
analyzer-mcp \
  --rules /path/to/rules/ \
  --provider-config /path/to/provider-config.yaml \
  --label-selector "konveyor.io/target=eap8"
```

### CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--rules` | *(required)* | Comma-separated list of rule file/directory paths |
| `--provider-config` | *(required)* | Path to provider configuration file |
| `--label-selector` | | Label selector to filter rules (e.g. `konveyor.io/target=eap8`) |
| `--incident-limit` | `0` | Maximum incidents per rule (0 = unlimited) |
| `--code-snip-limit` | `0` | Maximum code snippet characters (0 = unlimited) |
| `--context-lines` | `10` | Context lines around incidents |
| `--transport` | `stdio` | Transport type: `stdio` or `http` |
| `--http-addr` | `:8080` | HTTP listen address (when `transport=http`) |
| `--oauth-token` | | Bearer token for HTTP transport auth (env: `MCP_OAUTH_TOKEN`) |
| `--verbosity` | `0` | Log verbosity level |

### Transport Modes

**stdio** (default) — communicates over stdin/stdout. Use this when the MCP client launches the server as a subprocess (e.g. Claude Code, VS Code).

**http** — starts a Streamable HTTP server. Use this when the server runs separately from the client, or when multiple clients share one server instance. Supports optional OAuth 2.1 Bearer token authentication via `--oauth-token`.

## MCP Client Configuration

### Claude Code

Add to your `.claude/settings.json` or project-level `.mcp.json`:

```json
{
  "mcpServers": {
    "konveyor-analyzer": {
      "command": "/path/to/analyzer-mcp",
      "args": [
        "--rules", "/path/to/rules/",
        "--provider-config", "/path/to/provider-config.yaml",
        "--label-selector", "konveyor.io/target=eap8"
      ]
    }
  }
}
```

### HTTP mode with auth

```json
{
  "mcpServers": {
    "konveyor-analyzer": {
      "url": "http://localhost:8080",
      "headers": {
        "Authorization": "Bearer your-token-here"
      }
    }
  }
}
```

Start the server separately:

```bash
analyzer-mcp \
  --rules /path/to/rules/ \
  --provider-config /path/to/provider-config.yaml \
  --transport http \
  --oauth-token your-token-here
```

## Tools

The server exposes 9 MCP tools:

| Tool | Description |
|------|-------------|
| `analyze` | Run static code analysis using Konveyor rules. Supports incremental analysis via `included_paths` and caching. |
| `get_analysis_results` | Return cached results from the most recent analysis without re-executing. |
| `notify_file_changes` | Notify providers that files have changed, for incremental analysis support. |
| `validate_rules` | Validate Konveyor rule YAML syntax and structure. Accepts inline content or a file path. |
| `list_rules` | List loaded analysis rules with IDs, descriptions, labels, and ruleset names. Supports label selector filtering. |
| `list_providers` | List available analysis providers and their capabilities. |
| `get_dependencies` | Extract project dependencies from all providers. |
| `analyze_incidents` | Query and filter incidents by file path, rule ID, or category. |
| `get_migration_context` | Get the current migration context (active label selectors, source/target technologies). |

### Typical Workflow

1. **`list_providers`** — see what providers are available
2. **`list_rules`** — see what rules are loaded, filter by label selector
3. **`analyze`** with `reset_cache: true` — run full analysis
4. **`analyze_incidents`** with `file_path` — drill into specific files
5. *(user edits code)*
6. **`notify_file_changes`** — tell providers about the edits
7. **`analyze`** with `included_paths` — fast incremental re-analysis of changed files

## Architecture

```
┌──────────────────────┐
│   MCP Client         │  (Claude Code, VS Code, etc.)
│   (stdio or HTTP)    │
└────────┬─────────────┘
         │ MCP Protocol
┌────────▼─────────────┐
│  analyzer-mcp binary │  This repo
│  (MCP tool handlers) │
└────────┬─────────────┘
         │ In-process Go import
┌────────▼─────────────┐
│  kai-analyzer-rpc    │  github.com/konveyor/kai
│  service.Analyzer    │  Analyze(), caching, progress
└────────┬─────────────┘
         │ Uses internally
┌────────▼─────────────┐
│  analyzer-lsp        │  engine, providers, parser
└──────────────────────┘
```

The MCP server imports `kai-analyzer-rpc` in-process (no IPC). The `kaiAnalyzerService` adapter translates between the MCP tool interface and `service.Analyzer` methods, delegating analysis, caching, provider lifecycle, and rule management entirely to kai-analyzer.

## Development

### Project Structure

```
cmd/analyzer-mcp/
├── main.go              # CLI entry point (cobra flags, service init)
├── server.go            # Config, Run(), bearerAuthMiddleware()
├── service.go           # AnalyzerService interface + types
├── analyzer_service.go  # kaiAnalyzerService (wraps kai-analyzer)
├── tools.go             # 9 MCP tool registrations
├── helpers.go           # jsonResult(), filterByIncidentSelector()
├── tools_test.go        # Unit tests (mock-based)
├── service_test.go      # kaiAnalyzerService unit tests
└── integration_test.go  # Full workflow + HTTP + auth tests
```

### Running Tests

```bash
go test ./cmd/analyzer-mcp/... -v
```

All tests use mocks and require no external dependencies.

### Local Development with kai-analyzer

Until [konveyor/kai#926](https://github.com/konveyor/kai/pull/926) is merged and released, `go.mod` contains a `replace` directive pointing `github.com/konveyor/kai-analyzer` to a local checkout. To develop locally:

1. Clone `github.com/konveyor/kai` and check out the `mcp-analyzer-exports` branch
2. Update the `replace` path in `go.mod` to point to your local `kai/kai_analyzer_rpc` directory

Once the PR is merged, the `replace` will be removed and replaced with a proper version pin.

### Dependencies

This project depends on:

- [`konveyor/analyzer-lsp`](https://github.com/konveyor/analyzer-lsp) — analysis engine, providers, rule parser, output types
- [`konveyor/kai`](https://github.com/konveyor/kai) (module `kai-analyzer-rpc`) — RPC service wrapping analyzer-lsp with caching, incremental analysis, progress reporting
- [`modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk) — official Go MCP SDK

## Code of Conduct

Refer to Konveyor's Code of Conduct [here](https://github.com/konveyor/community/blob/main/CODE_OF_CONDUCT.md).
