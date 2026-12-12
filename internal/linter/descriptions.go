package linter

import (
	"fmt"
	"maps"
	"slices"
)

type Rule struct {
	Name        string
	Description string
}

// RuleDescription returns a human-readable description of the named lint rule.
// The error names the rule when no rule with that name exists.
func RuleDescription(name string) (string, error) {
	description, found := ruleDescriptions[name]
	if !found {
		return "", fmt.Errorf("unknown rule %q", name)
	}
	return description, nil
}

func Rules() []Rule {
	rules := make([]Rule, 0, len(ruleDescriptions))
	for _, name := range slices.Sorted(maps.Keys(ruleDescriptions)) {
		rules = append(rules, Rule{Name: name, Description: ruleDescriptions[name]})
	}
	return rules
}

var ruleDescriptions = map[string]string{
	// The two orphan rules are emitted by the validator, not the linter; they
	// are described here so `lint explain` covers every rule name the tool
	// can print.
	"orphan-command":               `A command no flow references is never exercised: nothing in the model shows what event it produces or which pathway invokes it. Either add a flow connecting the command to the event it yields, or remove the command.`,
	"orphan-event":                 `An event nothing produces cannot occur: no flow yields it, no external source emits it, and no translation delivers it. Either add the producing flow, source, or translation, or remove the event.`,
	"state-obsession":              `Events named with generic state-change suffixes like "Updated", "Changed", or "Modified" hide the business meaning of what happened. Prefer names that describe a specific business fact (e.g. "OrderShipped" instead of "OrderUpdated").`,
	"property-sourcing":            `An event named "<AggregateName><Field>Changed" tracks a single property change rather than a meaningful business event. This pattern means the event was derived from the current state of an aggregate rather than capturing what happened in the domain. Prefer an event that describes the business reason for the change.`,
	"command-in-disguise":          `Events named with suffixes like "Initiated" describe what was requested (a command) rather than what happened (an event). Events should describe facts that have already occurred, not intentions.`,
	"command-past-tense":           `Commands use the imperative mood — they express an intent (e.g. "PlaceOrder", "CancelReservation"). A name ending in "ed" (past tense) reads as something that already happened, not something being requested.`,
	"view-naming":                  `Views should have names ending in "View" so their purpose is clear in the model. For example, name a view "AvailableRoomsView" rather than just "AvailableRooms".`,
	"left-chair":                   `A command referenced by three or more flows (automations, translations, or manual flows) creates coupling — changes to that command's shape or semantics must be coordinated across multiple pathways. Consider splitting into specialized commands per use case.`,
	"god-view":                     `A view that subscribes to five or more events is likely trying to do too much. Split into smaller, more focused views that serve specific read needs.`,
	"clickbait-event":              `An event with a single ID field (e.g. "OrderId") and no additional domain data is a "clickbait event" — it announces that something happened but carries no information about what or why. Either add domain-relevant fields or inline the identifier into the parent event.`,
	"dcb-in-aggregate-mode":        `DCB-style constructs (tags on events, decides_on on commands, slices directly under a context) should only appear in contexts using "dcb" or "mixed" mode. Using them in an "aggregate" context suggests a misunderstanding of the modeling paradigm.`,
	"aggregate-in-dcb-mode":        `Aggregate blocks contain slices and represent the traditional aggregate modeling style. They should not appear in a context declared as "dcb" mode, which expects a decision-based modeling approach.`,
	"dcb/untagged-event":           `In DCB and mixed modes, every event must declare at least one tag. Tags are required because the routing infrastructure relies on them to deliver events to the correct command handlers via decides_on predicates.`,
	"dcb/query-too-broad":          `A command with a decides_on that references more than 5 event types or lacks a where clause (predicate) may read too much data and couple the command to many event shapes. This can lead to performance issues and unnecessary retriggering. Prefer narrower queries with explicit predicates.`,
	"dcb/single-tag-everywhere":    `When all commands in a DCB or mixed-mode context use only one distinct tag key across their decides_on predicates, the tag dimension is not being used to express different routing concerns. Consider introducing additional tag keys to better capture the diversity of business decisions.`,
	"dcb/orphan-tag-key":           `A tag key declared on events but never referenced in any command's decides_on predicate is an "orphan" — it adds metadata to events without ever being used for routing. Either add a command that routes on this tag key, or remove it from the events.`,
	"automation/missing-todo-list": `An automation with no "reads" entry runs straight from its activation to a command, so the model holds no todo list: nothing in it shows what work is outstanding, and retry and idempotency have nowhere to live. An automation on a schedule leaves more unsaid still — the model does not state what the processor wakes up to act on. The entry stays optional so an automation can be sketched before the view it consults exists; project a view of pending work and name it in a "reads" entry.`,
	"view/never-read":             `A view exists to be read, and one no "reads" entry names anywhere in the model is a read model with no reader: it draws on the diagram and carries fields, but nothing states who acts on it. A view legitimately takes one of two shapes — a screen reads it, through the "reads" of a "shows" block, or a processor reads it as its todo list, an automation's or a translation's "reads". Give it one of those, or remove the view. The rule fires only when the model already states at least one "reads", so a model that has not adopted the concept reports nothing. It also stays silent for the whole model while some "reads" names a view no slice declares: that name is reported where it is written, and nothing here can tell which view it was meant to be, so fix that reference and run again.`,
	"flow/rejection-without-spec": `A rejection edge on the timeline says a command can be refused by an invariant, but nothing in the model shows the scenario in which it is. Write a spec on the same slice whose "when" names that command and whose "then" is a rejection naming that invariant. The search is deliberately slice-local: a spec in another slice describes another slice's behaviour.`,
	"spec/outcome-without-spec":   `A flow entry "command -> event:" states that a command can produce an event, but nothing in the model shows the scenario in which it does. The rule reports the entry when a spec on the same slice names the command in its "when": the command has scenarios, and none of them states this outcome. Write a spec on that slice whose "when" names the command and whose "then" list names the event, alone or beside other events. A spec whose "then" is "rejected(...)", "view(...)" or "command(...)" names no event, so it does not stop the finding. The search is deliberately slice-local: a spec in another slice does not count, because it describes another slice's behaviour. A command that no spec on the slice names in its "when" gets no finding from this rule.`,
	"spec/command-without-spec":   `A command no spec exercises has nothing stating the scenarios it must satisfy. Write a spec whose "when" names this command to describe at least one outcome of invoking it. The rule fires only when the model already states at least one spec elsewhere, so a model that has not adopted specs reports nothing.`,
	"spec/no-rejection-path":      `A command exercised by one or more specs but with no rejection scenario among them has only happy-path coverage — nothing in the model states what the command refuses. Write a spec whose "when" names this command and whose "then" is a rejection naming an invariant the command's scope declares.`,
	"spec/invariant-never-exercised": `An invariant no "then rejected" spec references in its own scope is never exercised — nothing in the model pins it to a scenario where it should hold. Pick a command in the same scope and write a spec whose "when" names that command and whose "then" is a rejection naming this invariant.`,
	"wire/type-format":               `An event's wire type is the identifier a consumer outside the model routes by, and CloudEvents asks that it read as reverse-DNS kebab-case: two or more dot-separated segments, each built from lowercase letters, digits and inner hyphens, as in "com.acme.reservations.room-reserved". The rule is informational — a wire type that does not follow the convention is still valid, and only an event that states one can trip it — but a consistent shape is what lets a schema registry and a router treat every event the same way.`,
	"screen/missing-image-asset":     `A screen's "image" is the path of its mockup, relative to the .emod file. The rule warns when that path leads to no file: nothing is there, a directory is there, or a link leads to nothing. Only "emod lint" and "emod validate" run it, because they read the model from a file; the viewer, the desktop app, the editor and the MCP tools do not. Like every warning, it makes "emod validate" exit 1, but the model still parses, exports and draws, so a model can name its mockups before anyone draws them. Add the file, or correct the path.`,
	"bed":                            `Bed is the anti-pattern of one screen that issues many commands: a page that tries to be several pages. The rule counts the distinct commands that the "command" entries of the shows blocks of a screen issue across the whole model, and warns at the screen declaration when the count reaches 3, the threshold of left-chair. A command that two appearances both issue counts one time, and a command that a slice declares or an automation issues does not count. A screen whose commands express one intent is still valid, so the rule is a warning: consider whether the screen is several screens, or whether its commands express one intent.`,
	"screen/never-shown":             `A screen exists to be shown: a model declares it one time, at the top level, and each slice that uses the page states an appearance in a shows block. A screen that no shows block names appears nowhere on the timeline, often because its last appearance went and the declaration stayed. Show it in the slice where a person uses it, or remove the declaration. A shows block with no command is still an appearance: a screen that only shows data is valid. The rule stays silent while a shows block names a screen that the model does not declare, or names no screen yet: the parser or the validator reports that block where it is written, and nothing here can tell which screen it meant.`,
	"spec/given-outside-boundary": `A spec's "given" assumes history the boundary under test cannot see. In aggregate mode the boundary is the aggregate: a spec may only name events its own aggregate's slices declare. In DCB mode the boundary is the "when" command's decides_on: the given events must appear in the list of events the command queries, and where that query requires a "tag(key, field)" term to hold, a given event's payload must not state a different value for the tagged field than the "when" payload does — such an event is tagged out of the query the command runs. The given side is read through the field the event's own tags block binds the key to, the "when" side under the field the term names. Only the terms the query requires are checked, meaning a term on its own or one joined by "&&": under "||" a single disagreement does not put the event outside the query, and under "!" it argues the opposite, so neither is reported. A payload that leaves the tagged field out, states it twice, or states it as a different kind of literal is not compared either, because a spec is an example rather than an instance.`,
}
