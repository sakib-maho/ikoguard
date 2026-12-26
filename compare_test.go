package ikoguard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func stream(records ...Record) *SliceStream { return &SliceStream{Records: records} }

func TestCompareClassifiesRecords(t *testing.T) {
	report, err := Compare(context.Background(),
		stream(Record{Key: "a", Values: []Value{String("same")}}, Record{Key: "b", Values: []Value{String("old")}}, Record{Key: "d", Values: []Value{String("only-source")}}),
		stream(Record{Key: "a", Values: []Value{String("same")}}, Record{Key: "b", Values: []Value{String("new")}}, Record{Key: "c", Values: []Value{String("only-target")}}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{
		{Kind: Changed, Key: "b", SourceValues: []Value{String("old")}, TargetValues: []Value{String("new")}},
		{Kind: Unexpected, Key: "c"},
		{Kind: Missing, Key: "d"},
	}
	if !reflect.DeepEqual(report.Findings, want) {
		t.Fatalf("findings = %#v, want %#v", report.Findings, want)
	}
	if report.Counts != (FindingCounts{Missing: 1, Unexpected: 1, Changed: 1, Total: 3}) {
		t.Fatalf("counts = %#v", report.Counts)
	}
}

func TestCompareDetectsDuplicatesOnBothSides(t *testing.T) {
	report, err := Compare(context.Background(),
		stream(Record{Key: "a"}, Record{Key: "a"}, Record{Key: "b"}),
		stream(Record{Key: "a"}, Record{Key: "b"}, Record{Key: "b"}, Record{Key: "b"}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{{Kind: Duplicate, Key: "a", Side: "source", DuplicateCount: 1}, {Kind: Duplicate, Key: "b", Side: "target", DuplicateCount: 2}}
	if !reflect.DeepEqual(report.Findings, want) {
		t.Fatalf("findings = %#v, want %#v", report.Findings, want)
	}
	if report.Counts.Duplicate != 3 || report.Counts.Total != 3 {
		t.Fatalf("counts = %#v", report.Counts)
	}
}

func TestCompareUsesNumericKeyOrder(t *testing.T) {
	report, err := Compare(context.Background(),
		stream(Record{Key: "2", NumericKey: true}, Record{Key: "10", NumericKey: true}),
		stream(Record{Key: "2", NumericKey: true}, Record{Key: "10", NumericKey: true}),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Equal() {
		t.Fatalf("report = %#v", report)
	}
}

func TestCompareExactDecimalsNullsAndTimestamps(t *testing.T) {
	left := []Value{Decimal("9007199254740993.1000"), NullValue(StringValue), Timestamp("2025-02-03T04:05:06Z")}
	right := []Value{Decimal("9007199254740993.1"), NullValue(StringValue), Timestamp("2025-02-03T13:05:06+09:00")}
	report, err := Compare(context.Background(), stream(Record{Key: "1", Values: left}), stream(Record{Key: "1", Values: right}))
	if err != nil {
		t.Fatal(err)
	}
	if !report.Equal() {
		t.Fatalf("report = %#v", report)
	}
	changed, err := Compare(context.Background(), stream(Record{Key: "1", Values: []Value{NullValue(StringValue)}}), stream(Record{Key: "1", Values: []Value{String("")}}))
	if err != nil {
		t.Fatal(err)
	}
	if changed.Counts.Changed != 1 {
		t.Fatalf("counts = %#v", changed.Counts)
	}
	precision, err := Compare(context.Background(), stream(Record{Key: "1", Values: []Value{Decimal("9007199254740992")}}), stream(Record{Key: "1", Values: []Value{Decimal("9007199254740993")}}))
	if err != nil {
		t.Fatal(err)
	}
	if precision.Counts.Changed != 1 {
		t.Fatalf("large exact decimal comparison = %#v", precision)
	}
}

func TestCompareCapsFindingsAndCountsAll(t *testing.T) {
	var source, target []Record
	for i := 1; i <= 25; i++ {
		source = append(source, Record{Key: fmt.Sprintf("%03d", i)})
		target = append(target, Record{Key: fmt.Sprintf("%03d", i+100)})
	}
	report, err := CompareWithOptions(context.Background(), stream(source...), stream(target...), CompareOptions{MaxFindings: 7})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 7 || report.Counts.Missing != 25 || report.Counts.Unexpected != 25 || report.Counts.Total != 50 || !report.Truncated {
		t.Fatalf("report = %#v", report)
	}
}

func TestReportJSONPreservesEmptyAndNullValues(t *testing.T) {
	report := Report{Findings: []Finding{{Kind: Changed, Key: "1", SourceValues: []Value{String("")}, TargetValues: []Value{NullValue(StringValue)}}}}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"text":""`) || !strings.Contains(string(encoded), `"null":true`) {
		t.Fatalf("JSON lost empty or NULL values: %s", encoded)
	}
}

func TestCompareRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name           string
		source, target Stream
		want           error
	}{
		{"nil source", nil, stream(), nil},
		{"nil target", stream(), nil, nil},
		{"empty source key", stream(Record{}), stream(), ErrInvalidRecord},
		{"invalid decimal", stream(Record{Key: "a", Values: []Value{Decimal("NaN")}}), stream(), ErrInvalidRecord},
		{"source descending", stream(Record{Key: "b"}, Record{Key: "a"}), stream(), ErrUnsortedStream},
		{"target descending", stream(), stream(Record{Key: "b"}, Record{Key: "a"}), ErrUnsortedStream},
		{"invalid numeric key", stream(Record{Key: "1.2", NumericKey: true}), stream(), ErrInvalidRecord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compare(context.Background(), tt.source, tt.target)
			if err == nil {
				t.Fatal("expected error")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want wrapping %v", err, tt.want)
			}
		})
	}
}

func TestCompareCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Compare(ctx, stream(Record{Key: "a"}), stream(Record{Key: "a"}))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

type cancelAfterRecord struct {
	cancel context.CancelFunc
	sent   bool
}

func (s *cancelAfterRecord) Next(context.Context) (Record, bool, error) {
	if s.sent {
		return Record{}, false, nil
	}
	s.sent = true
	s.cancel()
	return Record{Key: "1"}, true, nil
}

func TestCompareCancellationDuringRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, err := Compare(ctx, &cancelAfterRecord{cancel: cancel}, stream(Record{Key: "1"}))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

type failingStream struct{ err error }

func (s failingStream) Next(context.Context) (Record, bool, error) { return Record{}, false, s.err }

func TestCompareReturnsStreamError(t *testing.T) {
	want := errors.New("reader failed")
	_, err := Compare(context.Background(), failingStream{err: want}, stream())
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped %v", err, want)
	}
}

func TestCompareRejectsNilContext(t *testing.T) {
	if _, err := Compare(nilContext(), stream(), stream()); err == nil {
		t.Fatal("expected nil context error")
	}
}
func nilContext() context.Context { return nil }

func TestLargeOrderedSyntheticStreams(t *testing.T) {
	const count = 100_000
	report, err := CompareWithOptions(context.Background(), &generatedStream{count: count, value: "source"}, &generatedStream{count: count, value: "target"}, CompareOptions{MaxFindings: 10})
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Changed != count || report.Counts.Total != count || len(report.Findings) != 10 || !report.Truncated {
		t.Fatalf("report counts or cap are incorrect: %#v", report)
	}
}

type generatedStream struct {
	count, index int
	value        string
}

func (s *generatedStream) Next(ctx context.Context) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	if s.index >= s.count {
		return Record{}, false, nil
	}
	item := Record{Key: fmt.Sprintf("%09d", s.index), Values: []Value{String(s.value)}}
	s.index++
	return item, true, nil
}

func TestCompareBooleansAndNulls(t *testing.T) {
	null := NullValue(BooleanValue)
	tests := []struct {
		name           string
		source, target Value
		equal          bool
	}{
		{"true equals true", Boolean(true), Boolean(true), true},
		{"false equals false", Boolean(false), Boolean(false), true},
		{"true differs from false", Boolean(true), Boolean(false), false},
		{"NULL equals NULL", null, null, true},
		{"NULL differs from false", null, Boolean(false), false},
		{"NULL differs from true", Boolean(true), null, false},
		{"string is not coerced", String("true"), Boolean(true), false},
		{"decimal is not coerced", Decimal("1"), Boolean(true), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := Compare(context.Background(), stream(Record{Key: "1", Values: []Value{tt.source}}), stream(Record{Key: "1", Values: []Value{tt.target}}))
			if err != nil {
				t.Fatal(err)
			}
			if report.Equal() != tt.equal {
				t.Fatalf("equal = %v, want %v", report.Equal(), tt.equal)
			}
		})
	}
}

func TestCompareRejectsNonCanonicalBooleans(t *testing.T) {
	for _, text := range []string{"", "1", "0", "t", "f", "TRUE", "False", " true", "true ", "yes", "2"} {
		record := Record{Key: "1", Values: []Value{{Kind: BooleanValue, Text: text}}}
		if _, err := Compare(context.Background(), stream(record), stream(record)); !errors.Is(err, ErrInvalidRecord) {
			t.Errorf("text %q: error = %v, want ErrInvalidRecord", text, err)
		}
	}
}
