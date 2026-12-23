package ikoguard

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// VerificationMapping gives a stable name to one source/target table mapping.
type VerificationMapping struct {
	Name     string
	Database DatabaseConfig
}

// BusinessRuleKind selects a count or exact monetary total check.
type BusinessRuleKind string

const (
	RecordCountRule   BusinessRuleKind = "record_count"
	MonetaryTotalRule BusinessRuleKind = "monetary_total"
)

// BusinessRule checks an expected count on both sides or an exact decimal
// total on both sides. Monetary columns must be mapped as DecimalValue.
type BusinessRule struct {
	Name          string
	Kind          BusinessRuleKind
	Mapping       string
	ExpectedCount int64
	SourceColumn  string
	TargetColumn  string
	ExpectedTotal string
}

// RuleResult reports business-rule results. Monetary totals are available to
// library callers; CLI reports intentionally omit them by default.
type RuleResult struct {
	Name          string
	Kind          BusinessRuleKind
	Mapping       string
	Passed        bool
	ExpectedCount int64
	SourceCount   int64
	TargetCount   int64
	ExpectedTotal string
	SourceTotal   string
	TargetTotal   string
}

// MappingVerification contains the comparison and rows consumed from each
// stable database stream.
type MappingVerification struct {
	Name        string
	Complete    bool
	Comparison  Report
	SourceCount int64
	TargetCount int64
}

// VerificationReport is complete only after every mapping and rule finishes.
type VerificationReport struct {
	Complete bool
	Equal    bool
	Mappings []MappingVerification
	Rules    []RuleResult
}

var ErrNullAggregate = errors.New("NULL value encountered in monetary aggregate")

// VerifyDatabases compares multiple mapped tables and computes business
// aggregates as each comparison consumes the same stable record streams.
// Any execution error returns an incomplete report and a non-nil error.
func VerifyDatabases(ctx context.Context, mappings []VerificationMapping, rules []BusinessRule, options CompareOptions) (VerificationReport, error) {
	report := VerificationReport{Equal: false}
	if ctx == nil {
		return report, errors.New("context must not be nil")
	}
	if options.MaxFindings < 0 {
		return report, errors.New("maximum findings must not be negative")
	}
	if err := validateVerificationPlan(mappings, rules); err != nil {
		return report, err
	}
	for _, mapping := range mappings {
		mappingResult, aggregates, err := verifyMapping(ctx, mapping, rules, options)
		report.Mappings = append(report.Mappings, mappingResult)
		if err != nil {
			return report, err
		}
		for _, rule := range rules {
			if rule.Mapping != mapping.Name {
				continue
			}
			result, err := evaluateRule(rule, mappingResult, aggregates)
			if err != nil {
				return report, err
			}
			report.Rules = append(report.Rules, result)
		}
	}
	report.Complete = true
	report.Equal = true
	for _, mapping := range report.Mappings {
		if !mapping.Comparison.Equal() {
			report.Equal = false
		}
	}
	for _, rule := range report.Rules {
		if !rule.Passed {
			report.Equal = false
		}
	}
	return report, nil
}

// ValidateVerificationPlan checks mapping and rule semantics without opening
// databases or requiring credential environment variables to be present.
func ValidateVerificationPlan(mappings []VerificationMapping, rules []BusinessRule) error {
	return validateVerificationPlan(mappings, rules)
}

func validateVerificationPlan(mappings []VerificationMapping, rules []BusinessRule) error {
	if len(mappings) == 0 {
		return errors.New("at least one table mapping is required")
	}
	byName := make(map[string]VerificationMapping, len(mappings))
	for _, mapping := range mappings {
		if !validIdentifier(mapping.Name) {
			return errors.New("mapping names must be simple identifiers")
		}
		if _, exists := byName[mapping.Name]; exists {
			return errors.New("mapping names must be unique")
		}
		if err := validateDatabaseMapping(mapping.Database); err != nil {
			return fmt.Errorf("mapping %s is invalid: %w", mapping.Name, err)
		}
		byName[mapping.Name] = mapping
	}
	seenRules := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if !validIdentifier(rule.Name) || seenRules[rule.Name] {
			return errors.New("rule names must be unique simple identifiers")
		}
		seenRules[rule.Name] = true
		mapping, exists := byName[rule.Mapping]
		if !exists {
			return fmt.Errorf("rule %s references an unknown mapping", rule.Name)
		}
		switch rule.Kind {
		case RecordCountRule:
			if rule.ExpectedCount < 0 {
				return fmt.Errorf("rule %s expected count must not be negative", rule.Name)
			}
		case MonetaryTotalRule:
			if _, err := decimalRat(rule.ExpectedTotal); err != nil {
				return fmt.Errorf("rule %s expected total is not a valid decimal", rule.Name)
			}
			sourceFound, targetFound := false, false
			for _, column := range mapping.Database.Mapping.Columns {
				if column.Source == rule.SourceColumn && column.Kind == DecimalValue {
					sourceFound = true
				}
				if column.Target == rule.TargetColumn && column.Kind == DecimalValue {
					targetFound = true
				}
			}
			if !sourceFound || !targetFound {
				return fmt.Errorf("rule %s must reference mapped decimal columns", rule.Name)
			}
		default:
			return fmt.Errorf("rule %s has unsupported type %q", rule.Name, rule.Kind)
		}
	}
	return nil
}

