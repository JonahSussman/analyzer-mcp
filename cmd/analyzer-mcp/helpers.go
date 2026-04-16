package main

import (
	"encoding/json"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/konveyor/analyzer-lsp/engine/labels"
	konveyor "github.com/konveyor/analyzer-lsp/output/v1/konveyor"
)

func jsonResult(v interface{}) (*mcpsdk.CallToolResult, any, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal result: %w", err)
	}
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: string(data)},
		},
	}, nil, nil
}

func textResult(msg string) (*mcpsdk.CallToolResult, any, error) {
	return &mcpsdk.CallToolResult{
		Content: []mcpsdk.Content{
			&mcpsdk.TextContent{Text: msg},
		},
	}, nil, nil
}

// incidentVariables adapts an incident's Variables map to the labels.Labeled interface
// so it can be matched with a label selector. This mirrors engine/internal.VariableLabelSelector.
type incidentVariables map[string]interface{}

func (v incidentVariables) GetLabels() []string {
	if len(v) == 0 {
		return []string{""}
	}
	s := make([]string, 0, len(v))
	for k, val := range v {
		s = append(s, fmt.Sprintf("%s=%s", k, val))
	}
	return s
}

func matchVariables(elem string, items []string) bool {
	for _, i := range items {
		if strings.Contains(elem, ".") {
			if strings.Contains(i, fmt.Sprintf("%v.", elem)) {
				return true
			}
		}
		if i == elem {
			return true
		}
	}
	return false
}

// filterByIncidentSelector applies an incident selector expression to filter
// incidents in the results, matching the behavior of engine's incident selector.
func filterByIncidentSelector(rulesets []konveyor.RuleSet, selector string) []konveyor.RuleSet {
	sel, err := labels.NewLabelSelector[incidentVariables](selector, matchVariables)
	if err != nil {
		return rulesets
	}

	filtered := make([]konveyor.RuleSet, 0, len(rulesets))
	for _, rs := range rulesets {
		newRS := konveyor.RuleSet{
			Name:        rs.Name,
			Description: rs.Description,
			Tags:        rs.Tags,
		}
		violations := map[string]konveyor.Violation{}
		for ruleID, v := range rs.Violations {
			var incidents []konveyor.Incident
			for _, inc := range v.Incidents {
				vars := incidentVariables(inc.Variables)
				matched, matchErr := sel.Matches(vars)
				// Fail-open: include incidents that error during matching.
				// This mirrors the analyzer-lsp engine's incident selector behavior.
				if matchErr != nil || matched {
					incidents = append(incidents, inc)
				}
			}
			if len(incidents) > 0 {
				v.Incidents = incidents
				violations[ruleID] = v
			}
		}
		if len(violations) > 0 {
			newRS.Violations = violations
			filtered = append(filtered, newRS)
		}
	}
	return filtered
}
