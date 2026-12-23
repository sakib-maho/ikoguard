package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	ig "github.com/sakib-maho/ikoguard"
	"go.yaml.in/yaml/v3"
)

const maxConfigBytes = 1 << 20

var envNamePattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

type configFile struct {
	Version           int             `yaml:"version"`
	ConnectionTimeout string          `yaml:"connection_timeout"`
	MaxFindings       int             `yaml:"max_findings"`
	Source            endpointConfig  `yaml:"source"`
	Target            endpointConfig  `yaml:"target"`
	Mappings          []mappingConfig `yaml:"mappings"`
	Rules             []ruleConfig    `yaml:"rules"`
}

type endpointConfig struct {
	Dialect  string `yaml:"dialect"`
	DSNEnv   string `yaml:"dsn_env"`
	Timezone string `yaml:"timezone"`
}

type mappingConfig struct {
	Name    string         `yaml:"name"`
	Source  tableConfig    `yaml:"source"`
	Target  tableConfig    `yaml:"target"`
	Columns []columnConfig `yaml:"columns"`
}

type tableConfig struct {
	Schema string `yaml:"schema"`
	Table  string `yaml:"table"`
	Key    string `yaml:"key"`
}

type columnConfig struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
	Type   string `yaml:"type"`
}

type ruleConfig struct {
	Name          string `yaml:"name"`
	Type          string `yaml:"type"`
	Mapping       string `yaml:"mapping"`
	ExpectedCount *int64 `yaml:"expected_count"`
	SourceColumn  string `yaml:"source_column"`
	TargetColumn  string `yaml:"target_column"`
	ExpectedTotal string `yaml:"expected_total"`
}

func loadConfig(path string) (configFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return configFile{}, fmt.Errorf("open config file: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxConfigBytes+1))
	closeErr := file.Close()
	if readErr != nil {
		return configFile{}, errors.New("read config file failed")
	}
	if closeErr != nil {
		return configFile{}, errors.New("close config file failed")
	}
	if len(data) > maxConfigBytes {
		return configFile{}, errors.New("config file exceeds 1 MiB limit")
	}
	return parseConfig(data)
}

func parseConfig(data []byte) (configFile, error) {
	if len(data) > maxConfigBytes {
		return configFile{}, errors.New("config file exceeds 1 MiB limit")
	}
	decoder := yaml.NewDecoder(bytesReader(data))
	decoder.KnownFields(true)
	var config configFile
	if err := decoder.Decode(&config); err != nil {
		// Parser messages can quote malformed scalars, including accidental DSNs.
		return configFile{}, errors.New("decode YAML config failed; check syntax and field names")
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return configFile{}, errors.New("config must contain exactly one YAML document")
		}
		return configFile{}, errors.New("decode trailing YAML document failed")
	}
	if err := validateConfig(config); err != nil {
		return configFile{}, err
	}
	return config, nil
}

func validateConfig(config configFile) error {
	if config.Version != 1 {
		return errors.New("config version must be 1")
	}
	if config.MaxFindings < 0 {
		return errors.New("max_findings must not be negative")
	}
	if config.ConnectionTimeout != "" {
		duration, err := time.ParseDuration(config.ConnectionTimeout)
		if err != nil || duration <= 0 {
			return errors.New("connection_timeout must be a positive Go duration")
		}
	}
	if err := validateEndpoint(config.Source); err != nil {
		return fmt.Errorf("source: %w", err)
	}
	if err := validateEndpoint(config.Target); err != nil {
		return fmt.Errorf("target: %w", err)
	}
	for _, rule := range config.Rules {
		if rule.Type == string(ig.RecordCountRule) && rule.ExpectedCount == nil {
			return fmt.Errorf("rule %s requires expected_count", rule.Name)
		}
	}
	mappings, rules := convertPlan(config, "", "")
	return ig.ValidateVerificationPlan(mappings, rules)
}

func validateEndpoint(endpoint endpointConfig) error {
	if endpoint.Dialect != string(ig.MySQL) && endpoint.Dialect != string(ig.PostgreSQL) {
		return errors.New("dialect must be mysql or postgresql")
	}
	if !envNamePattern.MatchString(endpoint.DSNEnv) {
		return errors.New("dsn_env must be an uppercase environment variable name")
	}
	return nil
}

func verificationPlan(config configFile, lookupEnv func(string) (string, bool)) ([]ig.VerificationMapping, []ig.BusinessRule, ig.CompareOptions, error) {
	if lookupEnv == nil {
		return nil, nil, ig.CompareOptions{}, errors.New("environment lookup is unavailable")
	}
	sourceDSN, ok := lookupEnv(config.Source.DSNEnv)
	if !ok || sourceDSN == "" {
		return nil, nil, ig.CompareOptions{}, fmt.Errorf("required environment variable %s is empty or unset", config.Source.DSNEnv)
	}
	targetDSN, ok := lookupEnv(config.Target.DSNEnv)
	if !ok || targetDSN == "" {
		return nil, nil, ig.CompareOptions{}, fmt.Errorf("required environment variable %s is empty or unset", config.Target.DSNEnv)
	}
	mappings, rules := convertPlan(config, sourceDSN, targetDSN)
	return mappings, rules, ig.CompareOptions{MaxFindings: config.MaxFindings}, nil
}

func convertPlan(config configFile, sourceDSN, targetDSN string) ([]ig.VerificationMapping, []ig.BusinessRule) {
	timeout := 10 * time.Second
	if config.ConnectionTimeout != "" {
		timeout, _ = time.ParseDuration(config.ConnectionTimeout)
	}
	mappings := make([]ig.VerificationMapping, len(config.Mappings))
	for i, mapping := range config.Mappings {
		columns := make([]ig.ColumnMapping, len(mapping.Columns))
		for j, column := range mapping.Columns {
			columns[j] = ig.ColumnMapping{Source: column.Source, Target: column.Target, Kind: ig.ValueKind(column.Type)}
		}
		mappings[i] = ig.VerificationMapping{Name: mapping.Name, Database: ig.DatabaseConfig{
			SourceDialect: ig.Dialect(config.Source.Dialect), SourceDSN: sourceDSN, TargetDialect: ig.Dialect(config.Target.Dialect), TargetDSN: targetDSN,
			Mapping:        ig.DatabaseMapping{SourceSchema: mapping.Source.Schema, SourceTable: mapping.Source.Table, SourceKey: mapping.Source.Key, TargetSchema: mapping.Target.Schema, TargetTable: mapping.Target.Table, TargetKey: mapping.Target.Key, Columns: columns},
			ConnectTimeout: timeout, SourceTimezone: config.Source.Timezone, TargetTimezone: config.Target.Timezone,
		}}
	}
	rules := make([]ig.BusinessRule, len(config.Rules))
	for i, rule := range config.Rules {
		businessRule := ig.BusinessRule{Name: rule.Name, Kind: ig.BusinessRuleKind(rule.Type), Mapping: rule.Mapping, SourceColumn: rule.SourceColumn, TargetColumn: rule.TargetColumn, ExpectedTotal: rule.ExpectedTotal}
		if rule.ExpectedCount != nil {
			businessRule.ExpectedCount = *rule.ExpectedCount
		}
		rules[i] = businessRule
	}
	return mappings, rules
}

// bytesReader avoids exposing a partially decoded config as an os.File buffer.
func bytesReader(data []byte) io.Reader { return bytes.NewReader(data) }
