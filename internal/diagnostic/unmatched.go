package diagnostic

func Added(before, after []*Entry) []*Entry {
	return unmatched(after, before)
}

func Removed(before, after []*Entry) []*Entry {
	return unmatched(before, after)
}

func unmatched(entries, others []*Entry) []*Entry {
	available := make(map[Entry]int, len(others))
	for _, other := range others {
		available[withoutPosition(other)]++
	}

	var result []*Entry
	for _, entry := range entries {
		key := withoutPosition(entry)
		if available[key] > 0 {
			available[key]--
			continue
		}
		result = append(result, entry)
	}
	return result
}

func withoutPosition(entry *Entry) Entry {
	return Entry{Message: entry.Message, Severity: entry.Severity, RuleName: entry.RuleName}
}
