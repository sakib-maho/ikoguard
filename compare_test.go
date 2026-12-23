package ikoguard

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func stream(records ...Record) *SliceStream { return &SliceStream{Records: records} }

func TestCompareClassifiesRecords(t *testing.T) {
	report, err := Compare(context.Background(),
		stream(Record{Key: "a", Values: []string{"same"}}, Record{Key: "b", Values: []string{"old"}}, Record{Key: "d", Values: []string{"only-source"}}),
		stream(Record{Key: "a", Values: []string{"same"}}, Record{Key: "b", Values: []string{"new"}}, Record{Key: "c", Values: []string{"only-target"}}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []Finding{
		{Kind: Changed, Key: "b", SourceValues: []string{"old"}, TargetValues: []string{"new"}},
		{Kind: Unexpected, Key: "c"},
		{Kind: Missing, Key: "d"},
	}
	if !reflect.DeepEqual(report.Findings, want) {
		t.Fatalf("findings = %#v, want %#v", report.Findings, want)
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
	want := []Finding{{Kind: Duplicate, Key: "a"}, {Kind: Duplicate, Key: "b"}}
	if !reflect.DeepEqual(report.Findings, want) {
		t.Fatalf("findings = %#v, want %#v", report.Findings, want)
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
		{"source descending", stream(Record{Key: "b"}, Record{Key: "a"}), stream(), ErrUnsortedStream},
		{"target descending", stream(), stream(Record{Key: "b"}, Record{Key: "a"}), ErrUnsortedStream},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compare(context.Background(), tt.source, tt.target)
			if err == nil {
				t.Fatal("expected error")
			}
			if tt.want == ErrInvalidRecord || tt.want == ErrUnsortedStream {
				if !errors.Is(err, tt.want) {
					t.Fatalf("error = %v, want wrapping %v", err, tt.want)
				}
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

type failingStream struct{ err error }

func (s failingStream) Next(context.Context) (Record, bool, error) { return Record{}, false, s.err }

func TestCompareReturnsStreamError(t *testing.T) {
	want := errors.New("reader failed")
	_, err := Compare(context.Background(), failingStream{err: want}, stream())
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped %v", err, want)
	}
}

func TestCompareFindingsAreNotEqual(t *testing.T) {
	report, err := Compare(context.Background(), stream(Record{Key: "a"}), stream())
	if err != nil {
		t.Fatal(err)
	}
	if report.Equal() {
		t.Fatal("report.Equal() = true for a missing record")
	}
}

func TestCompareRejectsNilContext(t *testing.T) {
	if _, err := Compare(nilContext(), stream(), stream()); err == nil {
		t.Fatal("expected nil context error")
	}
}

func nilContext() context.Context { return nil }
