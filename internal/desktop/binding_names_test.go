//go:build unit

package desktop_test

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The desktop frontend reaches these services through bindings generated from
// the Go source, and calls them by name. Nothing else connects the two:
// renaming an exported method here leaves every Go and JS suite green while the
// assembled desktop app imports a method that no longer exists, and the window
// comes up blank with no error. This reads the names off both sides and
// requires them to agree, the way internal/diagram pins the viewer's palette
// against the exporters'.
func TestBindingNames(t *testing.T) {
	// Derived rather than listed: a service added to main.go and called from the
	// frontend would otherwise get no method guard, and nothing would say so.
	for _, receiver := range servicesRegisteredBy(t, "../../cmd/emod-desktop/main.go") {
		t.Run("every "+receiver+" method the frontend calls is exported by Go", func(t *testing.T) {
			methods := exportedMethodsOnReceiver(t, receiver)
			called := methodsCalledBy(t, "../frontend/desktop/platform.desktop.js", receiver)

			require.NotEmpty(t, methods, "no file in this package declares exported "+receiver+" methods")
			require.NotEmpty(t, called, "platform.desktop.js must call the generated "+receiver+" bindings")
			require.Subset(t, methods, called,
				"platform.desktop.js calls a "+receiver+" method Go does not export")
		})
	}
}

func exportedMethodsOnReceiver(t *testing.T, receiver string) []string {
	t.Helper()

	var methods []string
	for _, path := range packageSourceFiles(t) {
		methods = append(methods, exportedMethodsOn(t, path, receiver)...)
	}
	sort.Strings(methods)

	return methods
}

// Every non-test file in the package, unioned: the convention is that a type and
// its methods live in one file, and scanning them all means a method that broke
// that convention still counts here rather than silently losing its guard.
func packageSourceFiles(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	var paths []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			paths = append(paths, entry.Name())
		}
	}

	return paths
}

// Importing a service in the frontend and registering it with the app are two
// separate edits, and only the second is what makes `wails3 generate bindings`
// emit it. Dropping a registration leaves every Go and JS suite green while the
// generated index stops exporting that service and the window fails on an
// import it cannot resolve — the same silent-blank-window failure the method
// guard above exists for.
func TestServiceRegistrations(t *testing.T) {
	t.Run("every service the frontend imports is registered with the app", func(t *testing.T) {
		registered := servicesRegisteredBy(t, "../../cmd/emod-desktop/main.go")
		imported := servicesImportedBy(t, "../frontend/desktop/platform.desktop.js")

		require.NotEmpty(t, registered, "main.go must register at least one service")
		require.NotEmpty(t, imported, "platform.desktop.js must import at least one service")
		require.Subset(t, registered, imported,
			"platform.desktop.js imports a service main.go does not register with the app")
	})
}

