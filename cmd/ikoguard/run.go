package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	ig "github.com/sakib-maho/ikoguard"
)

const (
	exitSuccess      = 0
	exitInconsistent = 1
	exitFailure      = 2
)

const initialConfig = "version: 1\nconnection_timeout: 10s\nmax_findings: 1000\nsource:\n  dialect: mysql\n  dsn_env: IKOGUARD_MYSQL_DSN\n  timezone: UTC\ntarget:\n  dialect: postgresql\n  dsn_env: IKOGUARD_POSTGRES_DSN\n  timezone: UTC\nmappings:\n  - name: customers\n    source:\n      schema: legacy\n      table: customers\n      key: customer_id\n    target:\n      schema: modern\n      table: customers\n      key: id\n    columns:\n      - source: full_name\n        target: display_name\n        type: string\n      - source: state\n        target: status\n        type: string\nrules:\n  - name: customer_count\n    type: record_count\n    mapping: customers\n    expected_count: 3\n"

func run(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	if len(args) == 0 {
		_, _ = fmt.Fprintln(stderr, "usage: ikoguard <init|validate|verify|version> [options]")
		return exitFailure
	}
	switch args[0] {
	case "version":
		if len(args) != 1 {
			_, _ = fmt.Fprintln(stderr, "version accepts no options")
			return exitFailure
		}
		_, _ = fmt.Fprintf(stdout, "ikoguard %s\n", effectiveVersion())
		return exitSuccess
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "verify":
		return runVerify(ctx, args[1:], stdout, stderr, lookupEnv)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		return exitFailure
	}
}

func runInit(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "migration.yaml", "configuration file to create")
	if err := flags.Parse(args); err != nil {
		return exitFailure
	}
	if flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "init accepts no positional arguments")
		return exitFailure
	}
	if err := writeNewFile(*path, []byte(initialConfig)); err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard init: %v\n", err)
		return exitFailure
	}
	_, _ = fmt.Fprintf(stdout, "Created %s with mode 0600. Set the configured DSN environment variables before verification.\n", *path)
	return exitSuccess
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "", "migration configuration YAML")
	if err := flags.Parse(args); err != nil {
		return exitFailure
	}
	if flags.NArg() != 0 || *path == "" {
		_, _ = fmt.Fprintln(stderr, "usage: ikoguard validate --config migration.yaml")
		return exitFailure
	}
	config, err := loadConfig(*path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard validate: %v\n", err)
		return exitFailure
	}
	_, _ = fmt.Fprintf(stdout, "Configuration valid: %d mappings, %d rules.\n", len(config.Mappings), len(config.Rules))
	return exitSuccess
}

func runVerify(ctx context.Context, args []string, stdout, stderr io.Writer, lookupEnv func(string) (string, bool)) int {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "", "migration configuration YAML")
	format := flags.String("format", "text", "report format: text or json")
	output := flags.String("output", "-", "report destination; '-' writes to stdout and files are created without overwrite")
	if err := flags.Parse(args); err != nil {
		return exitFailure
	}
	if flags.NArg() != 0 || *path == "" {
		_, _ = fmt.Fprintln(stderr, "usage: ikoguard verify --config migration.yaml [--format text|json] [--output path]")
		return exitFailure
	}
	if *format != "text" && *format != "json" {
		_, _ = fmt.Fprintln(stderr, "format must be text or json")
		return exitFailure
	}
	config, err := loadConfig(*path)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard verify: %v\n", err)
		return exitFailure
	}
	mappings, rules, options, err := verificationPlan(config, lookupEnv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard verify: %v\n", err)
		return exitFailure
	}
	report, verifyErr := ig.VerifyDatabases(ctx, mappings, rules, options)
	data, err := renderReport(report, *format)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard verify: render report failed: %v\n", err)
		return exitFailure
	}
	if *output == "-" {
		if _, err := stdout.Write(data); err != nil {
			_, _ = fmt.Fprintf(stderr, "ikoguard verify: write report failed: %v\n", err)
			return exitFailure
		}
	} else if err := writeNewFile(*output, data); err != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard verify: write report failed: %v\n", err)
		return exitFailure
	}
	if verifyErr != nil {
		_, _ = fmt.Fprintf(stderr, "ikoguard verify: verification incomplete: %v\n", verifyErr)
		return exitFailure
	}
	if !report.Complete {
		_, _ = fmt.Fprintln(stderr, "ikoguard verify: verification incomplete")
		return exitFailure
	}
	if !report.Equal {
		return exitInconsistent
	}
	return exitSuccess
}

func writeNewFile(path string, data []byte) (resultErr error) {
	if strings.TrimSpace(path) == "" {
		return errors.New("output path must not be empty")
	}
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".ikoguard-report-*")
	if err != nil {
		return fmt.Errorf("create temporary report: %w", err)
	}
	temporaryName := temporary.Name()
	defer func() {
		if err := os.Remove(temporaryName); err != nil && !errors.Is(err, os.ErrNotExist) {
			resultErr = errors.Join(resultErr, errors.New("remove temporary report failed"))
		}
	}()
	if err := temporary.Chmod(0600); err != nil {
		return errors.Join(errors.New("set report permissions failed"), temporary.Close())
	}
	if _, err := temporary.Write(data); err != nil {
		return errors.Join(errors.New("write report failed"), temporary.Close())
	}
	if err := temporary.Sync(); err != nil {
		return errors.Join(errors.New("sync report failed"), temporary.Close())
	}
	if err := temporary.Close(); err != nil {
		return errors.New("close report failed")
	}
	if err := os.Link(temporaryName, path); err != nil {
		return fmt.Errorf("create report without overwriting existing files: %w", err)
	}
	return nil
}
