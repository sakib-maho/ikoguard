package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigExamples(t *testing.T) {
	for _, path := range []string{"../../examples/migration.yaml", "../../examples/migration-failing.yaml"} {
		if _, err := loadConfig(path); err != nil {
			t.Errorf("loadConfig(%q): %v", path, err)
		}
	}
}

func TestLoadConfigRejectsUnknownFieldsAndExtraDocuments(t *testing.T) {
	tests := map[string]string{
		"unknown":  "version: 1\nunknown: true\n",
		"multiple": "version: 1\n---\nversion: 1\n",
	}
	for name, contents := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "migration.yaml")
			if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfig(path); err == nil {
				t.Fatal("loadConfig unexpectedly accepted invalid YAML")
			}
		})
	}
}

func TestLoadConfigRejectsMissingCountAndUnsafeEnvironmentName(t *testing.T) {
	base, err := os.ReadFile("../../examples/migration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]string{
		"missing expected count": strings.Replace(string(base), "    expected_count: 3\n", "", 1),
		"unsafe env name":        strings.Replace(string(base), "IKOGUARD_MYSQL_DSN", "mysql-password", 1),
	}
	for name, contents := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "migration.yaml")
			if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := loadConfig(path); err == nil {
				t.Fatal("loadConfig unexpectedly accepted invalid config")
			}
		})
	}
}

func TestMalformedYAMLErrorDoesNotRevealScalarContent(t *testing.T) {
	secret := "IKOGUARD_MALFORMED_SECRET_DSN_7f91"
	_, err := parseConfig([]byte("version: 1\nsource: [\"" + secret))
	if err == nil {
		t.Fatal("parseConfig accepted malformed YAML")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("config error disclosed malformed scalar: %q", err)
	}
}

func FuzzParseConfig(f *testing.F) {
	valid, err := os.ReadFile("../../examples/migration.yaml")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(valid)
	f.Add([]byte("version: 1\nsource: [\"IKOGUARD_FUZZ_SECRET"))
	f.Add([]byte("version: 1\nunknown: value\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 4096 {
			t.Skip()
		}
		_, _ = parseConfig(data)
	})
}

func TestVerificationPlanRequiresCredentialsOnlyForVerify(t *testing.T) {
	config, err := loadConfig("../../examples/migration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	if _, _, _, err := verificationPlan(config, func(name string) (string, bool) { value, ok := values[name]; return value, ok }); err == nil {
		t.Fatal("verificationPlan accepted missing credentials")
	}
}

func TestConfigBooleanColumnType(t *testing.T) {
	base, err := os.ReadFile("../../examples/migration.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const column = "{source: state, target: status, type: string}"
	if !strings.Contains(string(base), column) {
		t.Fatal("example no longer contains the column this test replaces")
	}
	for kind, valid := range map[string]bool{"boolean": true, "bool": false, "Boolean": false} {
		data := strings.Replace(string(base), column, "{source: state, target: status, type: "+kind+"}", 1)
		if _, err := parseConfig([]byte(data)); (err == nil) != valid {
			t.Errorf("type %q: error = %v, want valid %v", kind, err, valid)
		}
	}
	total := strings.Replace(string(base), "{source: amount, target: total, type: decimal}", "{source: amount, target: total, type: boolean}", 1)
	if _, err := parseConfig([]byte(total)); err == nil || !strings.Contains(err.Error(), "decimal columns") {
		t.Errorf("monetary total over boolean column: error = %v", err)
	}
}
