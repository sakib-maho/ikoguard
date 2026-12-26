package ikoguard

import (
	"strings"
	"testing"
)

func TestNormalizeBooleanAcceptsOnlyDialectValues(t *testing.T) {
	accepted := map[Dialect]map[string]string{
		MySQL:      {"1": "true", "0": "false"},
		PostgreSQL: {"true": "true", "false": "false"},
	}
	inputs := []string{"1", "0", "true", "false", "", "2", "-1", "+1", "01", "1.0", "t", "f", "TRUE", "False", " 1", "1 ", "true\n", "yes", "no", "Y", "N", "on", "off", "\x00", "\x01", "\uff11"}
	for dialect, values := range accepted {
		for _, input := range inputs {
			got, err := normalizeBoolean(dialect, input)
			want, ok := values[input]
			if (err == nil) != ok || got != want {
				t.Errorf("normalizeBoolean(%s, %q) = %q, %v; want %q, accepted %v", dialect, input, got, err, want, ok)
			}
		}
	}
	if _, err := normalizeBoolean("oracle", "1"); err == nil {
		t.Error("unknown dialect accepted")
	}
}

func TestNormalizeBooleanErrorDoesNotExposeValue(t *testing.T) {
	const secret = "CUSTOMER_PRIVATE_VALUE_83f2"
	for _, dialect := range []Dialect{MySQL, PostgreSQL} {
		_, err := normalizeBoolean(dialect, secret)
		if err == nil {
			t.Fatalf("%s accepted invalid boolean", dialect)
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error disclosed value: %q", err)
		}
	}
}
