// agenda.go — denotecli agenda: detailed journal and agent-stamp slices
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// AgendaResult is the stable range envelope returned by `denotecli agenda`.
type AgendaResult struct {
	From string      `json:"from"`
	To   string      `json:"to"`
	Days []AgendaDay `json:"days"`
}

// AgendaDay contains the human journal and agent stamps for one date.
type AgendaDay struct {
	Date      string        `json:"date"`
	DayOfWeek string        `json:"day_of_week"`
	Journal   *JournalData  `json:"journal"`
	Stamps    []AgendaStamp `json:"stamps"`
}

// AgendaStamp is one entry from botlog/agenda/*__agenda_*.org.
type AgendaStamp struct {
	Time   string   `json:"time"`
	Text   string   `json:"text"`
	From   string   `json:"from"`
	Body   string   `json:"body"`
	Tags   []string `json:"tags"`
	Source string   `json:"source"`
}

var (
	orgHeadingRe      = regexp.MustCompile(`^(\*+)\s+(.*)$`)
	standaloneStampRe = regexp.MustCompile(`^\s*[<\[]([0-9]{4}-[0-9]{2}-[0-9]{2})(?:\s+\S+)?\s+([0-9]{2}:[0-9]{2})(?:[^>\]]*)[>\]]\s*$`)
	calloutKindRe     = regexp.MustCompile(`^\s*>?\s*\[!(user|assistant)\]\s*$`)
)

// QueryAgenda returns every date in the inclusive range, including empty days.
func QueryAgenda(dirs []string, from, to time.Time) AgendaResult {
	result := AgendaResult{
		From: from.Format("2006-01-02"),
		To:   to.Format("2006-01-02"),
		Days: []AgendaDay{},
	}

	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		dateStr := d.Format("2006-01-02")
		result.Days = append(result.Days, AgendaDay{
			Date:      dateStr,
			DayOfWeek: d.Weekday().String(),
			Journal:   findJournal(dirs, dateStr, d),
			Stamps:    findAgendaStamps(dirs, dateStr),
		})
	}

	return result
}

// resolveAgendaRange validates CLI date selectors and returns an inclusive range.
func resolveAgendaRange(date string, week bool, fromStr, toStr string) (time.Time, time.Time, error) {
	if (fromStr == "") != (toStr == "") {
		return time.Time{}, time.Time{}, fmt.Errorf("--from and --to must be used together")
	}
	if fromStr != "" && (date != "" || week) {
		return time.Time{}, time.Time{}, fmt.Errorf("--from/--to cannot be combined with DATE or --week")
	}

	if fromStr != "" {
		from, err := time.ParseInLocation("2006-01-02", fromStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid --from: %s", fromStr)
		}
		to, err := time.ParseInLocation("2006-01-02", toStr, time.Local)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("invalid --to: %s", toStr)
		}
		if to.Before(from) {
			return time.Time{}, time.Time{}, fmt.Errorf("--to must not be before --from")
		}
		return from, to, nil
	}

	resolved, err := resolveDayDate(date, "", "")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	d, err := time.ParseInLocation("2006-01-02", resolved, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if !week {
		return d, d, nil
	}

	daysFromMonday := (int(d.Weekday()) - int(time.Monday) + 7) % 7
	monday := d.AddDate(0, 0, -daysFromMonday)
	return monday, monday.AddDate(0, 0, 6), nil
}

// readOrgLines reads an Org file without bufio.Scanner's small default token cap.
func readOrgLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	lines := []string{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func headingParts(line string) (level int, text string, ok bool) {
	m := orgHeadingRe.FindStringSubmatch(line)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), m[2], true
}

// parseJournalLines extracts timed headings in [start,end). A heading owns all
// text until the next heading at the same or a higher level.
func parseJournalLines(lines []string, start, end int) []JournalEntry {
	entries := []JournalEntry{}
	for i := start; i < end; i++ {
		m := timeEntryRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}

		level := len(m[1])
		sectionEnd := end
		for j := i + 1; j < end; j++ {
			nextLevel, _, isHeading := headingParts(lines[j])
			if isHeading && nextLevel <= level {
				sectionEnd = j
				break
			}
		}

		var todo *string
		if m[2] != "" {
			value := m[2]
			todo = &value
		}
		body, blocks := normalizeOrgBody(lines[i+1:sectionEnd], false)
		entries = append(entries, JournalEntry{
			Time:   m[3],
			Text:   cleanHeadingText(strings.TrimSpace(m[4])),
			Todo:   todo,
			Body:   body,
			Blocks: blocks,
		})
	}
	return entries
}

// normalizeOrgBody strips structural metadata while preserving authored text.
// Recognized user/assistant quote callouts are also projected into blocks.
func normalizeOrgBody(lines []string, dropFrom bool) (string, []JournalBlock) {
	bodyLines := []string{}
	blocks := []JournalBlock{}

	for i := 0; i < len(lines); {
		trimmed := strings.TrimSpace(lines[i])
		if strings.EqualFold(trimmed, ":PROPERTIES:") {
			i++
			for i < len(lines) && !strings.EqualFold(strings.TrimSpace(lines[i]), ":END:") {
				i++
			}
			if i < len(lines) {
				i++
			}
			continue
		}
		if standaloneStampRe.MatchString(lines[i]) || isPlanningLine(trimmed) {
			i++
			continue
		}
		if dropFrom && strings.HasPrefix(strings.ToLower(trimmed), "from:") {
			i++
			continue
		}
		if kind, isQuote := quoteCalloutKind(trimmed); isQuote {
			end := i + 1
			for end < len(lines) && !strings.EqualFold(strings.TrimSpace(lines[end]), "#+end_quote") {
				end++
			}
			inner := append([]string(nil), lines[i+1:end]...)
			calloutKind, text, recognized := parseCallout(inner)
			if kind != "" {
				calloutKind, text, recognized = kind, strings.TrimSpace(strings.Join(trimBlankLines(inner), "\n")), true
			}
			if recognized {
				blocks = append(blocks, JournalBlock{Kind: calloutKind, Text: text})
				if text != "" {
					bodyLines = append(bodyLines, strings.Split(text, "\n")...)
				}
			} else {
				bodyLines = append(bodyLines, trimBlankLines(inner)...)
			}
			if end < len(lines) {
				i = end + 1
			} else {
				i = end
			}
			continue
		}
		bodyLines = append(bodyLines, lines[i])
		i++
	}

	return strings.TrimSpace(strings.Join(bodyLines, "\n")), blocks
}