// A service is registered either as a literal or as a variable holding one,
// which is what the shell does for the service whose state its close hook and
// its quit veto read back. Resolving the variable to the type it was declared
// with is what keeps the second shape covered — and it is not optional: a
// service the frontend imports that this cannot name fails the comparison
// below rather than quietly losing its guards.
func servicesRegisteredBy(t *testing.T, path string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	source := string(raw)

	declared := map[string]string{}
	for _, m := range regexp.MustCompile(`(\w+)\s*:?=\s*(?:&desktop\.(\w+)\{|desktop\.New(\w+)\()`).FindAllStringSubmatch(source, -1) {
		if m[2] != "" {
			declared[m[1]] = m[2]
		} else {
			declared[m[1]] = m[3]
		}
	}

	var names []string
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`application\.NewService\((?:&desktop\.(\w+)\{|(\w+)\))`).FindAllStringSubmatch(source, -1) {
		name := m[1]
		if name == "" {
			name = declared[m[2]]
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

func servicesImportedBy(t *testing.T, path string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	// Every block, not just the first: splitting the import in two would
	// otherwise narrow this guard to whichever half came first.
	blocks := regexp.MustCompile(`import \{([^}]*)\} from '\.\./bindings/[^']*'`).FindAllStringSubmatch(string(raw), -1)
	require.NotEmpty(t, blocks, "platform.desktop.js must import the generated bindings by name")

	var names []string
	for _, block := range blocks {
		for _, name := range strings.Split(block[1], ",") {
			if trimmed := strings.TrimSpace(name); trimmed != "" {
				names = append(names, trimmed)
			}
		}
	}
	sort.Strings(names)

	return names
}

func exportedMethodsOn(t *testing.T, path, receiver string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	pattern := regexp.MustCompile(`func \(\w+ \*` + receiver + `\) ([A-Z]\w*)\(`)
	var names []string
	for _, m := range pattern.FindAllStringSubmatch(string(raw), -1) {
		names = append(names, m[1])
	}
	sort.Strings(names)

	return names
}

func methodsCalledBy(t *testing.T, path, receiver string) []string {
	t.Helper()

	return uniqueMatches(t, path, regexp.MustCompile(receiver+`\.([A-Z]\w*)\(`))
}

// The frontend reads each answer's fields by name off a decoded object, and Go
// writes them from struct tags. Renaming a key on one side is invisible to both
// compilers and to every suite: the reader simply gets undefined, and the window
// renders nothing or saves nowhere, which is the same silent failure the guards
// above exist for. Each pair is checked where the decode happens — the opened
// file reaches viewer.js as an object, while the saved one is unwrapped by the
// desktop platform module before the viewer ever sees it.
func TestServiceWireKeys(t *testing.T) {
	t.Run("every field the viewer reads off an opened file is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "file_service.go", "openedFile")
		read := fieldsReadBy(t, "../frontend/static/viewer.js", "opened")

		require.NotEmpty(t, written, "file_service.go must tag the fields it puts on the wire")
		require.NotEmpty(t, read, "viewer.js must read the opened file's fields")
		require.Subset(t, written, read,
			"viewer.js reads a field of the opened file that file_service.go does not write")
	})

	t.Run("every field the desktop platform reads off a saved file is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "file_service.go", "savedFile")
		read := fieldsReadBy(t, "../frontend/desktop/platform.desktop.js", "saved")

		require.NotEmpty(t, written, "file_service.go must tag the fields it puts on the wire")
		require.NotEmpty(t, read, "platform.desktop.js must read the saved file's fields")
		require.Subset(t, written, read,
			"platform.desktop.js reads a field of the saved file that file_service.go does not write")
	})

	t.Run("the settings dialog reads each setting the service writes, and no other", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "settings")
		read := settingsReadBy(t, "../frontend/desktop/ai-settings.js")

		require.NotEmpty(t, written, "ai_service.go must tag the settings it puts on the wire")
		require.ElementsMatch(t, written, read,
			"ai-settings.js reads a setting that ai_service.go does not write, or shows no field for one it writes")
	})

	t.Run("the settings dialog reads each field of a setting that the service writes, and no other", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "setting")
		read := settingFieldsReadBy(t, "../frontend/desktop/ai-settings.js")

		require.NotEmpty(t, written, "ai_service.go must tag the fields of a setting it puts on the wire")
		require.ElementsMatch(t, written, read,
			"ai-settings.js reads a field of a setting that ai_service.go does not write, or ignores one it writes")
	})

	t.Run("the settings dialog sends each field that the service reads off a request, and no other", func(t *testing.T) {
		read := jsonKeysWrittenFor(t, "ai_service.go", "fieldValues")
		sent := fieldsSentBy(t, "../frontend/desktop/ai-settings.js")

		require.NotEmpty(t, read, "ai_service.go must tag the fields of a request it reads off the wire")
		require.ElementsMatch(t, read, sent,
			"ai-settings.js sends a field that ai_service.go does not read, or ai_service.go reads a field that the dialog does not send")
	})

	t.Run("every field the settings dialog reads off the source of the API key is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "keySource")
		read := fieldsReadBy(t, "../frontend/desktop/ai-settings.js", `\bkeySource`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the source of the API key it puts on the wire")
		require.NotEmpty(t, read, "ai-settings.js must read the source, the variable and the host off the source of the API key")
		require.Subset(t, written, read,
			"ai-settings.js reads a field of the source of the API key that ai_service.go does not write")
	})

	t.Run("every field the AI panel reads off the status is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "status")
		read := fieldsReadBy(t, "../frontend/desktop/ai-panel.js", `\bstatus`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the status it puts on the wire")
		require.NotEmpty(t, read, "ai-panel.js must read whether AI is configured off the status")
		require.Subset(t, written, read,
			"ai-panel.js reads a field of the status that ai_service.go does not write")
	})

	t.Run("every field the chat reads off a proposal is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "proposal")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\bproposal`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the proposal it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the notes and the diff off the proposal")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of the proposal that ai_service.go does not write")
	})

	t.Run("the chat sends each key of a focus that the service reads, and no other", func(t *testing.T) {
		read := jsonKeysWrittenFor(t, "ai_service.go", "focus")
		sent := focusKeysSentBy(t, "../frontend/desktop/ai-chat.js")

		require.NotEmpty(t, sent, "ai-chat.js must send the kind and the name of the selected node")
		require.ElementsMatch(t, read, sent,
			"ai-chat.js sends a key of a focus that ai_service.go does not read, or ai_service.go reads a key that the chat does not send")
	})

	t.Run("the chat sends each key of an edit request that the service reads, and no other", func(t *testing.T) {
		read := jsonKeysWrittenFor(t, "ai_service.go", "editRequest")
		sent := requestKeysSentBy(t, "../frontend/desktop/ai-chat.js", "editRequestOf")

		require.NotEmpty(t, sent, "ai-chat.js must send the instruction, the source and the conversion of an edit request")
		require.ElementsMatch(t, read, sent,
			"ai-chat.js sends a key of an edit request that ai_service.go does not read, or ai_service.go reads a key that the chat does not send")
	})

	t.Run("the chat sends each key of a review request that the service reads, and no other", func(t *testing.T) {
		read := jsonKeysWrittenFor(t, "ai_service.go", "reviewRequest")
		sent := requestKeysSentBy(t, "../frontend/desktop/ai-chat.js", "reviewRequestOf")

		require.NotEmpty(t, sent, "ai-chat.js must send the source and the file name of a review request")
		require.ElementsMatch(t, read, sent,
			"ai-chat.js sends a key of a review request that ai_service.go does not read, or ai_service.go reads a key that the chat does not send")
	})

	t.Run("every field the chat reads off a review report is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "reviewReport")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\breviewReport`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the review report it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the findings, the count below the threshold and the threshold off a review report")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of a review report that ai_service.go does not write")
	})

	t.Run("every field the findings of a review read off a finding is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "finding")
		read := fieldsReadBy(t, "../frontend/desktop/ai-findings.js", `\bfinding`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of a finding it puts on the wire")
		require.Subset(t, read, []string{"node_line", "node_column"}, "ai-findings.js must read the place of the node of a finding, which the diagram marks")
		require.Subset(t, written, read,
			"ai-findings.js reads a field of a finding that ai_service.go does not write")
	})

	t.Run("every field the findings of a review read off a review report is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "reviewReport")
		read := fieldsReadBy(t, "../frontend/desktop/ai-findings.js", `\breviewReport`)

		require.NotEmpty(t, read, "ai-findings.js must read the findings off a review report")
		require.Subset(t, written, read,
			"ai-findings.js reads a field of a review report that ai_service.go does not write")
	})

	t.Run("the findings of a review send each key of a move request that the service reads, and no other", func(t *testing.T) {
		read := jsonKeysWrittenFor(t, "ai_service.go", "moveRequest")
		sent := requestKeysSentBy(t, "../frontend/desktop/ai-findings.js", "moveRequestOf")

		require.NotEmpty(t, sent, "ai-findings.js must send the source, the file name and the findings of a move")
		require.ElementsMatch(t, read, sent,
			"ai-findings.js sends a key of a move request that ai_service.go does not read, or ai_service.go reads a key that ai-findings.js does not send")
	})

	t.Run("every field the findings of a review read off the answer of a move is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "movedFindings")
		read := fieldsReadBy(t, "../frontend/desktop/ai-findings.js", `\bmoved`)

		require.NotEmpty(t, read, "ai-findings.js must read the findings off the answer of a move")
		require.Subset(t, written, read,
			"ai-findings.js reads a field of the answer of a move that ai_service.go does not write")
	})

	t.Run("every field the chat reads off a change is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "change")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\bchange`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of a change it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the action, the kind, the name and the focus off a change")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of a change that ai_service.go does not write")
	})

	t.Run("every field the chat reads off a report of an attempt is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "attemptReport")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\breport`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of a report of an attempt it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the call, the attempt, the bound and the new findings off a report")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of a report of an attempt that ai_service.go does not write")
	})

	t.Run("every field the chat reads off the answer of a question is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "answer")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\banswer`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the answer of a question it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the parts off the answer of a question")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of the answer of a question that ai_service.go does not write")
	})

	t.Run("every field the chat reads off a part of an answer is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "answerPart")
		read := fieldsReadBy(t, "../frontend/desktop/ai-chat.js", `\bpart`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of a part of an answer it puts on the wire")
		require.NotEmpty(t, read, "ai-chat.js must read the text off a part of an answer")
		require.Subset(t, written, read,
			"ai-chat.js reads a field of a part of an answer that ai_service.go does not write")
	})

	t.Run("every field the AI panel reads off the tokens of an edit is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "usage")
		read := fieldsReadBy(t, "../frontend/desktop/ai-panel.js", `\busage`)

		require.NotEmpty(t, written, "ai_service.go must tag the tokens of an edit it puts on the wire")
		require.NotEmpty(t, read, "ai-panel.js must read the input tokens and the output tokens off an edit")
		require.Subset(t, written, read,
			"ai-panel.js reads a field of the tokens of an edit that ai_service.go does not write")
	})

	t.Run("every field the AI panel reads off the answer of a call is a key of a proposal, of a failed call, of the answer of a question and of a review report", func(t *testing.T) {
		read := fieldsReadBy(t, "../frontend/desktop/ai-panel.js", `\banswer`)

		require.NotEmpty(t, read, "ai-panel.js must read the tokens off the answer of a call")
		require.Subset(t, jsonKeysWrittenFor(t, "ai_service.go", "proposal"), read,
			"ai-panel.js reads a field of the answer of a call that a proposal in ai_service.go does not carry")
		require.Subset(t, jsonKeysWrittenFor(t, "ai_service.go", "failedCall"), read,
			"ai-panel.js reads a field of the answer of a call that a failed call in ai_service.go does not carry")
		require.Subset(t, jsonKeysWrittenFor(t, "ai_service.go", "answer"), read,
			"ai-panel.js reads a field of the answer of a call that the answer of a question in ai_service.go does not carry")
		require.Subset(t, jsonKeysWrittenFor(t, "ai_service.go", "reviewReport"), read,
			"ai-panel.js reads a field of the answer of a call that a review report in ai_service.go does not carry")
	})

	t.Run("every field the settings dialog reads off a check is a key the service writes", func(t *testing.T) {
		written := jsonKeysWrittenFor(t, "ai_service.go", "check")
		read := fieldsReadBy(t, "../frontend/desktop/ai-settings.js", `\bchecked`)

		require.NotEmpty(t, written, "ai_service.go must tag the fields of the check it puts on the wire")
		require.NotEmpty(t, read, "ai-settings.js must read the text and the tokens off the check")
		require.Subset(t, written, read,
			"ai-settings.js reads a field of the check that ai_service.go does not write")
	})
}

