// Copyright 2026 Tamás Gulácsi.
//
// SPDX-License-Identifier: AGPL-3.0

package analyze_test

import (
	"math"
	"slices"
	"testing"

	"github.com/tgulacsi/go/analyze"
)

func TestAnalyzeTooShort(t *testing.T) {
	for _, ds := range [][]float64{nil, {1}, {1, 2}, {1, 2, 3}} {
		outliers, drift, skew := analyze.Analyze(ds)
		if outliers != nil || drift != 0 || skew != 0 {
			t.Errorf("Analyze(%v) = %v, %v, %v; want nil, 0, 0", ds, outliers, drift, skew)
		}
	}
}

func TestAnalyzeLinear(t *testing.T) {
	outliers, drift, skew := analyze.Analyze([]float64{1, 2, 3, 4, 5})
	if len(outliers) != 0 {
		t.Errorf("outliers = %v, want none", outliers)
	}
	if math.Abs(skew) > 1e-12 {
		t.Errorf("skew = %v, want 0", skew)
	}
	if want := 100.0 * 4 / 3; math.Abs(drift-want) > 1e-9 {
		t.Errorf("drift = %v, want %v", drift, want)
	}
}

func TestAnalyzeOutlier(t *testing.T) {
	outliers, drift, skew := analyze.Analyze([]float64{10, 10, 10, 10, 1000})
	if !slices.Equal(outliers, []int{4}) {
		t.Errorf("outliers = %v, want [4]", outliers)
	}
	if drift != 0 || skew != 0 {
		t.Errorf("drift, skew = %v, %v; want 0, 0", drift, skew)
	}
}

func TestAnalyzeZeroMedian(t *testing.T) {
	outliers, drift, skew := analyze.Analyze([]float64{-2, -1, 1, 2})
	if len(outliers) != 0 {
		t.Errorf("outliers = %v, want none", outliers)
	}
	if drift != 0 {
		t.Errorf("drift = %v, want 0 for a zero median", drift)
	}
	if math.IsNaN(drift) || math.IsInf(drift, 0) {
		t.Errorf("drift = %v, want finite", drift)
	}
	if want := 1.0 / 3; math.Abs(skew-want) > 1e-12 {
		t.Errorf("skew = %v, want %v", skew, want)
	}
}

func TestAnalyzeQuartileSkew(t *testing.T) {
	_, _, skew := analyze.Analyze([]float64{0, 1, 2, 3})
	if want := 0.5; math.Abs(skew-want) > 1e-12 {
		t.Errorf("skew = %v, want %v", skew, want)
	}
}

func TestAnalyzeNonFinite(t *testing.T) {
	for _, ds := range [][]float64{
		{1, 2, math.NaN(), 4},
		{1, 2, math.Inf(1), 4},
		{1, 2, math.Inf(-1), 4},
	} {
		outliers, drift, skew := analyze.Analyze(ds)
		if outliers != nil || drift != 0 || skew != 0 {
			t.Errorf("Analyze(%v) = %v, %v, %v; want nil, 0, 0", ds, outliers, drift, skew)
		}
	}
}

func TestAnalyzeInts(t *testing.T) {
	outliers, drift, skew := analyze.Analyze([]int64{10, 10, 10, 10, 1000})
	if !slices.Equal(outliers, []int{4}) || drift != 0 || skew != 0 {
		t.Errorf("Analyze = %v, %v, %v; want [4], 0, 0", outliers, drift, skew)
	}
}