// isPlanningLine omits Org planning metadata, but not authored prose that
// merely mentions a timestamp.
func isPlanningLine(trimmed string) bool {
	upper := strings.ToUpper(trimmed)
	return strings.HasPrefix(upper, "SCHEDULED:") ||
		strings.HasPrefix(upper, "DEADLINE:") ||
		strings.HasPrefix(upper, "CLOSED:")
}

// quoteCalloutKind recognizes both supported Org callout spellings:
// #+begin_quote [!user] and a [!user] marker on the first quote line.
func quoteCalloutKind(trimmed string) (string, bool) {
	fields := strings.Fields(trimmed)
	if len(fields) == 0 || !strings.EqualFold(fields[0], "#+begin_quote") {
		return "", false
	}
	if len(fields) == 2 {
		if m := calloutKindRe.FindStringSubmatch(fields[1]); m != nil {
			return m[1], true
		}
	}
	return "", true
}

func parseCallout(lines []string) (kind, text string, ok bool) {
	trimmed := trimBlankLines(lines)
	if len(trimmed) == 0 {
		return "", "", false
	}
	m := calloutKindRe.FindStringSubmatch(trimmed[0])
	if m == nil {
		return "", "", false
	}
	return m[1], strings.TrimSpace(strings.Join(trimmed[1:], "\n")), true
}

func trimBlankLines(lines []string) []string {
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	return lines[start:end]
}

func findAgendaStamps(dirs []string, dateStr string) []AgendaStamp {
	stamps := []AgendaStamp{}
	seen := map[string]bool{}

	for _, dir := range dirs {
		agendaDir := filepath.Join(expandHome(dir), "botlog", "agenda")
		files, err := os.ReadDir(agendaDir)
		if err != nil {
			continue
		}
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || !strings.Contains(name, "__agenda_") || !strings.HasSuffix(name, ".org") {
				continue
			}
			path := filepath.Join(agendaDir, name)
			if seen[path] {
				continue
			}
			seen[path] = true
			stamps = append(stamps, parseAgendaStampFile(path, dateStr)...)
		}
	}

	sort.SliceStable(stamps, func(i, j int) bool {
		if stamps[i].Time != stamps[j].Time {
			return stamps[i].Time < stamps[j].Time
		}
		if stamps[i].Source != stamps[j].Source {
			return stamps[i].Source < stamps[j].Source
		}
		return stamps[i].Text < stamps[j].Text
	})
	return stamps
}

func parseAgendaStampFile(path, dateStr string) []AgendaStamp {
	lines, err := readOrgLines(path)
	if err != nil {
		return []AgendaStamp{}
	}

	start, end, dateLevel := -1, len(lines), 0
	for i, line := range lines {
		level, text, ok := headingParts(line)
		if !ok {
			continue
		}
		if start < 0 {
			if text == dateStr || strings.HasPrefix(text, dateStr+" ") {
				start, dateLevel = i+1, level
			}
			continue
		}
		if level <= dateLevel {
			end = i
			break
		}
	}
	if start < 0 {
		return []AgendaStamp{}
	}

	stamps := []AgendaStamp{}
	for i := start; i < end; i++ {
		level, heading, ok := headingParts(lines[i])
		if !ok || level != dateLevel+1 {
			continue
		}
		sectionEnd := end
		for j := i + 1; j < end; j++ {
			nextLevel, _, isHeading := headingParts(lines[j])
			if isHeading && nextLevel <= level {
				sectionEnd = j
				break
			}
		}

		text, tags := splitHeadingTags(heading)
		stamp := AgendaStamp{
			Text:   text,
			Tags:   tags,
			Source: path,
		}
		for _, line := range lines[i+1 : sectionEnd] {
			if m := standaloneStampRe.FindStringSubmatch(line); m != nil && m[1] == dateStr && stamp.Time == "" {
				stamp.Time = m[2]
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(strings.ToLower(trimmed), "from:") && stamp.From == "" {
				stamp.From = strings.TrimSpace(trimmed[len("from:"):])
			}
		}
		stamp.Body, _ = normalizeOrgBody(lines[i+1:sectionEnd], true)
		stamps = append(stamps, stamp)
		i = sectionEnd - 1
	}
	return stamps
}

func splitHeadingTags(s string) (string, []string) {
	s = strings.TrimSpace(s)
	idx := strings.LastIndex(s, " :")
	if idx < 0 {
		return s, []string{}
	}
	tail := s[idx+1:]
	if !strings.HasPrefix(tail, ":") || !strings.HasSuffix(tail, ":") || strings.Contains(tail, " ") {
		return s, []string{}
	}
	parts := strings.Split(strings.Trim(tail, ":"), ":")
	tags := []string{}
	for _, part := range parts {
		if part != "" {
			tags = append(tags, part)
		}
	}
	if len(tags) == 0 {
		return s, []string{}
	}
	return strings.TrimSpace(s[:idx]), tags
}
