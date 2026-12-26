// Package ikoguard compares ordered record streams from migration snapshots.
package ikoguard

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"time"
)

var (
	ErrInvalidRecord         = errors.New("invalid record")
	ErrUnsortedStream        = errors.New("stream is not ordered by key")
	ErrUnsupportedPrimaryKey = errors.New("unsupported primary key")
	decimalPattern           = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)$`)
)

// ValueKind defines explicit comparison semantics for a mapped column.
type ValueKind string

const (
	StringValue    ValueKind = "string"
	DecimalValue   ValueKind = "decimal"
	TimestampValue ValueKind = "timestamp"
	BooleanValue   ValueKind = "boolean"
)

// Value stores the textual representation returned by a database adapter.
// Null is represented explicitly; Text is ignored when Null is true.
type Value struct {
	Kind ValueKind `json:"kind"`
	Null bool      `json:"null,omitempty"`
	Text string    `json:"text"`
}

// String creates a non-NULL string value.
func String(text string) Value { return Value{Kind: StringValue, Text: text} }

// Decimal creates a non-NULL exact decimal value.
func Decimal(text string) Value { return Value{Kind: DecimalValue, Text: text} }

// Timestamp creates a non-NULL timestamp value in RFC3339Nano form.
func Timestamp(text string) Value { return Value{Kind: TimestampValue, Text: text} }

// Boolean creates a non-NULL boolean value.
func Boolean(value bool) Value { return Value{Kind: BooleanValue, Text: strconv.FormatBool(value)} }

// NullValue creates an explicit SQL NULL value for the given mapped kind.
func NullValue(kind ValueKind) Value { return Value{Kind: kind, Null: true} }

// Record is one normalized row. NumericKey selects signed arbitrary-precision
// integer key ordering; otherwise keys use bytewise string ordering.
type Record struct {
	Key        string
	NumericKey bool
	Values     []Value
	numericKey *big.Int
}

// Stream emits records in non-decreasing key order. Equal adjacent keys are
// accepted so Compare can report duplicates. It must return
// (zero, false, nil) at end of stream and honor context cancellation.
type Stream interface {
	Next(context.Context) (Record, bool, error)
}

// SliceStream adapts an ordered record slice to Stream.
type SliceStream struct {
	Records []Record
	index   int
}

func (s *SliceStream) Next(ctx context.Context) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	if s.index >= len(s.Records) {
		return Record{}, false, nil
	}
	r := s.Records[s.index]
	s.index++
	return r, true, nil
}

// FindingKind describes a discrepancy between streams.
type FindingKind string

const (
	Missing    FindingKind = "missing"
	Unexpected FindingKind = "unexpected"
	Changed    FindingKind = "changed"
	Duplicate  FindingKind = "duplicate"
)

// Finding identifies a discrepant key. Values are included for changed rows.
type Finding struct {
	Kind           FindingKind `json:"kind"`
	Key            string      `json:"key"`
	Side           string      `json:"side,omitempty"`
	DuplicateCount int64       `json:"duplicate_count,omitempty"`
	SourceValues   []Value     `json:"source_values,omitempty"`
	TargetValues   []Value     `json:"target_values,omitempty"`
}

// FindingCounts preserve exact totals even when findings are capped.
type FindingCounts struct {
	Missing    int64 `json:"missing"`
	Unexpected int64 `json:"unexpected"`
	Changed    int64 `json:"changed"`
	Duplicate  int64 `json:"duplicate"`
	Total      int64 `json:"total"`
}

// Report contains a bounded sample of findings and accurate totals.
type Report struct {
	Findings  []Finding     `json:"findings"`
	Counts    FindingCounts `json:"counts"`
	Truncated bool          `json:"truncated"`
}

// Equal reports whether both streams contain exactly the same unique records.
func (r Report) Equal() bool { return r.Counts.Total == 0 }

// CompareOptions controls report retention. Zero uses DefaultMaxFindings.
type CompareOptions struct{ MaxFindings int }

const DefaultMaxFindings = 1000

type comparator struct {
	report *Report
	max    int
}

func (c comparator) add(f Finding) {
	switch f.Kind {
	case Missing:
		c.report.Counts.Missing++
	case Unexpected:
		c.report.Counts.Unexpected++
	case Changed:
		c.report.Counts.Changed++
	case Duplicate:
		if f.DuplicateCount <= 0 {
			f.DuplicateCount = 1
		}
		c.report.Counts.Duplicate += f.DuplicateCount
	}
	c.report.Counts.Total++
	if f.Kind == Duplicate {
		c.report.Counts.Total += f.DuplicateCount - 1
	}
	if len(c.report.Findings) < c.max {
		c.report.Findings = append(c.report.Findings, f)
	} else {
		c.report.Truncated = true
	}
}

type cursor struct {
	stream  Stream
	name    string
	prev    Record
	started bool
	item    Record
	has     bool
}

func (c *cursor) advance(ctx context.Context) error {
	item, ok, err := c.stream.Next(ctx)
	if err != nil {
		return fmt.Errorf("read %s stream: %w", c.name, err)
	}
	c.has = ok
	if !ok {
		return nil
	}
	if item.Key == "" {
		return fmt.Errorf("%w: %s stream has an empty key", ErrInvalidRecord, c.name)
	}
	if err := validateValues(item.Values); err != nil {
		return fmt.Errorf("%w: %s stream contains an invalid value", ErrInvalidRecord, c.name)
	}
	if item.NumericKey {
		var ok bool
		item.numericKey, ok = new(big.Int).SetString(item.Key, 10)
		if !ok {
			return fmt.Errorf("%w: %s stream contains a non-integer key", ErrInvalidRecord, c.name)
		}
	}
	if c.started {
		if c.prev.NumericKey != item.NumericKey {
			return fmt.Errorf("%w: key type changed in %s stream", ErrInvalidRecord, c.name)
		}
		order, err := compareKeys(c.prev, item)
		if err != nil {
			return err
		}
		if order > 0 {
			return fmt.Errorf("%w: %s stream is out of order", ErrUnsortedStream, c.name)
		}
	}
	c.started, c.prev, c.item = true, item, item
	return nil
}

// Compare compares two streams and retains at most DefaultMaxFindings samples.
func Compare(ctx context.Context, source, target Stream) (Report, error) {
	return CompareWithOptions(ctx, source, target, CompareOptions{})
}

// CompareWithOptions performs an ordered merge and counts all discrepancies.
// Duplicate keys are reported and excluded from ordinary row classification.
func CompareWithOptions(ctx context.Context, source, target Stream, options CompareOptions) (Report, error) {
	if ctx == nil {
		return Report{}, errors.New("context must not be nil")
	}
	if source == nil || target == nil {
		return Report{}, errors.New("source and target streams must not be nil")
	}
	max := options.MaxFindings
	if max == 0 {
		max = DefaultMaxFindings
	}
	if max < 0 {
		return Report{}, errors.New("maximum findings must not be negative")
	}
	s, t := cursor{stream: source, name: "source"}, cursor{stream: target, name: "target"}
	if err := s.advance(ctx); err != nil {
		return Report{}, err
	}
	if err := t.advance(ctx); err != nil {
		return Report{}, err
	}
	var report Report
	add := comparator{report: &report, max: max}
	for s.has || t.has {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if s.has && t.has && s.item.NumericKey != t.item.NumericKey {
			return Report{}, fmt.Errorf("%w: source and target key types differ", ErrInvalidRecord)
		}
		switch {
		case s.has && t.has && sameKey(s.item, t.item):
			key := s.item.Key
			sourceValues, targetValues := slices.Clone(s.item.Values), slices.Clone(t.item.Values)
			sourceDuplicate, err := skipKey(ctx, &s, s.item)
			if err != nil {
				return Report{}, err
			}
			targetDuplicate, err := skipKey(ctx, &t, t.item)
			if err != nil {
				return Report{}, err
			}
			if sourceDuplicate > 0 {
				add.add(Finding{Kind: Duplicate, Key: key, Side: "source", DuplicateCount: sourceDuplicate})
			}
			if targetDuplicate > 0 {
				add.add(Finding{Kind: Duplicate, Key: key, Side: "target", DuplicateCount: targetDuplicate})
			}
			if sourceDuplicate == 0 && targetDuplicate == 0 && !valuesEqual(sourceValues, targetValues) {
				add.add(Finding{Kind: Changed, Key: key, SourceValues: sourceValues, TargetValues: targetValues})
			}
		case s.has && (!t.has || keyLess(s.item, t.item)):
			item := s.item
			dup, err := skipKey(ctx, &s, item)
			if err != nil {
				return Report{}, err
			}
			if dup > 0 {
				add.add(Finding{Kind: Duplicate, Key: item.Key, Side: "source", DuplicateCount: dup})
			} else {
				add.add(Finding{Kind: Missing, Key: item.Key})
			}
		case t.has:
			item := t.item
			dup, err := skipKey(ctx, &t, item)
			if err != nil {
				return Report{}, err
			}
			if dup > 0 {
				add.add(Finding{Kind: Duplicate, Key: item.Key, Side: "target", DuplicateCount: dup})
			} else {
				add.add(Finding{Kind: Unexpected, Key: item.Key})
			}
		}
	}
	return report, nil
}

func skipKey(ctx context.Context, c *cursor, first Record) (int64, error) {
	if err := c.advance(ctx); err != nil {
		return 0, err
	}
	var duplicate int64
	for c.has && sameKey(c.item, first) {
		duplicate++
		if err := c.advance(ctx); err != nil {
			return 0, err
		}
	}
	return duplicate, nil
}

func sameKey(a, b Record) bool {
	if a.NumericKey != b.NumericKey {
		return false
	}
	order, err := compareKeys(a, b)
	return err == nil && order == 0
}

func keyLess(a, b Record) bool { order, err := compareKeys(a, b); return err == nil && order < 0 }

func compareKeys(a, b Record) (int, error) {
	if a.NumericKey != b.NumericKey {
		return 0, errors.New("key type mismatch")
	}
	if !a.NumericKey {
		if a.Key < b.Key {
			return -1, nil
		}
		if a.Key > b.Key {
			return 1, nil
		}
		return 0, nil
	}
	ai := a.numericKey
	if ai == nil {
		var ok bool
		ai, ok = new(big.Int).SetString(a.Key, 10)
		if !ok {
			return 0, fmt.Errorf("%w: invalid numeric key", ErrInvalidRecord)
		}
	}
	bi := b.numericKey
	if bi == nil {
		var ok bool
		bi, ok = new(big.Int).SetString(b.Key, 10)
		if !ok {
			return 0, fmt.Errorf("%w: invalid numeric key", ErrInvalidRecord)
		}
	}
	if ai == nil || bi == nil {
		return 0, fmt.Errorf("%w: invalid numeric key", ErrInvalidRecord)
	}
	return ai.Cmp(bi), nil
}

func validateValues(values []Value) error {
	for _, value := range values {
		if value.Kind != StringValue && value.Kind != DecimalValue && value.Kind != TimestampValue && value.Kind != BooleanValue {
			return fmt.Errorf("unsupported value kind %q", value.Kind)
		}
		if value.Null {
			continue
		}
		if value.Kind == DecimalValue {
			if _, err := decimalRat(value.Text); err != nil {
				return err
			}
		}
		if value.Kind == BooleanValue && value.Text != "true" && value.Text != "false" {
			return errors.New("boolean must be canonical true or false")
		}
		if value.Kind == TimestampValue {
			if _, err := parseCanonicalTimestamp(value.Text); err != nil {
				return err
			}
		}
	}
	return nil
}

func valuesEqual(a, b []Value) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Null != b[i].Null {
			return false
		}
		if a[i].Null {
			continue
		}
		if a[i].Kind == DecimalValue {
			ar, _ := decimalRat(a[i].Text)
			br, _ := decimalRat(b[i].Text)
			if ar.Cmp(br) != 0 {
				return false
			}
		} else if a[i].Kind == TimestampValue {
			at, _ := parseCanonicalTimestamp(a[i].Text)
			bt, _ := parseCanonicalTimestamp(b[i].Text)
			if !at.Equal(bt) {
				return false
			}
		} else if a[i].Text != b[i].Text {
			return false
		}
	}
	return true
}

func decimalRat(text string) (*big.Rat, error) {
	if !decimalPattern.MatchString(text) {
		return nil, errors.New("invalid decimal")
	}
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, errors.New("invalid decimal")
	}
	return r, nil
}

func parseCanonicalTimestamp(text string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, errors.New("timestamp must be canonical RFC3339Nano")
	}
	return t, nil
}
