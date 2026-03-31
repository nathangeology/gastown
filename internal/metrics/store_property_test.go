package metrics

// Feature: agent-envelopes, Property 18: Metrics store round-trip and retention

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// genCategory draws a random metric category.
func genCategory(rt *rapid.T) string {
	return rapid.SampledFrom([]string{
		CategoryThroughput,
		CategoryQuality,
		CategoryCost,
		CategoryHealth,
	}).Draw(rt, "category")
}

// genMetricName draws a random metric name.
func genMetricName(rt *rapid.T) string {
	return rapid.SampledFrom(allMetricNames).Draw(rt, "metricName")
}

// genLabels draws a random label map with 0–3 entries.
func genLabels(rt *rapid.T) map[string]string {
	n := rapid.IntRange(0, 3).Draw(rt, "labelCount")
	labels := make(map[string]string, n)
	for i := 0; i < n; i++ {
		key := rapid.StringMatching(`[a-z]{2,8}`).Draw(rt, "labelKey")
		val := rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(rt, "labelVal")
		labels[key] = val
	}
	return labels
}

// **Validates: Requirements 12.5**
// Property 18: Metrics store round-trip and retention
//
// Sub-property 1 (round-trip): Generate random metric values with timestamps
// within the last 30 days, write to store, query back by name and time range,
// verify the returned MetricPoint matches.
func TestPropertyStoreRoundTrip(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		store := newTestStoreT(t)

		// Generate a random metric point within the last 29 days (safely inside retention).
		name := genMetricName(rt)
		category := genCategory(rt)
		value := rapid.Float64Range(-1e6, 1e6).Draw(rt, "value")
		labels := genLabels(rt)

		// Timestamp within last 29 days to stay inside the 30-day retention window.
		daysAgo := rapid.IntRange(0, 29).Draw(rt, "daysAgo")
		hoursAgo := rapid.IntRange(0, 23).Draw(rt, "hoursAgo")
		ts := time.Now().Add(-time.Duration(daysAgo)*24*time.Hour - time.Duration(hoursAgo)*time.Hour).Truncate(time.Second)

		// Write the metric.
		err := store.Write(ts, category, name, value, labels)
		if err != nil {
			rt.Fatalf("Write: %v", err)
		}

		// Query back with a range that includes the timestamp.
		from := ts.Add(-1 * time.Minute)
		to := ts.Add(1 * time.Minute)
		points, err := store.Query(name, from, to)
		if err != nil {
			rt.Fatalf("Query: %v", err)
		}

		// Verify at least one point was returned.
		if len(points) == 0 {
			rt.Fatalf("Query returned 0 points for metric %q at %v", name, ts)
		}

		// Find the matching point.
		found := false
		for _, p := range points {
			if p.Name == name && p.Category == category && p.Timestamp.Equal(ts) {
				found = true
				if !approxEq(p.Value, value, 1e-9) {
					rt.Fatalf("value mismatch: got %v, want %v", p.Value, value)
				}
				// Verify labels match.
				if len(p.Labels) != len(labels) {
					rt.Fatalf("labels length mismatch: got %d, want %d", len(p.Labels), len(labels))
				}
				for k, v := range labels {
					if p.Labels[k] != v {
						rt.Fatalf("label %q: got %q, want %q", k, p.Labels[k], v)
					}
				}
			}
		}
		if !found {
			rt.Fatalf("matching MetricPoint not found in query results")
		}
	})
}

// **Validates: Requirements 12.5**
// Property 18: Metrics store round-trip and retention
//
// Sub-property 2 (retention): Write a metric with a timestamp >30 days ago,
// then write another metric (which triggers prune), verify the old metric
// is no longer returned by Query().
func TestPropertyStoreRetention(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		store := newTestStoreT(t)

		name := genMetricName(rt)
		category := genCategory(rt)
		labels := genLabels(rt)

		// Write an old metric that is >30 days ago.
		daysOld := rapid.IntRange(31, 90).Draw(rt, "daysOld")
		oldTS := time.Now().Add(-time.Duration(daysOld) * 24 * time.Hour).Truncate(time.Second)
		oldValue := rapid.Float64Range(0, 1000).Draw(rt, "oldValue")

		err := store.Write(oldTS, category, name, oldValue, labels)
		if err != nil {
			rt.Fatalf("Write old metric: %v", err)
		}

		// Write a recent metric to trigger prune.
		recentTS := time.Now().Truncate(time.Second)
		recentValue := rapid.Float64Range(0, 1000).Draw(rt, "recentValue")
		err = store.Write(recentTS, category, name+"_recent", recentValue, nil)
		if err != nil {
			rt.Fatalf("Write recent metric: %v", err)
		}

		// Query for the old metric — it should have been pruned.
		from := oldTS.Add(-1 * time.Hour)
		to := oldTS.Add(1 * time.Hour)
		points, err := store.Query(name, from, to)
		if err != nil {
			rt.Fatalf("Query old metric: %v", err)
		}

		if len(points) != 0 {
			rt.Fatalf("expected old metric (ts=%v, %d days old) to be pruned, but got %d points",
				oldTS, daysOld, len(points))
		}
	})
}

// **Validates: Requirements 12.5**
// Property 18: Metrics store round-trip and retention
//
// Sub-property 3 (Latest): Write multiple metrics with different timestamps,
// verify Latest() returns the most recent for each name.
func TestPropertyStoreLatest(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		store := newTestStoreT(t)

		name := genMetricName(rt)
		category := genCategory(rt)

		// Write 2–5 data points for the same metric name at different times.
		count := rapid.IntRange(2, 5).Draw(rt, "pointCount")
		var latestTS time.Time
		var latestValue float64

		for i := 0; i < count; i++ {
			// Spread points across the last 20 days, each at least 1 hour apart.
			hoursAgo := (count - i) * 24 // older points first
			ts := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).Truncate(time.Second)
			val := rapid.Float64Range(0, 1000).Draw(rt, "value")

			err := store.Write(ts, category, name, val, nil)
			if err != nil {
				rt.Fatalf("Write point %d: %v", i, err)
			}

			// Track the most recent.
			if ts.After(latestTS) {
				latestTS = ts
				latestValue = val
			}
		}

		// Latest() should return the most recent point for this name.
		latest, err := store.Latest()
		if err != nil {
			rt.Fatalf("Latest: %v", err)
		}

		point, ok := latest[name]
		if !ok {
			rt.Fatalf("Latest() missing metric %q", name)
		}

		if !point.Timestamp.Equal(latestTS) {
			rt.Fatalf("Latest timestamp: got %v, want %v", point.Timestamp, latestTS)
		}
		if !approxEq(point.Value, latestValue, 1e-9) {
			rt.Fatalf("Latest value: got %v, want %v", point.Value, latestValue)
		}
		if point.Category != category {
			rt.Fatalf("Latest category: got %q, want %q", point.Category, category)
		}
	})
}
