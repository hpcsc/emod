//go:build unit

package llm

import (
	"context"
	"errors"
)

// A fake with no WithError reports this sentinel once the queued responses are
// exhausted, rather than repeating the last response or panicking: tests drive
// repair-loop behaviour by the number of queued responses, so over-consuming
// must surface as a deterministic, assertable error instead of silently masking
// the call count or aborting the run.
var ErrNoMoreResponses = errors.New("llm: fake has no more queued responses")

type Fake struct {
	responses []Response
	requests  []GenerateRequest
	next      int
	err       error
	usage     Usage
}

func NewFake(responses ...Response) *Fake {
	return &Fake{responses: responses, err: ErrNoMoreResponses}
}

func (f *Fake) WithError(err error) *Fake {
	f.err = err
	return f
}

func (f *Fake) WithUsage(usage Usage) *Fake {
	f.usage = usage
	return f
}

func (f *Fake) Generate(_ context.Context, request GenerateRequest) (Response, error) {
	f.requests = append(f.requests, request)

	if f.next >= len(f.responses) {
		return Response{Usage: f.usage}, f.err
	}

	response := f.responses[f.next]
	f.next++

	return response, nil
}

func (f *Fake) Requests() []GenerateRequest {
	return f.requests
}

var _ Model = (*Fake)(nil)
