package app

// Keep these observational memory counters available for explicit,
// separately reviewed performance measurements. Tori source preview does
// not enable inherited launch tracing or write CPU/heap profiles.

import (
	"fmt"
	"runtime/metrics"
	"strings"
)

// memClasses is the Go runtime's memory, in MB, by class.
func memClasses() string {
	names := []string{
		"/memory/classes/total:bytes",
		"/memory/classes/heap/objects:bytes",
		"/gc/heap/live:bytes",
		"/memory/classes/heap/free:bytes",
		"/memory/classes/heap/released:bytes",
		"/memory/classes/heap/stacks:bytes",
		"/memory/classes/os-stacks:bytes",
		"/memory/classes/metadata/other:bytes",
	}
	s := make([]metrics.Sample, len(names))
	for i, n := range names {
		s[i].Name = n
	}
	metrics.Read(s)
	var b strings.Builder
	for i, n := range names {
		if s[i].Value.Kind() != metrics.KindUint64 {
			continue
		}
		short := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(n, "/memory/classes/"), "/gc/"), ":bytes")
		fmt.Fprintf(&b, "%s=%.1f ", short, float64(s[i].Value.Uint64())/(1<<20))
	}
	return strings.TrimSpace(b.String())
}
