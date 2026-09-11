package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestAgendaJournalDetailsAndDayCompatibility(t *testing.T) {
	base := t.TempDir()
	journalDir := filepath.Join(base, "journal")
	if err := os.MkdirAll(journalDir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(journalDir, "20260907T000000--2026-09-07__journal_week37.org")
	journal := `* 2026-09-11 Friday
** 05:00 plain heading
Plain 'single', "double", C:\\work and [[denote:20260911T010101][an Org link]].
:PROPERTIES:
:ID: hidden
:END:
SCHEDULED: <2026-09-11 Fri 05:00>
#+begin_quote [!user]
User says one line.
User says two lines.
#+end_quote
Outside the callout.
*** A child heading
Child content remains.
#+begin_quote
[!assistant]
Assistant answer.
#+end_quote
** TODO 06:00 todo heading
TODO body.
** NEXT 07:00 next heading
NEXT body.
** DONE 08:00 done heading
DONE body.
`
	if err := os.WriteFile(path, []byte(journal), 0644); err != nil {
		t.Fatal(err)
	}

	date := mustParseDate("2026-09-11")
	entries := parseWeeklyJournal(path, "2026-09-11", date)
	if len(entries) != 4 {
		t.Fatalf("entries = %d, want 4: %+v", len(entries), entries)
	}
	if entries[0].Todo != nil || entries[0].Time != "05:00" || entries[0].Text != "plain heading" {
		t.Errorf("plain entry = %+v", entries[0])
	}
	for i, want := range []string{"TODO", "NEXT", "DONE"} {
		if entries[i+1].Todo == nil || *entries[i+1].Todo != want {
			t.Errorf("entry[%d].Todo = %v, want %q", i+1, entries[i+1].Todo, want)
		}
	}
	body := entries[0].Body
	for _, want := range []string{
		`Plain 'single', "double", C:\\work and [[denote:20260911T010101][an Org link]].`,
		"User says one line.\nUser says two lines.",
		"Outside the callout.",
		"*** A child heading\nChild content remains.",
		"Assistant answer.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
	for _, forbidden := range []string{":PROPERTIES:", ":ID: hidden", "SCHEDULED:", "[!user]", "[!assistant]", "#+begin_quote"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("body must omit %q:\n%s", forbidden, body)
		}
	}
	if len(entries[0].Blocks) != 2 || entries[0].Blocks[0] != (JournalBlock{Kind: "user", Text: "User says one line.\nUser says two lines."}) || entries[0].Blocks[1] != (JournalBlock{Kind: "assistant", Text: "Assistant answer."}) {
		t.Errorf("blocks = %+v", entries[0].Blocks)
	}
	if entries[1].Blocks == nil || len(entries[1].Blocks) != 0 {
		t.Errorf("entries without callouts must expose blocks: [], got %+v", entries[1].Blocks)
	}

	// The same shared parser powers day; detailed fields are additive and its
	// legacy datetree remains an object when present and null when absent.
	withDiary := filepath.Join(base, "20260101T000000--diary.org")
	if err := os.WriteFile(withDiary, []byte("*** 2026-09-11 Friday\n**** 09:00 - diary entry\n"), 0644); err != nil {
		t.Fatal(err)
	}
	day := QueryDay([]string{base}, "2026-09-11")
	if day.Journal == nil || len(day.Journal.Entries) != 4 || day.Journal.Entries[1].Todo == nil || *day.Journal.Entries[1].Todo != "TODO" {
		t.Errorf("day journal did not retain TODO detail: %+v", day.Journal)
	}
	assertDatetreeJSONShape(t, day, true)
	if err := os.Remove(withDiary); err != nil {
		t.Fatal(err)
	}
	assertDatetreeJSONShape(t, QueryDay([]string{base}, "2026-09-11"), false)

	encoded, err := json.Marshal(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip JournalEntry
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Body != body || len(roundTrip.Blocks) != 2 {
		t.Errorf("JSON round trip lost authored text: %+v", roundTrip)
	}
}

func TestQueryAgendaCollectsAllStampFilesInDeterministicOrder(t *testing.T) {
	base := t.TempDir()
	agendaDir := filepath.Join(base, "botlog", "agenda")
	if err := os.MkdirAll(agendaDir, 0755); err != nil {
		t.Fatal(err)
	}
	writeStampFile := func(name, heading, timestamp, from, body string) string {
		path := filepath.Join(agendaDir, name)
		content := "*** 2026-09-11 Friday\n**** " + heading + "\n<2026-09-11 Fri " + timestamp + ">\nfrom: " + from + "\n" + body + "\n"
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	first := writeStampFile("20260101T000000--agent-a__agenda_oracle.org", "first :pi:commit:agentconfig:", "09:00", "pi@oracle", "First body.")
	second := writeStampFile("20260101T000001--agent-b__agenda_oracle.org", "second :pi:memento:", "09:00", "pi@oracle", "Second body.")
	third := writeStampFile("20260101T000002--agent-c__agenda_thinkpad.org", "third :pi:commit:thinkpad:", "10:00", "pi@thinkpad", "Third body.")

	result := QueryAgenda([]string{base}, mustParseDate("2026-09-11"), mustParseDate("2026-09-12"))
	if result.From != "2026-09-11" || result.To != "2026-09-12" || len(result.Days) != 2 {
		t.Fatalf("range envelope = %+v", result)
	}
	if result.Days[0].Journal != nil || result.Days[0].Date != "2026-09-11" || result.Days[0].DayOfWeek != "Friday" {
		t.Errorf("first day = %+v", result.Days[0])
	}
	if result.Days[1].Journal != nil || len(result.Days[1].Stamps) != 0 || result.Days[1].Stamps == nil {
		t.Errorf("empty day contract = %+v", result.Days[1])
	}
	stamps := result.Days[0].Stamps
	if len(stamps) != 3 {
		t.Fatalf("stamps = %d, want 3: %+v", len(stamps), stamps)
	}
	if stamps[0].Source != first || stamps[1].Source != second || stamps[2].Source != third {
		t.Errorf("stamps sorted by time then source = %+v", stamps)
	}
	for i, want := range []struct {
		text, from, body string
		tags             []string
	}{
		{"first", "pi@oracle", "First body.", []string{"pi", "commit", "agentconfig"}},
		{"second", "pi@oracle", "Second body.", []string{"pi", "memento"}},
		{"third", "pi@thinkpad", "Third body.", []string{"pi", "commit", "thinkpad"}},
	} {
		if stamps[i].Text != want.text || stamps[i].From != want.from || stamps[i].Body != want.body || strings.Join(stamps[i].Tags, ",") != strings.Join(want.tags, ",") {
			t.Errorf("stamp[%d] = %+v, want %+v", i, stamps[i], want)
		}
	}

	// File enumeration order is not a contract; the output order is.
	sources := []string{first, second, third}
	sort.Strings(sources[:2])
	if stamps[0].Source != sources[0] || stamps[1].Source != sources[1] {
		t.Error("same-time stamps are not source ordered")
	}
}

func TestAgendaRangeValidationAndWeek(t *testing.T) {
	from, to, err := resolveAgendaRange("2026-09-11", true, "", "")
	if err != nil || from.Format("2006-01-02") != "2026-09-07" || to.Format("2006-01-02") != "2026-09-13" {
		t.Errorf("week range = %s..%s, %v", from, to, err)
	}
	for _, test := range []struct {
		date     string
		week     bool
		from, to string
	}{
		{"2026-09-11", false, "2026-09-01", "2026-09-02"},
		{"", true, "2026-09-01", "2026-09-02"},
		{"", false, "2026-09-01", ""},
		{"", false, "2026-09-02", "2026-09-01"},
		{"", false, "bad", "2026-09-02"},
	} {
		if _, _, err := resolveAgendaRange(test.date, test.week, test.from, test.to); err == nil {
			t.Errorf("resolveAgendaRange(%+v) accepted invalid selector", test)
		}
	}
}

func assertDatetreeJSONShape(t *testing.T, result DayResult, wantObject bool) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	if wantObject {
		if len(raw["datetree"]) == 0 || raw["datetree"][0] != '{' {
			t.Errorf("datetree = %s, want object", raw["datetree"])
		}
	} else if string(raw["datetree"]) != "null" {
		t.Errorf("datetree = %s, want null", raw["datetree"])
	}
}
