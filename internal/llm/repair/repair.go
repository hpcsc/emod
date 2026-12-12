package repair

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/schema"
	"github.com/hpcsc/emod/internal/oracle"
)

const sourceFilename = "generated.emod"

type Outcome struct {
	Source      string
	Converged   bool
	Attempts    int
	Diagnostics []*diagnostic.Entry
	Usage       llm.Usage
	answer      string
}

func (o Outcome) Notes() string {
	before, _, after, _ := fencedBlock(o.answer)
	return strings.TrimSpace(strings.TrimSpace(before) + "\n\n" + strings.TrimSpace(after))
}

type Attempt struct {
	Number         int
	MaxAttempts    int
	Diagnostics    []*diagnostic.Entry
	Usage          llm.Usage
	UnusableReason string
}

type Option func(*options)

type options struct {
	progress func(Attempt)
	failing  func(source string, checked []*diagnostic.Entry) []*diagnostic.Entry
	feedback func(failing []*diagnostic.Entry) string
	assemble func(answer string) (string, error)
}

func WithProgress(report func(Attempt)) Option {
	return func(o *options) {
		o.progress = report
	}
}

func WithBaseline(baseline []*diagnostic.Entry) Option {
	return WithBaselineFor(func(string) []*diagnostic.Entry { return baseline })
}

func WithBaselineFor(baseline func(source string) []*diagnostic.Entry) Option {
	return func(o *options) {
		o.failing = func(source string, checked []*diagnostic.Entry) []*diagnostic.Entry {
			return diagnostic.Added(baseline(source), checked)
		}
		o.feedback = baselineFeedback
	}
}

func WithAssemble(assemble func(answer string) (string, error)) Option {
	return func(o *options) {
		o.assemble = assemble
	}
}

// On an error, the outcome still carries the usage of every call, the failed one included.
func Generate(ctx context.Context, model llm.Model, request llm.GenerateRequest, maxAttempts int, opts ...Option) (Outcome, error) {
	if maxAttempts < 1 {
		return Outcome{}, fmt.Errorf("the attempt bound must be at least 1, got %d", maxAttempts)
	}

	settings := options{
		progress: func(Attempt) {},
		failing:  func(_ string, checked []*diagnostic.Entry) []*diagnostic.Entry { return checked },
		feedback: checkFeedback,
	}
	for _, opt := range opts {
		opt(&settings)
	}
	if settings.assemble != nil {
		settings.feedback = answerFeedback
	}

	request.Messages = slices.Clip(request.Messages)

	var outcome Outcome
	for outcome.Attempts < maxAttempts {
		response, err := model.Generate(ctx, request)
		outcome.Usage = outcome.Usage.Add(response.Usage)
		if err != nil && !settings.retries(err) {
			return outcome, err
		}

		outcome.Attempts++
		outcome.answer = response.Text
		unusableErr := err
		if err == nil {
			outcome.Source, unusableErr = settings.assembled(response.Text)
		}
		attempt := Attempt{Number: outcome.Attempts, MaxAttempts: maxAttempts, Usage: response.Usage}
		if unusableErr != nil {
			attempt.UnusableReason = unusableErr.Error()
			outcome.Source, outcome.Diagnostics = "", unusable(attempt.UnusableReason)
		} else {
			outcome.Diagnostics = settings.failing(outcome.Source, check(outcome.Source))
		}
		attempt.Diagnostics = outcome.Diagnostics
		settings.progress(attempt)
		if len(outcome.Diagnostics) == 0 {
			outcome.Converged = true
			return outcome, nil
		}

		request.Messages = append(request.Messages,
			llm.Message{Role: "assistant", Content: response.Text},
			llm.Message{Role: "user", Content: settings.feedback(outcome.Diagnostics)},
		)
	}

	return outcome, nil
}

func (o options) assembled(answer string) (string, error) {
	if o.assemble == nil {
		return sourceOf(answer), nil
	}

	return o.assemble(answer)
}

func (o options) retries(modelErr error) bool {
	return o.assemble != nil && errors.Is(modelErr, schema.ErrNotConforming)
}

func unusable(reason string) []*diagnostic.Entry {
	return []*diagnostic.Entry{{
		Filename: sourceFilename,
		Line:     1,
		Message:  reason,
		Severity: diagnostic.Error,
	}}
}

func check(source string) []*diagnostic.Entry {
	if strings.TrimSpace(source) == "" {
		return []*diagnostic.Entry{{
			Filename: sourceFilename,
			Line:     1,
			Message:  "the answer holds no emod source",
			Severity: diagnostic.Error,
		}}
	}
	return oracle.Check(source, sourceFilename)
}

func sourceOf(text string) string {
	_, source, _, found := fencedBlock(text)
	if !found {
		return text
	}
	return source
}

func fencedBlock(text string) (before, source, after string, found bool) {
	before, fenced, found := strings.Cut(text, "```")
	if !found {
		return "", "", "", false
	}

	_, body, _ := strings.Cut(fenced, "\n")
	source, after, _ = strings.Cut(body, "```")
	return before, source, after, true
}

func checkFeedback(diagnostics []*diagnostic.Entry) string {
	var builder strings.Builder
	builder.WriteString("The emod source you returned does not pass the checks. They report:\n")
	for _, entry := range diagnostics {
		builder.WriteString(entry.String())
		builder.WriteString("\n")
	}
	builder.WriteString("Return the whole corrected emod source and nothing else.")
	return builder.String()
}

func baselineFeedback(added []*diagnostic.Entry) string {
	var builder strings.Builder
	builder.WriteString("The emod source you returned has diagnostics that the source before the change did not have. The checks report:\n")
	for _, entry := range added {
		builder.WriteString(entry.String())
		builder.WriteString("\n")
	}
	builder.WriteString("Correct them, and return the whole corrected emod source in one fenced code block.")
	return builder.String()
}

func answerFeedback(failing []*diagnostic.Entry) string {
	var builder strings.Builder
	builder.WriteString("Your answer does not pass the checks. They report:\n")
	for _, entry := range failing {
		builder.WriteString(entry.String())
		builder.WriteString("\n")
	}
	builder.WriteString("Correct them, and return the whole corrected answer in the form that the request asks for.")
	return builder.String()
}
