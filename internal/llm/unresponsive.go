//go:build unit

package llm

import "context"

type Unresponsive struct{}

func NewUnresponsive() *Unresponsive {
	return &Unresponsive{}
}

func (u *Unresponsive) Generate(ctx context.Context, _ GenerateRequest) (Response, error) {
	<-ctx.Done()
	return Response{}, ctx.Err()
}

var _ Model = (*Unresponsive)(nil)
