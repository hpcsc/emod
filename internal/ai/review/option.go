package review

import "slices"

const defaultThreshold = 0.7

type Option func(*options)

type options struct {
	threshold float64
}

func WithThreshold(threshold float64) Option {
	return func(o *options) {
		o.threshold = threshold
	}
}

func (o options) dropBelowThreshold(findings []Finding) ([]Finding, int) {
	kept := slices.DeleteFunc(findings, func(finding Finding) bool {
		return finding.Confidence < o.threshold
	})
	return kept, len(findings) - len(kept)
}
