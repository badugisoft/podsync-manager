package config

import (
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type tomlEntry struct {
	Key          string
	LeadingLines []string
	RawText      string
}

type tomlSection struct {
	Header        string // "" for root/preamble
	RawHeader     string
	LeadingLines  []string
	Entries       []tomlEntry
	TrailingLines []string
}

type tomlDoc struct {
	Sections []*tomlSection
}

func parseTomlDoc(raw string) *tomlDoc {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	doc := &tomlDoc{}
	currentSec := &tomlSection{Header: ""}
	doc.Sections = append(doc.Sections, currentSec)

	var pendingLines []string

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			pendingLines = append(pendingLines, line)
			continue
		}

		if header, ok := parseTableHeader(trimmed); ok && !strings.HasPrefix(trimmed, "[[") {
			if len(pendingLines) > 0 {
				if len(currentSec.Entries) == 0 && currentSec.Header == "" && len(currentSec.LeadingLines) == 0 {
					currentSec.LeadingLines = append(currentSec.LeadingLines, pendingLines...)
					pendingLines = nil
				} else {
					// Move trailing blank/comment lines before next header into next section's LeadingLines
					// except keep blank lines if needed as section's LeadingLines.
					nextLeading := pendingLines
					pendingLines = nil
					sec := &tomlSection{
						Header:       header,
						RawHeader:    trimmed,
						LeadingLines: nextLeading,
					}
					doc.Sections = append(doc.Sections, sec)
					currentSec = sec
					continue
				}
			}

			sec := &tomlSection{
				Header:    header,
				RawHeader: trimmed,
			}
			doc.Sections = append(doc.Sections, sec)
			currentSec = sec
			continue
		}

		// Key-value entry
		key, valStart, ok := splitKeyValue(line)
		if !ok {
			pendingLines = append(pendingLines, line)
			continue
		}

		entryLines := []string{line}
		state := newTomlScanState()
		state.feed(valStart)
		for state.needsMore() && i+1 < len(lines) {
			i++
			nextLine := lines[i]
			entryLines = append(entryLines, nextLine)
			state.feed(nextLine)
		}

		currentSec.Entries = append(currentSec.Entries, tomlEntry{
			Key:          key,
			LeadingLines: pendingLines,
			RawText:      strings.Join(entryLines, "\n"),
		})
		pendingLines = nil
	}

	if len(pendingLines) > 0 {
		currentSec.TrailingLines = append(currentSec.TrailingLines, pendingLines...)
	}

	return doc
}

func parseTableHeader(trimmed string) (string, bool) {
	if !strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "[[") {
		return "", false
	}
	inSingle := false
	inDouble := false
	escaped := false
	for i := 1; i < len(trimmed); i++ {
		ch := trimmed[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble {
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch ch {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case ']':
			rest := strings.TrimSpace(trimmed[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", false
			}
			inner := strings.TrimSpace(trimmed[1:i])
			if inner == "" {
				return "", false
			}
			return inner, true
		}
	}
	return "", false
}

func splitKeyValue(line string) (string, string, bool) {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble {
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inDouble = false
			}
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			}
			continue
		}
		switch ch {
		case '"':
			inDouble = true
		case '\'':
			inSingle = true
		case '#':
			return "", "", false
		case '=':
			key := strings.TrimSpace(line[:i])
			if key == "" {
				return "", "", false
			}
			return key, line[i+1:], true
		}
	}
	return "", "", false
}

type tomlScanState struct {
	bracketDepth int
	braceDepth   int
	inMultiBasic bool
	inMultiLit   bool
}

func newTomlScanState() *tomlScanState {
	return &tomlScanState{}
}

func (s *tomlScanState) needsMore() bool {
	return s.bracketDepth > 0 || s.braceDepth > 0 || s.inMultiBasic || s.inMultiLit
}

func (s *tomlScanState) feed(chunk string) {
	inBasic := false
	inLit := false
	escaped := false

	for i := 0; i < len(chunk); i++ {
		if s.inMultiBasic {
			if escaped {
				escaped = false
				continue
			}
			if chunk[i] == '\\' {
				escaped = true
				continue
			}
			if strings.HasPrefix(chunk[i:], `"""`) {
				s.inMultiBasic = false
				i += 2
			}
			continue
		}
		if s.inMultiLit {
			if strings.HasPrefix(chunk[i:], `'''`) {
				s.inMultiLit = false
				i += 2
			}
			continue
		}
		if inBasic {
			if escaped {
				escaped = false
				continue
			}
			if chunk[i] == '\\' {
				escaped = true
				continue
			}
			if chunk[i] == '"' {
				inBasic = false
			}
			continue
		}
		if inLit {
			if chunk[i] == '\'' {
				inLit = false
			}
			continue
		}

		if strings.HasPrefix(chunk[i:], `"""`) {
			s.inMultiBasic = true
			i += 2
			continue
		}
		if strings.HasPrefix(chunk[i:], `'''`) {
			s.inMultiLit = true
			i += 2
			continue
		}

		switch chunk[i] {
		case '#':
			return
		case '"':
			inBasic = true
		case '\'':
			inLit = true
		case '[':
			s.bracketDepth++
		case ']':
			if s.bracketDepth > 0 {
				s.bracketDepth--
			}
		case '{':
			s.braceDepth++
		case '}':
			if s.braceDepth > 0 {
				s.braceDepth--
			}
		}
	}
}

