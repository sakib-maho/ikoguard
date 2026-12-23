// Package ikoguard compares ordered record streams without connecting to a database.
package ikoguard

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ErrInvalidRecord indicates that a stream emitted a record with an empty key.
var ErrInvalidRecord = errors.New("invalid record")

// ErrUnsortedStream indicates that keys were not emitted in ascending order.
var ErrUnsortedStream = errors.New("stream is not ordered by key")

// Record is one normalized row. Key must be non-empty and unique in each stream.
// Values are compared positionally; callers are responsible for column mapping
// and normalization before constructing a Record.
type Record struct {
	Key    string
	Values []string
}

// Stream emits records in non-decreasing key order. Equal adjacent keys are
// accepted so Compare can report duplicates. It must return
// (zero, false, nil) at end of stream and must honor context cancellation.
type Stream interface {
	Next(context.Context) (Record, bool, error)
}

// SliceStream adapts an ordered record slice to Stream.
type SliceStream struct {
	Records []Record
	index   int
}

// Next returns the next record from the slice.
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

// Finding identifies a discrepant key. For Changed, source and target values
// are included; other finding kinds leave them nil.
type Finding struct {
	Kind         FindingKind `json:"kind"`
	Key          string      `json:"key"`
	SourceValues []string    `json:"source_values,omitempty"`
	TargetValues []string    `json:"target_values,omitempty"`
}

// Report contains all discrepancies found by Compare.
type Report struct {
	Findings []Finding `json:"findings"`
}

// Equal reports whether both streams contain exactly the same unique records.
func (r Report) Equal() bool { return len(r.Findings) == 0 }

type cursor struct {
	stream  Stream
	name    string
	prev    string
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
	if c.started && item.Key < c.prev {
		return fmt.Errorf("%w: %s key %q follows %q", ErrUnsortedStream, c.name, item.Key, c.prev)
	}
	c.started, c.prev, c.item = true, item.Key, item
	return nil
}

// Compare performs a merge comparison over two strictly ordered streams.
// It retains only the current record from each input, plus the returned findings.
// Duplicate keys produce one finding per duplicated key and are excluded from
// ordinary missing, unexpected, and changed classification.
func Compare(ctx context.Context, source, target Stream) (Report, error) {
	if ctx == nil {
		return Report{}, fmt.Errorf("context must not be nil")
	}
	if source == nil || target == nil {
		return Report{}, fmt.Errorf("source and target streams must not be nil")
	}
	s, t := cursor{stream: source, name: "source"}, cursor{stream: target, name: "target"}
	if err := s.advance(ctx); err != nil {
		return Report{}, err
	}
	if err := t.advance(ctx); err != nil {
		return Report{}, err
	}
	var report Report
	for s.has || t.has {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		switch {
		case s.has && t.has && s.item.Key == t.item.Key:
			key := s.item.Key
			sourceValues := slices.Clone(s.item.Values)
			targetValues := slices.Clone(t.item.Values)
			sourceDuplicate, err := skipKey(ctx, &s, key)
			if err != nil {
				return Report{}, err
			}
			targetDuplicate, err := skipKey(ctx, &t, key)
			if err != nil {
				return Report{}, err
			}
			if sourceDuplicate {
				report.Findings = append(report.Findings, Finding{Kind: Duplicate, Key: key})
			}
			if targetDuplicate {
				report.Findings = append(report.Findings, Finding{Kind: Duplicate, Key: key})
			}
			if !sourceDuplicate && !targetDuplicate {
				if !valuesEqual(sourceValues, targetValues) {
					report.Findings = append(report.Findings, Finding{Kind: Changed, Key: key, SourceValues: sourceValues, TargetValues: targetValues})
				}
			}
		case s.has && (!t.has || s.item.Key < t.item.Key):
			key := s.item.Key
			duplicate, err := skipKey(ctx, &s, key)
			if err != nil {
				return Report{}, err
			}
			if duplicate {
				report.Findings = append(report.Findings, Finding{Kind: Duplicate, Key: key})
			} else {
				report.Findings = append(report.Findings, Finding{Kind: Missing, Key: key})
			}
		case t.has:
			key := t.item.Key
			duplicate, err := skipKey(ctx, &t, key)
			if err != nil {
				return Report{}, err
			}
			if duplicate {
				report.Findings = append(report.Findings, Finding{Kind: Duplicate, Key: key})
			} else {
				report.Findings = append(report.Findings, Finding{Kind: Unexpected, Key: key})
			}
		}
	}
	return report, nil
}

func skipKey(ctx context.Context, c *cursor, key string) (bool, error) {
	if err := c.advance(ctx); err != nil {
		return false, err
	}
	duplicate := false
	for c.has && c.item.Key == key {
		duplicate = true
		if err := c.advance(ctx); err != nil {
			return false, err
		}
	}
	return duplicate, nil
}

// valuesEqual is kept small and explicit so normalized values compare exactly.
func valuesEqual(a, b []string) bool { return slices.Equal(a, b) }