func jsonKeysWrittenFor(t *testing.T, path, structName string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	body := regexp.MustCompile(`type ` + structName + ` struct \{([^}]*)\}`).FindStringSubmatch(string(raw))
	require.Len(t, body, 2, path+" must declare "+structName)

	return uniqueMatchesIn(body[1], regexp.MustCompile("`json:\"(\\w+)\""))
}

func settingsReadBy(t *testing.T, path string) []string {
	t.Helper()

	fieldTableKeys := uniqueMatches(t, path, regexp.MustCompile(`\bkey: '(\w+)'`))
	named := fieldsReadBy(t, path, `\bsettings`)

	return uniqueMatchesIn(strings.Join(append(fieldTableKeys, named...), " "), regexp.MustCompile(`(\w+)`))
}

func fieldsSentBy(t *testing.T, path string) []string {
	t.Helper()

	fieldTableKeys := uniqueMatches(t, path, regexp.MustCompile(`\bkey: '(\w+)'`))
	addedControls := uniqueMatches(t, path, regexp.MustCompile(`\bcontrols\.(\w+) =`))

	return uniqueMatchesIn(strings.Join(append(fieldTableKeys, addedControls...), " "), regexp.MustCompile(`(\w+)`))
}

func focusKeysSentBy(t *testing.T, path string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	body := regexp.MustCompile(`function selectedFocus\(\) \{([\s\S]*?)\n  \}`).FindStringSubmatch(string(raw))
	require.Len(t, body, 2, path+" must declare selectedFocus")

	return uniqueMatchesIn(body[1], regexp.MustCompile(`(\w+): node\.`))
}

