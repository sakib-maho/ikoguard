package main

import (
	"encoding/json"
	"fmt"
	"strings"

	ig "github.com/sakib-maho/ikoguard"
)

const reportSchemaVersion = "ikoguard.report/v1"

type safeReport struct {
	SchemaVersion string        `json:"schema_version"`
	Complete      bool          `json:"complete"`
	Consistent    bool          `json:"consistent"`
	Redacted      bool          `json:"sensitive_values_redacted"`
	Mappings      []safeMapping `json:"mappings"`
	Rules         []safeRule    `json:"rules"`
}

type safeMapping struct {
	Name      string           `json:"name"`
	Complete  bool             `json:"complete"`
	Counts    ig.FindingCounts `json:"counts"`
	Truncated bool             `json:"truncated"`
}

type safeRule struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Mapping        string `json:"mapping"`
	Passed         bool   `json:"passed"`
	SourceCount    *int64 `json:"source_count,omitempty"`
	TargetCount    *int64 `json:"target_count,omitempty"`
	ExpectedCount  *int64 `json:"expected_count,omitempty"`
	TotalsRedacted bool   `json:"totals_redacted,omitempty"`
}

func redactReport(report ig.VerificationReport) safeReport {
	safe := safeReport{SchemaVersion: reportSchemaVersion, Complete: report.Complete, Consistent: report.Complete && report.Equal, Redacted: true}
	for _, mapping := range report.Mappings {
		safe.Mappings = append(safe.Mappings, safeMapping{Name: mapping.Name, Complete: mapping.Complete, Counts: mapping.Comparison.Counts, Truncated: mapping.Comparison.Truncated})
	}
	for _, rule := range report.Rules {
		item := safeRule{Name: rule.Name, Type: string(rule.Kind), Mapping: rule.Mapping, Passed: rule.Passed}
		if rule.Kind == ig.RecordCountRule {
			source, target, expected := rule.SourceCount, rule.TargetCount, rule.ExpectedCount
			item.SourceCount, item.TargetCount, item.ExpectedCount = &source, &target, &expected
		}
		if rule.Kind == ig.MonetaryTotalRule {
			item.TotalsRedacted = true
		}
		safe.Rules = append(safe.Rules, item)
	}
	return safe
}

func renderReport(report ig.VerificationReport, format string) ([]byte, error) {
	if format == "json" {
		data, err := json.MarshalIndent(redactReport(report), "", "  ")
		if err != nil {
			return nil, err
		}
		return append(data, '\n'), nil
	}
	var builder strings.Builder
	status := "INCOMPLETE"
	if report.Complete {
		status = "INCONSISTENT"
		if report.Equal {
			status = "CONSISTENT"
		}
	}
	_, _ = fmt.Fprintf(&builder, "IkoGuard verification: %s\nSensitive row values, keys, and monetary totals are omitted.\n", status)
	for _, mapping := range report.Mappings {
		counts := mapping.Comparison.Counts
		_, _ = fmt.Fprintf(&builder, "mapping %s: complete=%t missing=%d unexpected=%d changed=%d duplicate=%d total=%d truncated=%t\n", mapping.Name, mapping.Complete, counts.Missing, counts.Unexpected, counts.Changed, counts.Duplicate, counts.Total, mapping.Comparison.Truncated)
	}
	for _, rule := range report.Rules {
		state := "FAIL"
		if rule.Passed {
			state = "PASS"
		}
		if rule.Kind == ig.RecordCountRule {
			_, _ = fmt.Fprintf(&builder, "rule %s (%s, %s): %s source=%d target=%d expected=%d\n", rule.Name, rule.Kind, rule.Mapping, state, rule.SourceCount, rule.TargetCount, rule.ExpectedCount)
		} else {
			_, _ = fmt.Fprintf(&builder, "rule %s (%s, %s): %s exact monetary totals checked; values redacted\n", rule.Name, rule.Kind, rule.Mapping, state)
		}
	}
	return []byte(builder.String()), nil
}
