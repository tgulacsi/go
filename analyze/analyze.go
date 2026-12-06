// Copyright 2020, 2026 Tamás Gulácsi
//
// SPDX-License-Identifier: AGPL-3.0

// Package analyze provides simple statistical helpers.
package analyze

import (
	"math"
	"sort"
)

// Analyze returns outlier indices, total drift %, and skewness [-1, 1].
//
// Analyze needs at least four values; for shorter inputs it returns zero
// results.
//
// Outliers are values farther from the median than
// max(3*1.4826*MAD, 5% of |median|), where MAD is the median absolute
// deviation. Outlier indices refer to the original slice.
//
// Drift is the least-squares slope over the non-outlier points, extrapolated
// over n-1 steps and expressed as a percentage of the median. It is zero when
// the median is zero or negligible relative to the largest absolute value,
// because a percentage of (near) zero is not meaningful.
//
// Skew is Bowley's quartile skewness, using s[n/4] and s[3*n/4] as the lower
// and upper quartiles of the sorted input. It is zero when the quartiles are
// equal.
//
// Non-finite values (NaN, ±Inf) make the result undefined; Analyze returns no
// outliers and zero drift/skew for such input.
func Analyze[T ~int | ~int32 | ~int64 | ~uint | ~uint32 | ~uint64 | ~float32 | ~float64](ds []T) (outliers []int, drift, skew float64) {
	n := len(ds)
	if n < 4 {
		return
	}

	v := make([]float64, n)
	scale := 0.0
	for i, d := range ds {
		x := float64(d)
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, 0, 0
		}
		v[i] = x
		scale = math.Max(scale, math.Abs(x))
	}

	s := append([]float64(nil), v...)
	sort.Float64s(s)
	med := (s[(n-1)/2] + s[n/2]) / 2

	// Quartile skewness.
	q1, q3 := s[n/4], s[3*n/4]
	if q3 > q1 {
		skew = (q3 + q1 - 2*med) / (q3 - q1)
	}

	// MAD outlier detection, with a 5% minimum tolerance.
	dev := make([]float64, n)
	for i, x := range v {
		dev[i] = math.Abs(x - med)
	}
	sort.Float64s(dev)
	mad := (dev[(n-1)/2] + dev[n/2]) / 2
	limit := math.Max(3*1.4826*mad, 0.05*math.Abs(med))

	// Regression excluding outliers.
	var sx, sy, sxx, sxy, count float64
	for i, y := range v {
		if math.Abs(y-med) > limit {
			outliers = append(outliers, i)
			continue
		}
		x := float64(i)
		sx += x
		sy += y
		sxx += x * x
		sxy += x * y
		count++
	}

	den := count*sxx - sx*sx
	// Guard the division: a percentage of a median that is zero (or tiny
	// compared to the data) is meaningless and would produce ±Inf.
	if den != 0 && math.Abs(med) > 1e-12*scale {
		slope := (count*sxy - sx*sy) / den
		drift = 100 * slope * float64(n-1) / med
	}
	return
}
