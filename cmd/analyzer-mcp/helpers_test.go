package main

import (
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	konveyor "github.com/konveyor/analyzer-lsp/output/v1/konveyor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.lsp.dev/uri"
)

func TestGetLabels_EmptyVariables(t *testing.T) {
	var v incidentVariables
	labels := v.GetLabels()
	assert.Equal(t, []string{""}, labels)
}

func TestGetLabels_WithVariables(t *testing.T) {
	v := incidentVariables{"package": "io.konveyor.demo", "type": "class"}
	labels := v.GetLabels()
	assert.Len(t, labels, 2)
	assert.Contains(t, labels, "package=io.konveyor.demo")
	assert.Contains(t, labels, "type=class")
}

func TestMatchVariables_ExactMatch(t *testing.T) {
	assert.True(t, matchVariables("foo=bar", []string{"foo=bar"}))
	assert.False(t, matchVariables("foo=bar", []string{"baz=qux"}))
}

func TestMatchVariables_DotMatch(t *testing.T) {
	assert.True(t, matchVariables("io.konveyor", []string{"pkg.io.konveyor.demo"}))
	assert.False(t, matchVariables("io.konveyor", []string{"io_konveyor"}))
}

func TestFilterByIncidentSelector_InvalidSelector(t *testing.T) {
	effort := 3
	rulesets := []konveyor.RuleSet{
		{
			Name: "test",
			Violations: map[string]konveyor.Violation{
				"rule-001": {
					Description: "test rule",
					Effort:      &effort,
					Incidents: []konveyor.Incident{
						{URI: uri.URI("file:///src/a.java"), Message: "hit"},
					},
				},
			},
		},
	}

	// Invalid selector should return the original rulesets unfiltered (fail-open)
	result := filterByIncidentSelector(rulesets, "!!!invalid[[[")
	require.Len(t, result, 1)
	assert.Equal(t, "test", result[0].Name)
}

func TestFilterByIncidentSelector_NoMatchingIncidents(t *testing.T) {
	effort := 3
	rulesets := []konveyor.RuleSet{
		{
			Name: "test",
			Violations: map[string]konveyor.Violation{
				"rule-001": {
					Description: "test rule",
					Effort:      &effort,
					Incidents: []konveyor.Incident{
						{
							URI:     uri.URI("file:///src/a.java"),
							Message: "hit",
							Variables: map[string]interface{}{
								"package": "com.other",
							},
						},
					},
				},
			},
		},
	}

	result := filterByIncidentSelector(rulesets, "package=io.konveyor.demo")
	assert.Empty(t, result, "should filter out all incidents that don't match")
}

func TestJsonResult_MarshalError(t *testing.T) {
	// Channels cannot be marshaled to JSON
	result, extra, err := jsonResult(make(chan int))
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Nil(t, extra)
	assert.Contains(t, err.Error(), "failed to marshal result")
}

func TestTextResult(t *testing.T) {
	result, extra, err := textResult("hello world")
	require.NoError(t, err)
	assert.Nil(t, extra)
	require.Len(t, result.Content, 1)
	assert.Equal(t, "hello world", result.Content[0].(*mcpsdk.TextContent).Text)
}