func lookupSectionKey(m map[string]any, sectionHeader, key string) (any, bool) {
	if m == nil {
		return nil, false
	}
	curr := m
	if sectionHeader != "" {
		parts := strings.Split(sectionHeader, ".")
		for _, p := range parts {
			next, ok := curr[p]
			if !ok {
				return nil, false
			}
			nextMap, ok := next.(map[string]any)
			if !ok {
				return nil, false
			}
			curr = nextMap
		}
	}
	val, ok := curr[key]
	return val, ok
}

func hasSubTableInDoc(doc *tomlDoc, prefix string) bool {
	dotPrefix := prefix + "."
	for _, sec := range doc.Sections {
		if strings.HasPrefix(sec.Header, dotPrefix) {
			return true
		}
	}
	return false
}

func findSection(doc *tomlDoc, header string) *tomlSection {
	for _, sec := range doc.Sections {
		if sec.Header == header {
			return sec
		}
	}
	return nil
}

func findEntry(sec *tomlSection, key string) *tomlEntry {
	for i := range sec.Entries {
		if sec.Entries[i].Key == key {
			return &sec.Entries[i]
		}
	}
	return nil
}

func mergeSection(existingSec, freshSec *tomlSection, existingMap, freshMap map[string]any) *tomlSection {
	merged := &tomlSection{
		Header:       existingSec.Header,
		RawHeader:    existingSec.RawHeader,
		LeadingLines: append([]string(nil), existingSec.LeadingLines...),
	}
	if merged.RawHeader == "" && freshSec != nil {
		merged.RawHeader = freshSec.RawHeader
	}

	seenKeys := make(map[string]bool)
	if freshSec != nil {
		freshEntryMap := make(map[string]tomlEntry, len(freshSec.Entries))
		for _, fe := range freshSec.Entries {
			freshEntryMap[fe.Key] = fe
		}

		for _, ee := range existingSec.Entries {
			fe, existsInFresh := freshEntryMap[ee.Key]
			if !existsInFresh {
				continue
			}
			seenKeys[ee.Key] = true

			oldVal, okOld := lookupSectionKey(existingMap, existingSec.Header, ee.Key)
			newVal, okNew := lookupSectionKey(freshMap, freshSec.Header, ee.Key)
			rawText := fe.RawText
			if okOld && okNew && reflect.DeepEqual(oldVal, newVal) {
				rawText = ee.RawText
			}

			merged.Entries = append(merged.Entries, tomlEntry{
				Key:          ee.Key,
				LeadingLines: append([]string(nil), ee.LeadingLines...),
				RawText:      rawText,
			})
		}

		for _, fe := range freshSec.Entries {
			if !seenKeys[fe.Key] {
				merged.Entries = append(merged.Entries, tomlEntry{
					Key:          fe.Key,
					LeadingLines: append([]string(nil), fe.LeadingLines...),
					RawText:      fe.RawText,
				})
			}
		}
	}

	merged.TrailingLines = append([]string(nil), existingSec.TrailingLines...)
	return merged
}

func parentPrefix(header string) string {
	idx := strings.LastIndex(header, ".")
	if idx <= 0 {
		return ""
	}
	return header[:idx]
}

func insertSection(emitted []*tomlSection, newSec *tomlSection) []*tomlSection {
	secCopy := &tomlSection{
		Header:        newSec.Header,
		RawHeader:     newSec.RawHeader,
		LeadingLines:  append([]string(nil), newSec.LeadingLines...),
		Entries:       append([]tomlEntry(nil), newSec.Entries...),
		TrailingLines: append([]string(nil), newSec.TrailingLines...),
	}
	if len(secCopy.LeadingLines) == 0 && len(emitted) > 0 {
		last := emitted[len(emitted)-1]
		if len(last.TrailingLines) == 0 {
			secCopy.LeadingLines = []string{""}
		}
	}

	// If this is a sub-table (e.g. feeds.foo.custom), place right after the last emitted section sharing parent feeds.foo
	parent := parentPrefix(secCopy.Header)
	if parent != "" {
		insertIdx := -1
		for i, s := range emitted {
			if s.Header == parent || strings.HasPrefix(s.Header, parent+".") {
				insertIdx = i + 1
			}
		}
		if insertIdx != -1 {
			result := make([]*tomlSection, 0, len(emitted)+1)
			result = append(result, emitted[:insertIdx]...)
			result = append(result, secCopy)
			result = append(result, emitted[insertIdx:]...)
			return result
		}
	}

	// If this is a new feed (feeds.foo), place after the last emitted feeds.* section if any
	if strings.HasPrefix(secCopy.Header, "feeds.") {
		insertIdx := -1
		for i, s := range emitted {
			if s.Header == "feeds" || strings.HasPrefix(s.Header, "feeds.") {
				insertIdx = i + 1
			}
		}
		if insertIdx != -1 {
			result := make([]*tomlSection, 0, len(emitted)+1)
			result = append(result, emitted[:insertIdx]...)
			result = append(result, secCopy)
			result = append(result, emitted[insertIdx:]...)
			return result
		}
	}

	return append(emitted, secCopy)
}