func requestKeysSentBy(t *testing.T, path, function string) []string {
	t.Helper()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)

	body := regexp.MustCompile(`function ` + function + `\(call\) \{([\s\S]*?)\n  \}`).FindStringSubmatch(string(raw))
	require.Len(t, body, 2, path+" must declare "+function)

	literalKeys := uniqueMatchesIn(body[1], regexp.MustCompile(`(?m)^\s+(\w+):`))
	addedKeys := uniqueMatchesIn(body[1], regexp.MustCompile(`request\.(\w+) =`))

	return append(literalKeys, addedKeys...)
}

func settingFieldsReadBy(t *testing.T, path string) []string {
	t.Helper()

	named := fieldsReadBy(t, path, `\bsetting`)
	indexed := uniqueMatches(t, path, regexp.MustCompile(`\bsettings\[[^\]]+\]\.(\w+)`))
	ofNamedSetting := uniqueMatches(t, path, regexp.MustCompile(`\bsettings\.\w+\.(\w+)`))

	return uniqueMatchesIn(strings.Join(append(append(named, indexed...), ofNamedSetting...), " "), regexp.MustCompile(`(\w+)`))
}

func fieldsReadBy(t *testing.T, path, receiver string) []string {
	t.Helper()

	// error is the failure envelope rather than a field of a file that opened.
	read := uniqueMatches(t, path, regexp.MustCompile(receiver+`\.(\w+)`))
	kept := read[:0]
	for _, name := range read {
		if name != "error" {
			kept = append(kept, name)
		}
	}

	return kept
}
