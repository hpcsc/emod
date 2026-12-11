package review

import (
	"fmt"
	"strings"

	"github.com/hpcsc/emod/internal/diagnostic"
	"github.com/hpcsc/emod/internal/linter"
)

const reviewPrompt = `You review an event model written in emod, a language for event models. Report each problem of meaning that lint cannot see: a problem that needs knowledge of the domain, of the meaning of a name, of a description or of the events of a spec. Lint owns each problem that a match on a name, a count or the structure of the model can find, and the checks of emod report those already.

The user turn holds the source of the model with the number of each line, the JSON export of the model, and the diagnostics that the checks of emod report for the source. Read the names, the descriptions and the intent from the source, and the structure from the JSON export.

Report each problem one time, as one finding on the one element of the model that it is about. Report only a problem that you can show from the model, and give a lower confidence when the model leaves the problem open. When the model has no problem of meaning, give an empty list of findings.`

var reviewRules = []struct {
	id      string
	meaning string
}{
	{id: "ai/hollow-event", meaning: "an event that names a step in the code, not a fact of the business"},
	{id: "ai/boundary-smell", meaning: "an aggregate or a context whose parts do not belong together, or one concern in two places"},
	{id: "ai/missing-event", meaning: "an outcome of a failure or a rejection that the business cares about, which no event records"},
	{id: "ai/missing-slice", meaning: "a gap between two slices, where a slice between them must exist"},
	{id: "ai/command-overloaded", meaning: "one command that does two jobs"},
	{id: "ai/weak-naming", meaning: "a name that passes the name rules of lint, but that does not say what the element means in the domain"},
	{id: "ai/language-drift", meaning: "two words for one concept across the model"},
	{id: "ai/unstated-invariant", meaning: "a business rule in a description or a field that no invariant states"},
	{id: "ai/spec-history-gap", meaning: "a spec whose given does not hold the history that its outcome needs"},
	{id: "ai/spec-contradicts-intent", meaning: "a spec whose name, or the description of its slice, contradicts its then"},
	{id: "ai/other", meaning: "a problem of meaning that no rule above names"},
}

const (
	kindContext     = "context"
	kindAggregate   = "aggregate"
	kindSlice       = "slice"
	kindCommand     = "command"
	kindEvent       = "event"
	kindView        = "view"
	kindAutomation  = "automation"
	kindTranslation = "translation"
	kindInvariant   = "invariant"
	kindSpec        = "spec"
)

var kinds = []string{kindContext, kindAggregate, kindSlice, kindCommand, kindEvent, kindView, kindAutomation, kindTranslation, kindInvariant, kindSpec}

var severities = []struct {
	name     string
	severity diagnostic.Severity
	when     string
}{
	{name: "warning", severity: diagnostic.Warning, when: "the model is wrong for the domain as it stands"},
	{name: "info", severity: diagnostic.Info, when: "the model can be clearer, or the problem depends on a fact that the model does not give"},
}

var concepts = []struct {
	term    string
	meaning string
}{
	{term: "model", meaning: "the root block of a file; it names the system that the model describes"},
	{term: "context", meaning: "a bounded context; it holds aggregates, or slices directly when its mode is dcb or mixed"},
	{term: "mode", meaning: "the style of the consistency boundaries of a context: aggregate (the default), dcb or mixed"},
	{term: "aggregate", meaning: "a consistency boundary inside a context; it holds slices and its invariants"},
	{term: "invariants", meaning: "the business rules that an aggregate, or a context in mode dcb, keeps true; each entry is a name and a statement of the rule"},
	{term: "slice", meaning: "one use case, one step of the timeline; it holds the commands, events, views, automations, translations and specs of the step"},
	{term: "description", meaning: "the prose of an element, which states its intent"},
	{term: "screen", meaning: "a place where a person reads views and sends commands, declared one time at the top of the model"},
	{term: "shows", meaning: "a block of a slice that shows a screen, with the views that it reads and the commands that it sends"},
	{term: "command", meaning: "an intent to change the system, named in the imperative mood"},
	{term: "event", meaning: "a fact that happened, named in the past tense, with the fields that it records"},
	{term: "view", meaning: "a read model that subscribes to events"},
	{term: "automation", meaning: "a processor that an event or a schedule wakes; it reads its todo list and sends a command"},
	{term: "translation", meaning: "the integration of an external system: it reads a view, sends a command and records the event that it holds"},
	{term: "flow", meaning: "the edges of a slice: the event that a command records, and the invariant that can reject the command"},
	{term: "spec", meaning: "a given-when-then scenario of a slice: the history of events (given), the command or the event (when), and the events, the rejection, the view or the command that follow (then)"},
	{term: "tags", meaning: "the keys of an event that a decision of a command routes on, in mode dcb or mixed"},
	{term: "decides_on", meaning: "the events and the tag predicate that a command reads to decide, in mode dcb or mixed"},
}

func systemPrompt() string {
	var builder strings.Builder
	builder.WriteString(reviewPrompt)

	builder.WriteString("\n\nThe concepts of emod:\n\n")
	for _, concept := range concepts {
		fmt.Fprintf(&builder, "- %s: %s\n", concept.term, concept.meaning)
	}

	builder.WriteString("\nThe review rules. Give each finding the rule ID of the one rule that it reports:\n\n")
	for _, rule := range reviewRules {
		fmt.Fprintf(&builder, "- %s: %s\n", rule.id, rule.meaning)
	}

	builder.WriteString("\nThe lint rules. Lint reports each of these concerns, so a finding never reports one of them:\n\n")
	for _, rule := range linter.Rules() {
		fmt.Fprintf(&builder, "- %s: %s\n", rule.Name, rule.Description)
	}

	fmt.Fprintf(&builder, "\nName the element of each finding by its kind and by its name as the model declares it. The kind is one of %s. A screen and the model are not elements of a finding.\n", strings.Join(kinds, ", "))
	builder.WriteString("\nGive the element an empty scope when its name alone picks it from the elements of its kind. When two elements of the kind have the name, give as the scope the name of the slice, the aggregate or the context that declares the one that the finding is about.\n")

	builder.WriteString("\nGive each finding one of these severities, never error:\n\n")
	for _, severity := range severities {
		fmt.Fprintf(&builder, "- %s: %s\n", severity.name, severity.when)
	}

	builder.WriteString("\nWrite the message of a finding as one sentence that says what is wrong and why. Write the direction as the way to a fix in words, not as emod source. Write the evidence as what in the model shows the problem. Give the confidence as a number from 0.0 to 1.0.\n")
	return builder.String()
}

func userTurn(source, exported string, diagnostics []*diagnostic.Entry) string {
	var builder strings.Builder
	builder.WriteString("The source of the model, with the number of each line before a tab:\n\n```\n")
	for i, line := range strings.Split(strings.TrimSuffix(source, "\n"), "\n") {
		fmt.Fprintf(&builder, "%d\t%s\n", i+1, line)
	}
	builder.WriteString("```\n\n")

	fmt.Fprintf(&builder, "The JSON export of the model:\n\n```json\n%s\n```\n\n", exported)

	fmt.Fprintf(&builder, "The checks of emod report %d diagnostics for the source, one on each line:\n\n", len(diagnostics))
	for _, entry := range diagnostics {
		fmt.Fprintf(&builder, "%s\n", entry.String())
	}
	return builder.String()
}
