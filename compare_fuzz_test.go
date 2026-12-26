package ikoguard

import (
	"context"
	"math/big"
	"strconv"
	"testing"
)

func FuzzCompareIdenticalNumericRecords(f *testing.F) {
	f.Add([]byte{0, 1, 1, 2, 255})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, input []byte) {
		if len(input) > 128 {
			input = input[:128]
		}
		seen := make(map[byte]struct{}, len(input))
		records := make([]Record, 0, len(input))
		for _, key := range input {
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			records = append(records, Record{Key: strconv.Itoa(int(key)), NumericKey: true, Values: []Value{Decimal(strconv.Itoa(int(key)) + ".125")}})
		}
		for i := 1; i < len(records); i++ {
			for j := i; j > 0 && numericKeyGreater(records[j-1].Key, records[j].Key); j-- {
				records[j], records[j-1] = records[j-1], records[j]
			}
		}
		source := &SliceStream{Records: records}
		target := &SliceStream{Records: append([]Record(nil), records...)}
		report, err := Compare(context.Background(), source, target)
		if err != nil {
			t.Fatalf("identical ordered streams failed: %v", err)
		}
		if !report.Equal() {
			t.Fatalf("identical streams reported discrepancies: %+v", report.Counts)
		}
	})
}

func FuzzNumericKeyComparison(f *testing.F) {
	f.Add("-10", "2")
	f.Add("000", "0")
	f.Add("999999999999999999999999", "1000000000000000000000000")
	f.Fuzz(func(t *testing.T, left, right string) {
		if len(left) > 256 || len(right) > 256 {
			t.Skip()
		}
		leftInt, leftOK := new(big.Int).SetString(left, 10)
		rightInt, rightOK := new(big.Int).SetString(right, 10)
		order, err := compareKeys(Record{Key: left, NumericKey: true}, Record{Key: right, NumericKey: true})
		if !leftOK || !rightOK {
			if err == nil {
				t.Fatal("invalid integer key accepted")
			}
			return
		}
		if err != nil || order != leftInt.Cmp(rightInt) {
			t.Fatalf("compareKeys(%q,%q) = %d, %v", left, right, order, err)
		}
	})
}

func FuzzDecimalComparison(f *testing.F) {
	f.Add("+001.250", "1.25")
	f.Add("0.", "0.0")
	f.Add("1e3", "1000")
	f.Fuzz(func(t *testing.T, left, right string) {
		if len(left) > 256 || len(right) > 256 {
			t.Skip()
		}
		leftRat, leftErr := decimalRat(left)
		rightRat, rightErr := decimalRat(right)
		if leftErr == nil && rightErr == nil {
			forward := valuesEqual([]Value{Decimal(left)}, []Value{Decimal(right)})
			reverse := valuesEqual([]Value{Decimal(right)}, []Value{Decimal(left)})
			if forward != reverse || forward != (leftRat.Cmp(rightRat) == 0) {
				t.Fatalf("decimal equality is not symmetric/exact for %q and %q", left, right)
			}
		}
	})
}

func numericKeyGreater(left, right string) bool {
	leftInt, _ := new(big.Int).SetString(left, 10)
	rightInt, _ := new(big.Int).SetString(right, 10)
	return leftInt.Cmp(rightInt) > 0
}

func FuzzBooleanNormalization(f *testing.F) {
	for _, seed := range []string{"1", "0", "true", "false", "", "2", "-1", "TRUE", "t", " 1", "\x01"} {
		f.Add(seed)
	}
	accepted := map[Dialect]map[string]bool{
		MySQL:      {"1": true, "0": false},
		PostgreSQL: {"true": true, "false": false},
	}
	f.Fuzz(func(t *testing.T, input string) {
		for dialect, values := range accepted {
			want, ok := values[input]
			got, err := normalizeBoolean(dialect, input)
			if !ok {
				if err == nil || got != "" {
					t.Fatalf("%s accepted unsupported boolean %q as %q", dialect, input, got)
				}
				if err.Error() != "unsupported boolean text" {
					t.Fatalf("error is not the fixed message: %q", err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s rejected %q: %v", dialect, input, err)
			}
			value := Value{Kind: BooleanValue, Text: got}
			if err := validateValues([]Value{value}); err != nil {
				t.Fatalf("normalized value is not canonical: %v", err)
			}
			if !valuesEqual([]Value{value}, []Value{Boolean(want)}) || valuesEqual([]Value{value}, []Value{Boolean(!want)}) {
				t.Fatalf("%s value %q compared incorrectly", dialect, input)
			}
		}
	})
}