type decimalSum struct {
	total *big.Rat
	scale int
}

func (s *decimalSum) add(value string) error {
	valueRat, err := decimalRat(value)
	if err != nil {
		return fmt.Errorf("%w: invalid value in monetary aggregate", ErrInvalidRecord)
	}
	s.total.Add(s.total, valueRat)
	if point := strings.IndexByte(value, '.'); point >= 0 && len(value)-point-1 > s.scale {
		s.scale = len(value) - point - 1
	}
	return nil
}

func (s *decimalSum) string() string { return s.total.FloatString(s.scale) }

type aggregateStream struct {
	stream Stream
	count  int64
	sums   map[int]*decimalSum
}

func (s *aggregateStream) Next(ctx context.Context) (Record, bool, error) {
	record, ok, err := s.stream.Next(ctx)
	if err != nil || !ok {
		return record, ok, err
	}
	s.count++
	for index, sum := range s.sums {
		value := record.Values[index]
		if value.Null {
			return Record{}, false, ErrNullAggregate
		}
		if err := sum.add(value.Text); err != nil {
			return Record{}, false, err
		}
	}
	return record, true, nil
}

type mappingAggregates struct {
	source map[string]*decimalSum
	target map[string]*decimalSum
}

func verifyMapping(ctx context.Context, mapping VerificationMapping, rules []BusinessRule, options CompareOptions) (result MappingVerification, aggregates mappingAggregates, resultErr error) {
	result.Name = mapping.Name
	source, target, err := openDatabasePair(ctx, mapping.Database)
	if err != nil {
		return result, aggregates, err
	}
	defer func() {
		closeErr := errors.Join(target.close(), source.close())
		if closeErr != nil {
			result.Complete = false
			resultErr = errors.Join(resultErr, closeErr)
		}
	}()
	sourceSums, targetSums := map[int]*decimalSum{}, map[int]*decimalSum{}
	aggregates.source, aggregates.target = map[string]*decimalSum{}, map[string]*decimalSum{}
	for _, rule := range rules {
		if rule.Mapping != mapping.Name || rule.Kind != MonetaryTotalRule {
			continue
		}
		sourceIndex := mappedColumnIndex(mapping.Database.Mapping.Columns, rule.SourceColumn, true)
		targetIndex := mappedColumnIndex(mapping.Database.Mapping.Columns, rule.TargetColumn, false)
		if sourceSums[sourceIndex] == nil {
			sourceSums[sourceIndex] = &decimalSum{total: new(big.Rat)}
		}
		if targetSums[targetIndex] == nil {
			targetSums[targetIndex] = &decimalSum{total: new(big.Rat)}
		}
		aggregates.source[rule.Name] = sourceSums[sourceIndex]
		aggregates.target[rule.Name] = targetSums[targetIndex]
	}
	sourceObserved := &aggregateStream{stream: source, sums: sourceSums}
	targetObserved := &aggregateStream{stream: target, sums: targetSums}
	result.Comparison, resultErr = CompareWithOptions(ctx, sourceObserved, targetObserved, options)
	result.SourceCount, result.TargetCount = sourceObserved.count, targetObserved.count
	if resultErr != nil {
		return result, aggregates, resultErr
	}
	result.Complete = true
	return result, aggregates, nil
}

func mappedColumnIndex(columns []ColumnMapping, name string, source bool) int {
	for i, column := range columns {
		if source && column.Source == name {
			return i
		}
		if !source && column.Target == name {
			return i
		}
	}
	return -1
}

func evaluateRule(rule BusinessRule, mapping MappingVerification, aggregates mappingAggregates) (RuleResult, error) {
	result := RuleResult{Name: rule.Name, Kind: rule.Kind, Mapping: rule.Mapping, SourceCount: mapping.SourceCount, TargetCount: mapping.TargetCount}
	switch rule.Kind {
	case RecordCountRule:
		result.ExpectedCount = rule.ExpectedCount
		result.Passed = mapping.SourceCount == rule.ExpectedCount && mapping.TargetCount == rule.ExpectedCount
	case MonetaryTotalRule:
		sourceSum, targetSum := aggregates.source[rule.Name], aggregates.target[rule.Name]
		if sourceSum == nil || targetSum == nil {
			return RuleResult{}, errors.New("monetary aggregate was not calculated")
		}
		result.ExpectedTotal, result.SourceTotal, result.TargetTotal = rule.ExpectedTotal, sourceSum.string(), targetSum.string()
		expected, _ := decimalRat(rule.ExpectedTotal)
		sourceTotal, _ := decimalRat(result.SourceTotal)
		targetTotal, _ := decimalRat(result.TargetTotal)
		result.Passed = sourceTotal.Cmp(expected) == 0 && targetTotal.Cmp(expected) == 0
	}
	return result, nil
}
