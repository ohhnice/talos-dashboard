package main

import (
	"strconv"
	"strings"
)

// parseCPU liest Kubernetes-CPU-Mengen wie "4" oder "3800m" als Kerne.
func parseCPU(s string) float64 {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "m") {
		v, _ := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
		return v / 1000
	}
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// parseBytes liest Speichermengen wie "16073856Ki", "2Gi" oder "500M".
func parseBytes(s string) uint64 {
	s = strings.TrimSpace(s)
	suffixes := []struct {
		s string
		m float64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40},
		{"k", 1e3}, {"K", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12},
	}
	for _, x := range suffixes {
		if strings.HasSuffix(s, x.s) {
			v, err := strconv.ParseFloat(strings.TrimSuffix(s, x.s), 64)
			if err != nil {
				return 0
			}
			return uint64(v * x.m)
		}
	}
	v, _ := strconv.ParseFloat(s, 64)
	return uint64(v)
}
