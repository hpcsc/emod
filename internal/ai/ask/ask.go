package ask

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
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

const (
	citationStart     = "[["
	citationSeparator = ":"
	citationEnd       = "]]"
)

var citationPattern = regexp.MustCompile(regexp.QuoteMeta(citationStart) +
	`[ \t]*(` + strings.Join(kindNames(), "|") + `)[ \t]*` + regexp.QuoteMeta(citationSeparator) +
	`[ \t]*([^\[\]\n \t][^\[\]\n]*?)[ \t]*` + regexp.QuoteMeta(citationEnd))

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
	Text    string
	Element query.Element
	InModel bool
}

func Question(ctx context.Context, model llm.Model, effort llm.Effort, request Request) (Answer, error) {
	parsed, diagnostics := oracle.Parse(request.Source, request.Filename)
	parseErrors := make([]string, len(diagnostics))
	for i, entry := range diagnostics {
		parseErrors[i] = entry.String()
	}
	elements := query.Elements(parsed)
	response, err := model.Generate(ctx, llm.GenerateRequest{
		System:   systemPrompt(),
		Messages: []llm.Message{{Role: "user", Content: userTurn(request, parsed, strings.Join(parseErrors, "\n"), elements)}},
		Effort:   effort,
	})
	if err != nil {
		return Answer{Usage: response.Usage}, err
	}
	return Answer{Parts: partsOf(response.Text, elements), Usage: response.Usage}, nil
}

func systemPrompt() string {
	example := query.Element{Kind: query.KindEvent, Name: "OrderPlaced"}
	return questionPrompt + fmt.Sprintf("\n\nCite each element that you name with its kind and its name, as the facts and the export write them, also when the name holds spaces. Write %s for the %s %s. The kinds are %s. Write the name of a context, an aggregate or a slice as text, with no citation.",
		citation(example), example.Kind, example.Name, strings.Join(kindNames(), ", "))
}

func userTurn(request Request, model *ast.Model, parseError string, elements []query.Element) string {
	var builder strings.Builder
	if export, err := pipeline.RunPipelineExportJSON(request.Source, request.Filename); err == nil {
		fmt.Fprintf(&builder, "The JSON export of the model, with the diagnostics that the checks report for it now:\n\n```json\n%s\n```\n\n", export)
	}
	fmt.Fprintf(&builder, "The emod source of the model:\n\n```hcl\n%s\n```\n\n", strings.TrimSuffix(request.Source, "\n"))

	var facts strings.Builder
	for _, element := range elements {
		if holdsWord(request.Question, element.Name) {
			writeFacts(&facts, model, parseError, element)
		}
	}
	if facts.Len() > 0 {
		fmt.Fprintf(&builder, "The facts of the question, from the queries of emod for each element that the question names:\n\n%s", facts.String())
	}

	fmt.Fprintf(&builder, "The question:\n\n%s\n", request.Question)
	return builder.String()
}

func writeFacts(builder *strings.Builder, model *ast.Model, parseError string, element query.Element) {
	if slices.Contains(query.ReferenceKinds, element.Kind) {
		references, err := query.References(model, element.Name, element.Kind)
		fmt.Fprintf(builder, "What references the %s %s (emod references --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(parseError, references, err))
	}
	downstream, err := query.Trace(model, element.Name, query.TraceOptions{Kind: element.Kind})
	fmt.Fprintf(builder, "What follows from the %s %s (emod trace --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(parseError, downstream, err))
	upstream, err := query.Trace(model, element.Name, query.TraceOptions{Kind: element.Kind, Upstream: true})
	fmt.Fprintf(builder, "What leads to the %s %s (emod trace --upstream --kind %s):\n\n%s\n\n", element.Kind, element.Name, element.Kind, fact(parseError, upstream, err))
}

func fact(parseError string, answer any, err error) string {
	if parseError != "" {
		return parseError
	}
	if err == nil {
		var encoded []byte
		encoded, err = json.Marshal(answer)
		if err == nil {
			return "```json\n" + string(encoded) + "\n```"
		}
	}
	return err.Error()
}

func citation(element query.Element) string {
	return citationStart + string(element.Kind) + citationSeparator + element.Name + citationEnd
}

func kindNames() []string {
	names := make([]string, len(query.TraceKinds))
	for i, kind := range query.TraceKinds {
		names[i] = string(kind)
	}
	return names
}

func partsOf(text string, elements []query.Element) []Part {
	var parts []Part
	next := 0
	for _, at := range citationPattern.FindAllStringSubmatchIndex(text, -1) {
		parts = append(parts, namedParts(text[next:at[0]], elements)...)
		cited := query.Element{Kind: query.Kind(text[at[2]:at[3]]), Name: text[at[4]:at[5]]}
		parts = append(parts, citedPart(cited, elements))
		next = at[1]
	}
	return append(parts, namedParts(text[next:], elements)...)
}

func citedPart(cited query.Element, elements []query.Element) Part {
	if slices.Contains(elements, cited) {
		return Part{Text: cited.Name, Element: cited, InModel: true}
	}
	if named := slices.IndexFunc(elements, func(element query.Element) bool { return element.Name == cited.Name }); named >= 0 {
		return Part{Text: cited.Name, Element: elements[named], InModel: true}
	}
	return Part{Text: cited.Name, Element: cited}
}

func namedParts(text string, elements []query.Element) []Part {
	var parts []Part
	next := 0
	for start := range len(text) {
		if start < next {
			continue
		}
		named := wordElementAt(text, start, elements)
		if named.Name == "" {
			continue
		}
		if start > next {
			parts = append(parts, Part{Text: text[next:start]})
		}
		parts = append(parts, Part{Text: named.Name, Element: named, InModel: true})
		next = start + len(named.Name)
	}
	if next < len(text) {
		parts = append(parts, Part{Text: text[next:]})
	}
	return parts
}

func wordElementAt(text string, start int, elements []query.Element) query.Element {
	var longest query.Element
	for _, element := range elements {
		if len(element.Name) > len(longest.Name) && strings.HasPrefix(text[start:], element.Name) && isWordAt(text, start, start+len(element.Name)) {
			longest = element
		}
	}
	return longest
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
