package review

import (
	"fmt"
	"slices"
)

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

func (o options) checkThreshold() error {
	if o.threshold >= 0 && o.threshold <= 1 {
		return nil
	}
	return fmt.Errorf("the confidence threshold %v is outside 0.0 to 1.0", o.threshold)
}

func (o options) dropBelowThreshold(findings []Finding) ([]Finding, int) {
	kept := slices.DeleteFunc(findings, func(finding Finding) bool {
		return finding.Confidence < o.threshold
	})
	return kept, len(findings) - len(kept)
}
