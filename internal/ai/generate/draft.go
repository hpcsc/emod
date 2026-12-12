package generate

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/repair"
	"github.com/hpcsc/emod/internal/oracle"
)

const (
	draftEffort      = llm.EffortHigh
	draftMaxAttempts = 4
)

type Answer struct {
	Number int
	Letter string
	Text   string
}

func (a Answer) choice(question Question) (Choice, bool) {
	at := slices.IndexFunc(question.Choices, func(choice Choice) bool { return choice.Letter == a.Letter })
	if at < 0 {
		return Choice{}, false
	}
	return question.Choices[at], true
}

func (a Answer) text(question Question) string {
	if choice, found := a.choice(question); found {
		return choice.Letter + ". " + choice.Text
	}
	return strings.TrimSpace(a.Text)
}

type DraftRequest struct {
	Description string
	Questions   []Question
	Answers     []Answer
	Effort      llm.Effort
	MaxAttempts int
}

func (r DraftRequest) answerTo(question Question) (Answer, bool) {
	at := slices.IndexFunc(r.Answers, func(answer Answer) bool { return answer.Number == question.Number })
	if at < 0 {
		return Answer{}, false
	}
	return r.Answers[at], true
}

func (r DraftRequest) checkAnswers() error {
	answered := map[int]bool{}
	for _, answer := range r.Answers {
		at := slices.IndexFunc(r.Questions, func(question Question) bool { return question.Number == answer.Number })
		if at < 0 {
			return fmt.Errorf("an answer names question %d, and no question has that number", answer.Number)
		}
		if answered[answer.Number] {
			return fmt.Errorf("question %d has more than one answer", answer.Number)
		}
		answered[answer.Number] = true

		hasText := strings.TrimSpace(answer.Text) != ""
		_, hasChoice := answer.choice(r.Questions[at])
		switch {
		case answer.Letter != "" && hasText:
			return fmt.Errorf("the answer to question %d has both a letter and a text", answer.Number)
		case answer.Letter == "" && !hasText:
			return fmt.Errorf("the answer to question %d has neither a letter nor a text", answer.Number)
		case answer.Letter != "" && !hasChoice:
			return fmt.Errorf("question %d has no choice %q", answer.Number, answer.Letter)
		}
	}
	return nil
}

var (
	assumptionPattern = regexp.MustCompile(`^[ \t]*` + regexp.QuoteMeta(commentMark) + `[ \t]*` + regexp.QuoteMeta(assumptionWord) +
		`[ \t]*[0-9]+[ \t]*` + regexp.QuoteMeta(commentSeparator) + `[ \t]*(\S.*?)[ \t]*$`)
	rulePattern = regexp.MustCompile(`^[ \t]*` + regexp.QuoteMeta(commentMark) + `[ \t]*` + regexp.QuoteMeta(ruleWord) +
		`[ \t]*` + regexp.QuoteMeta(commentSeparator) + `[ \t]*(\S.*?)[ \t]*$`)
)

type Rule struct {
	Slice string
	Text  string
}

type Draft struct {
	Source      string
	Converged   bool
	Attempts    int
	Assumptions []string
	Rules       []Rule
	Diagnostics []*diagnostic.Entry
	Usage       llm.Usage
}

type Attempt struct {
	Number      int
	MaxAttempts int
	Diagnostics []*diagnostic.Entry
}

type Option func(*options)

type options struct {
	progress func(Attempt)
}

func WithProgress(report func(Attempt)) Option {
	return func(o *options) {
		o.progress = report
	}
}

func DraftModel(ctx context.Context, model llm.Model, request DraftRequest, opts ...Option) (Draft, error) {
	if err := request.checkAnswers(); err != nil {
		return Draft{}, err
	}

	settings := options{progress: func(Attempt) {}}
	for _, opt := range opts {
		opt(&settings)
	}

	effort := request.Effort
	if effort == llm.EffortUnset {
		effort = draftEffort
	}
	maxAttempts := request.MaxAttempts
	if maxAttempts == 0 {
		maxAttempts = draftMaxAttempts
	}

	outcome, err := repair.Generate(ctx, model, llm.GenerateRequest{
		System:   draftPrompt(),
		Messages: []llm.Message{{Role: "user", Content: draftTurn(request)}},
		Effort:   effort,
	}, maxAttempts, repair.WithProgress(func(attempt repair.Attempt) {
		settings.progress(Attempt{Number: attempt.Number, MaxAttempts: attempt.MaxAttempts, Diagnostics: attempt.Diagnostics})
	}))
	if err != nil {
		return Draft{Usage: outcome.Usage}, err
	}

	drafted, _ := oracle.Parse(outcome.Source, "")
	return Draft{
		Source:      outcome.Source,
		Converged:   outcome.Converged,
		Attempts:    outcome.Attempts,
		Assumptions: assumptionsIn(drafted),
		Rules:       rulesIn(drafted),
		Diagnostics: outcome.Diagnostics,
		Usage:       outcome.Usage,
	}, nil
}

func assumptionsIn(model *ast.Model) []string {
	var assumptions []string
	for _, comment := range model.Comments {
		if found := assumptionPattern.FindStringSubmatch(comment.Text); found != nil {
			assumptions = append(assumptions, found[1])
		}
	}
	return assumptions
}

func rulesIn(model *ast.Model) []Rule {
	var rules []Rule
	for _, slice := range model.AllSlices() {
		for _, comment := range slice.Comments {
			if found := rulePattern.FindStringSubmatch(comment.Text); found != nil {
				rules = append(rules, Rule{Slice: slice.Name, Text: found[1]})
			}
		}
	}
	return rules
}
