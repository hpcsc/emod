package ask

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hpcsc/emod/internal/ast"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/oracle"
	"github.com/hpcsc/emod/internal/pipeline"
	"github.com/hpcsc/emod/internal/query"
)

const questionPrompt = `The user asks a question about an emod model. The user turn holds the JSON export of the model with the diagnostics that the checks report for it, the emod source of the model, the facts of the question and the question. The facts are the exact answers of the queries of emod for each element that the question names: what references the element, what follows from it and what leads to it.

Take each fact of your answer from the facts and the JSON export only. When they do not answer the question, say so, and do not guess. Answer in short sentences, and write no emod source.`

type Request struct {
	Question string
	Source   string
	Filename string
}

type Answer struct {
	Parts []Part
	Usage llm.Usage
}

type Part struct {
	Text string
}

func Question(ctx context.Context, model llm.Model, effort llm.Effort, request Request) (Answer, error) {
	parsed, _ := oracle.Parse(request.Source, request.Filename)
	response, err := model.Generate(ctx, llm.GenerateRequest{
		System:   questionPrompt,
		Messages: []llm.Message{{Role: "user", Content: userTurn(request, parsed)}},
		Effort:   effort,
	})
	if err != nil {
		return Answer{Usage: response.Usage}, err
	}
	return Answer{Parts: []Part{{Text: response.Text}}, Usage: response.Usage}, nil
}

func userTurn(request Request, model *ast.Model) string {
	var builder strings.Builder
	if export, err := pipeline.RunPipelineExportJSON(request.Source, request.Filename); err == nil {
		fmt.Fprintf(&builder, "The JSON export of the model, with the diagnostics that the checks report for it now:\n\n```json\n%s\n```\n\n", export)
	}
	fmt.Fprintf(&builder, "The emod source of the model:\n\n```hcl\n%s\n```\n\n", strings.TrimSuffix(request.Source, "\n"))

	var facts strings.Builder
	for _, element := range query.Elements(model) {
		if holdsWord(request.Question, element.Name) {
			writeFacts(&facts, model, element)
		}
	}
	if facts.Len() > 0 {
		fmt.Fprintf(&builder, "The facts of the question, from the queries of emod for each element that the question names:\n\n%s", facts.String())
	}

	fmt.Fprintf(&builder, "The question:\n\n%s\n", request.Question)
	return builder.String()
}

func writeFacts(builder *strings.Builder, model *ast.Model, element query.Element) {
	if slices.Contains(query.ReferenceKinds, element.Kind) {
		references, err := query.References(model, element.Name, element.Kind)
		fmt.Fprintf(builder, "What references the %s %s (emod references --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(references, err))
	}
	downstream, err := query.Trace(model, element.Name, query.TraceOptions{Kind: element.Kind})
	fmt.Fprintf(builder, "What follows from the %s %s (emod trace --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(downstream, err))
	upstream, err := query.Trace(model, element.Name, query.TraceOptions{Kind: element.Kind, Upstream: true})
	fmt.Fprintf(builder, "What leads to the %s %s (emod trace --upstream --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(upstream, err))
}

func fact(answer any, err error) string {
	if err == nil {
		var encoded []byte
		encoded, err = json.Marshal(answer)
		if err == nil {
			return "```json\n" + string(encoded) + "\n```"
		}
	}
	return err.Error()
}

func holdsWord(text, word string) bool {
	for start := range len(text) {
		if strings.HasPrefix(text[start:], word) && isWordAt(text, start, start+len(word)) {
			return true
		}
	}
	return false
}

func isWordAt(text string, start, end int) bool {
	before, _ := utf8.DecodeLastRuneInString(text[:start])
	after, _ := utf8.DecodeRuneInString(text[end:])
	return !isWordRune(before) && !isWordRune(after)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