func renderTomlDoc(sections []*tomlSection) string {
	var out []string
	for _, sec := range sections {
		out = append(out, sec.LeadingLines...)
		if sec.RawHeader != "" {
			out = append(out, sec.RawHeader)
		}
		for _, entry := range sec.Entries {
			out = append(out, entry.LeadingLines...)
			out = append(out, entry.RawText)
		}
		out = append(out, sec.TrailingLines...)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// MarshalPreservingOrder marshals cfg to TOML while preserving section order,
// key order, comments, and formatting of unchanged entries from existingRaw.
func MarshalPreservingOrder(existingRaw string, cfg *PodsyncConfig) (string, error) {
	freshBytes, err := toml.Marshal(cfg)
	if err != nil {
		return "", err
	}
	freshStr := string(freshBytes)
	if strings.TrimSpace(existingRaw) == "" {
		return freshStr, nil
	}

	var existingMap map[string]any
	if err := toml.Unmarshal([]byte(existingRaw), &existingMap); err != nil {
		return freshStr, nil
	}
	var freshMap map[string]any
	if err := toml.Unmarshal(freshBytes, &freshMap); err != nil {
		return freshStr, nil
	}

	existingDoc := parseTomlDoc(existingRaw)
	freshDoc := parseTomlDoc(freshStr)

	var emitted []*tomlSection
	emittedHeaders := make(map[string]bool)

	for _, eSec := range existingDoc.Sections {
		fSec := findSection(freshDoc, eSec.Header)
		if eSec.Header == "" {
			// Root preamble (comments/blank lines or root keys)
			if len(eSec.LeadingLines) > 0 || len(eSec.Entries) > 0 || len(eSec.TrailingLines) > 0 {
				merged := mergeSection(eSec, fSec, existingMap, freshMap)
				if len(merged.LeadingLines) > 0 || len(merged.Entries) > 0 || len(merged.TrailingLines) > 0 {
					emitted = append(emitted, merged)
				}
			}
			emittedHeaders[""] = true
			continue
		}

		if fSec != nil {
			emitted = append(emitted, mergeSection(eSec, fSec, existingMap, freshMap))
			emittedHeaders[eSec.Header] = true
			continue
		}

		// Container header (e.g. [feeds]) with no direct keys but active sub-tables
		if len(eSec.Entries) == 0 && hasSubTableInDoc(freshDoc, eSec.Header) {
			emitted = append(emitted, &tomlSection{
				Header:        eSec.Header,
				RawHeader:     eSec.RawHeader,
				LeadingLines:  append([]string(nil), eSec.LeadingLines...),
				TrailingLines: append([]string(nil), eSec.TrailingLines...),
			})
			emittedHeaders[eSec.Header] = true
		}
	}

	for _, fSec := range freshDoc.Sections {
		if fSec.Header == "" || emittedHeaders[fSec.Header] {
			continue
		}
		if len(fSec.Entries) == 0 && !hasSubTableInDoc(freshDoc, fSec.Header) {
			continue
		}
		emitted = insertSection(emitted, fSec)
		emittedHeaders[fSec.Header] = true
	}

	rendered := renderTomlDoc(emitted)

	var verifyMap map[string]any
	if err := toml.Unmarshal([]byte(rendered), &verifyMap); err != nil || !reflect.DeepEqual(verifyMap, freshMap) {
		return freshStr, nil
	}

	return rendered, nil
}

// MarshalFeedSnippetPreservingOrder marshals a single feed snippet while preserving
// the key and sub-table order of that feed in existingRaw (if present).
func MarshalFeedSnippetPreservingOrder(existingRaw, feedID string, feed *FeedConfig) (string, error) {
	snippetCfg := &PodsyncConfig{
		Feeds: map[string]*FeedConfig{
			feedID: feed,
		},
	}
	if strings.TrimSpace(existingRaw) == "" || feedID == "" {
		b, err := toml.Marshal(snippetCfg)
		return string(b), err
	}

	existingDoc := parseTomlDoc(existingRaw)
	prefix := "feeds." + feedID
	var filtered []*tomlSection
	for _, sec := range existingDoc.Sections {
		if sec.Header == prefix || strings.HasPrefix(sec.Header, prefix+".") {
			filtered = append(filtered, sec)
		}
	}
	if len(filtered) == 0 {
		b, err := toml.Marshal(snippetCfg)
		return string(b), err
	}

	filteredRaw := renderTomlDoc(filtered)
	return MarshalPreservingOrder(filteredRaw, snippetCfg)
}
