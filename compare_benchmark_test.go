package ikoguard

import (
	"context"
	"strconv"
	"testing"
)

const benchmarkRecordCount = 1_000_000

type generatedBenchmarkStream struct {
	index       int
	count       int
	discrepancy int
	target      bool
}

func (s *generatedBenchmarkStream) Next(ctx context.Context) (Record, bool, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, false, err
	}
	if s.index >= s.count {
		return Record{}, false, nil
	}
	index := s.index
	s.index++
	value := "stable"
	if s.target && s.discrepancy > 0 && (s.discrepancy == 1 || index%s.discrepancy == 0) {
		value = "different"
	}
	return Record{Key: strconv.Itoa(index), NumericKey: true, Values: []Value{String(value)}}, true, nil
}

func benchmarkMillion(b *testing.B, discrepancy int) {
	b.Helper()
	b.ReportAllocs()
	b.SetBytes(0)
	for i := 0; i < b.N; i++ {
		source := &generatedBenchmarkStream{count: benchmarkRecordCount}
		target := &generatedBenchmarkStream{count: benchmarkRecordCount, discrepancy: discrepancy, target: true}
		report, err := CompareWithOptions(context.Background(), source, target, CompareOptions{MaxFindings: 1000})
		if err != nil {
			b.Fatal(err)
		}
		if discrepancy == 0 && !report.Equal() {
			b.Fatalf("equal benchmark data differed: %+v", report.Counts)
		}
		if discrepancy > 0 && report.Counts.Changed == 0 {
			b.Fatal("benchmark discrepancy was not detected")
		}
	}
}

func BenchmarkMillionEqual(b *testing.B) { benchmarkMillion(b, 0) }

func BenchmarkMillionSparseDiscrepancies(b *testing.B) { benchmarkMillion(b, 100_000) }

func BenchmarkMillionDenseDiscrepancies(b *testing.B) { benchmarkMillion(b, 1) }
