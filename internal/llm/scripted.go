//go:build unit

package llm

import "context"

type Reply struct {
	Response Response
	Err      error
}

type Scripted struct {
	replies  []Reply
	requests []GenerateRequest
}

func NewScripted(replies ...Reply) *Scripted {
	return &Scripted{replies: replies}
}

func (s *Scripted) Generate(_ context.Context, request GenerateRequest) (Response, error) {
	s.requests = append(s.requests, request)
	if len(s.requests) > len(s.replies) {
		return Response{}, ErrNoMoreResponses
	}

	next := s.replies[len(s.requests)-1]
	return next.Response, next.Err
}

func (s *Scripted) Requests() []GenerateRequest {
	return s.requests
}

var _ Model = (*Scripted)(nil)
