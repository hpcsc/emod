package textdiff

import (
	"fmt"
	"slices"
	"strings"
)

const contextLines = 3

const (
	kept    = ' '
	removed = '-'
	added   = '+'
)

func Unified(before, after string) string {
	lines := script(linesOf(before), linesOf(after))
	var builder strings.Builder
	for first := nextChange(lines, 0); first < len(lines); {
		last := lastChangeOfHunk(lines, first)
		to := min(len(lines), last+1+contextLines)
		writeHunk(&builder, lines, max(0, first-contextLines), to)
		first = nextChange(lines, to)
	}
	return builder.String()
}

func linesOf(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func script(before, after []string) []string {
	ids := map[string]int{}
	idsOf := func(texts []string) []int {
		result := make([]int, len(texts))
		for i, text := range texts {
			id, found := ids[text]
			if !found {
				id = len(ids)
				ids[text] = id
			}
			result[i] = id
		}
		return result
	}
	a, b := idsOf(before), idsOf(after)

	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	kinds := slices.Repeat([]byte{kept}, prefix)
	kinds = append(kinds, align(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])...)
	kinds = append(kinds, slices.Repeat([]byte{kept}, suffix)...)

	lines := make([]string, 0, len(kinds))
	i, j := 0, 0
	for _, kind := range kinds {
		switch kind {
		case kept:
			lines = append(lines, string(kept)+before[i])
			i++
			j++
		case removed:
			lines = append(lines, string(removed)+before[i])
			i++
		default:
			lines = append(lines, string(added)+after[j])
			j++
		}
	}
	return lines
}

func align(a, b []int) []byte {
	switch {
	case len(a) == 0:
		return slices.Repeat([]byte{added}, len(b))
	case len(a) == 1:
		at := slices.Index(b, a[0])
		if at < 0 {
			return append([]byte{removed}, slices.Repeat([]byte{added}, len(b))...)
		}
		kinds := slices.Repeat([]byte{added}, at)
		kinds = append(kinds, kept)
		return append(kinds, slices.Repeat([]byte{added}, len(b)-at-1)...)
	}

	middle := len(a) / 2
	forward := commonLengths(a[:middle], b)
	backward := commonLengths(reversed(a[middle:]), reversed(b))
	common := func(split int) int { return forward[split] + backward[len(b)-split] }
	split := 0
	for j := range len(b) + 1 {
		if common(j) > common(split) {
			split = j
		}
	}
	return append(align(a[:middle], b[:split]), align(a[middle:], b[split:])...)
}

func commonLengths(a, b []int) []int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for i := range a {
		for j := range b {
			if a[i] == b[j] {
				current[j+1] = previous[j] + 1
			} else {
				current[j+1] = max(current[j], previous[j+1])
			}
		}
		previous, current = current, previous
	}
	return previous
}

func reversed(ids []int) []int {
	result := slices.Clone(ids)
	slices.Reverse(result)
	return result
}

func nextChange(lines []string, from int) int {
	for from < len(lines) && lines[from][0] == kept {
		from++
	}
	return from
}

func lastChangeOfHunk(lines []string, first int) int {
	last := first
	for {
		next := nextChange(lines, last+1)
		if next == len(lines) || next-last-1 > 2*contextLines {
			return last
		}
		last = next
	}
}

func writeHunk(builder *strings.Builder, lines []string, from, to int) {
	beforeStart, afterStart := 1, 1
	for _, earlier := range lines[:from] {
		if earlier[0] != added {
			beforeStart++
		}
		if earlier[0] != removed {
			afterStart++
		}
	}
	beforeCount, afterCount := 0, 0
	for _, hunkLine := range lines[from:to] {
		if hunkLine[0] != added {
			beforeCount++
		}
		if hunkLine[0] != removed {
			afterCount++
		}
	}
	if beforeCount == 0 {
		beforeStart--
	}
	if afterCount == 0 {
		afterStart--
	}

	fmt.Fprintf(builder, "@@ -%d,%d +%d,%d @@\n", beforeStart, beforeCount, afterStart, afterCount)
	for _, hunkLine := range lines[from:to] {
		builder.WriteString(hunkLine)
		if !strings.HasSuffix(hunkLine, "\n") {
			builder.WriteString("\n\\ No newline at end of file\n")
		}
	}
}
