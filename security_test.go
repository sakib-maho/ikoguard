package ikoguard

import (
	"context"
	"strings"
	"testing"
)

func TestComparisonErrorsDoNotExposeRecordData(t *testing.T) {
	const secret = "CUSTOMER_PRIVATE_VALUE_83f2"
	tests := []struct {
		name   string
		source []Record
	}{
		{name: "invalid decimal", source: []Record{{Key: "1", Values: []Value{Decimal(secret)}}}},
		{name: "invalid boolean", source: []Record{{Key: "1", Values: []Value{{Kind: BooleanValue, Text: secret}}}}},
		{name: "unsorted keys", source: []Record{{Key: "2", NumericKey: true}, {Key: "1", NumericKey: true, Values: []Value{String(secret)}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Compare(context.Background(), &SliceStream{Records: test.source}, &SliceStream{})
			if err == nil {
				t.Fatal("Compare unexpectedly succeeded")
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("error disclosed record data: %q", err)
			}
		})
	}
}
