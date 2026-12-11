package specs

import (
	"fmt"
	"strings"
)

const specsPrompt = `The user gives you a slice of an emod model and the rejection specs that the slice lacks, as numbered gaps. Write one spec for each gap. A spec states a history in given, the command of its gap in when, and in then the invariant of its gap that rejects the command.

Answer in the JSON form of the request.`

func systemPrompt(gaps sliceGaps) string {
	return specsPrompt
}

func userTurn(source string, gaps sliceGaps) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "The slice %q lacks these specs:\n", gaps.Slice.Name)
	for _, gap := range gaps.numbered {
		var names []string
		for _, invariant := range gap.Invariants {
			names = append(names, invariant.Name)
		}
		fmt.Fprintf(&builder, "Gap %d: when %s, then rejected by one of %s\n", gap.Number, gap.Command.Name, strings.Join(names, ", "))
	}

	return builder.String()
}
