package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ig "github.com/sakib-maho/ikoguard"
)

func TestCLICommandsAndInitPermissions(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run(context.Background(), []string{"version"}, &stdout, &stderr, nil); code != 0 || !strings.Contains(stdout.String(), Version) {
		t.Fatalf("version: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	path := filepath.Join(t.TempDir(), "migration.yaml")
	stdout.Reset()
	if code := run(context.Background(), []string{"init", "--config", path}, &stdout, &stderr, nil); code != 0 {
		t.Fatalf("init failed: %s", stderr.String())
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config mode = %o, want 600", info.Mode().Perm())
	}
	if code := run(context.Background(), []string{"init", "--config", path}, io.Discard, io.Discard, nil); code != exitFailure {
		t.Fatalf("init overwrote existing file, code=%d", code)
	}
	if code := run(context.Background(), []string{"validate", "--config", path}, io.Discard, io.Discard, nil); code != exitSuccess {
		t.Fatalf("validate returned %d", code)
	}
}

func TestResolveVersionPrefersLinkerValueThenModuleVersion(t *testing.T) {
	tests := []struct {
		name, linked, module, want string
	}{
		{name: "release linker value", linked: "1.0.0", module: "(devel)", want: "1.0.0"},
		{name: "go install module version", linked: "dev", module: "v1.0.0", want: "v1.0.0"},
		{name: "development source", linked: "dev", module: "(devel)", want: "dev"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := resolveVersion(test.linked, test.module); got != test.want {
				t.Fatalf("resolveVersion(%q, %q) = %q, want %q", test.linked, test.module, got, test.want)
			}
		})
	}
}

func TestReportRedactsMonetaryValuesAndKeepsZeroCounts(t *testing.T) {
	report := ig.VerificationReport{Complete: true, Equal: false, Rules: []ig.RuleResult{
		{Name: "empty", Kind: ig.RecordCountRule, Passed: true},
		{Name: "money", Kind: ig.MonetaryTotalRule, ExpectedTotal: "secret-total", SourceTotal: "secret-source", TargetTotal: "secret-target"},
	}}
	data, err := renderReport(report, "json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret-") {
		t.Fatalf("report contains sensitive values: %s", data)
	}
	var decoded struct {
		SchemaVersion string           `json:"schema_version"`
		Consistent    bool             `json:"consistent"`
		Rules         []map[string]any `json:"rules"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.SchemaVersion != reportSchemaVersion || decoded.Consistent || decoded.Rules[0]["expected_count"] != float64(0) {
		t.Fatalf("unexpected safe report: %s", data)
	}
}

func TestIncompleteVerificationUsesFailureExit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	code := runVerify(ctx, []string{"--config", "../../examples/migration.yaml", "--output", "-"}, io.Discard, io.Discard, func(name string) (string, bool) {
		if name == "IKOGUARD_MYSQL_DSN" {
			return "invalid", true
		}
		return "invalid", true
	})
	if code != exitFailure {
		t.Fatalf("incomplete verification returned exit %d", code)
	}
}

func TestWriteNewFileDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := writeNewFile(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := writeNewFile(path, []byte("second")); err == nil {
		t.Fatal("writeNewFile overwrote existing file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first" {
		t.Fatalf("file contents = %q", data)
	}
}

func TestCLIIntegrationExamples(t *testing.T) {
	mysqlDSN, mysqlOK := os.LookupEnv("IKOGUARD_MYSQL_DSN")
	postgresDSN, postgresOK := os.LookupEnv("IKOGUARD_POSTGRES_DSN")
	if !mysqlOK || !postgresOK {
		t.Skip("database fixture environment is not configured")
	}
	lookup := func(name string) (string, bool) {
		switch name {
		case "IKOGUARD_MYSQL_DSN":
			return mysqlDSN, true
		case "IKOGUARD_POSTGRES_DSN":
			return postgresDSN, true
		default:
			return "", false
		}
	}
	for _, test := range []struct {
		file string
		want int
	}{{"migration.yaml", exitSuccess}, {"migration-failing.yaml", exitInconsistent}} {
		t.Run(test.file, func(t *testing.T) {
			var stdout, stderr strings.Builder
			code := run(context.Background(), []string{"verify", "--config", filepath.Join("../../examples", test.file), "--format", "json"}, &stdout, &stderr, lookup)
			if code != test.want {
				t.Fatalf("exit=%d want=%d report=%s stderr=%s", code, test.want, stdout.String(), stderr.String())
			}
			var report safeReport
			if err := json.Unmarshal([]byte(stdout.String()), &report); err != nil {
				t.Fatal(err)
			}
			if !report.Complete || report.Consistent != (test.want == exitSuccess) {
				t.Fatalf("unexpected report state: %+v", report)
			}
			if strings.Contains(stdout.String(), "9007199254740993") || strings.Contains(stdout.String(), "山田") {
				t.Fatalf("report disclosed fixture values: %s", stdout.String())
			}
		})
	}
}
