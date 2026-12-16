package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/blckfalcon/go-ytdlp-mngr/internal/url"
	"github.com/evertras/bubble-table/table"
)

func TestAddViewAcceptsPaste(t *testing.T) {
	input := textinput.New()
	input.Focus()
	m := model{
		adding:   true,
		addFocus: "input",
		addInput: input,
	}

	updated, _ := m.Update(tea.PasteMsg{Content: "https://example.com/video"})
	got := updated.(model).addInput.Value()
	if got != "https://example.com/video" {
		t.Fatalf("pasted value = %q, want %q", got, "https://example.com/video")
	}
}

func TestSelectedChoiceShowsErrorWhenStreamsClose(t *testing.T) {
	u := &url.UrlItem{
		URL:       "https://example.com/video",
		Recording: url.StageError,
		Err:       errors.New("boom"),
		StdoutBuf: make(chan []byte),
		StderrBuf: make(chan []byte),
	}
	close(u.StdoutBuf)
	close(u.StderrBuf)

	m := model{choice: u}
	updated, _ := m.UpdateSelectedChoice(struct{}{})
	m = updated.(model)

	if !strings.Contains(m.choiceBuf, "boom") {
		t.Fatalf("choice buffer = %q, want error message", m.choiceBuf)
	}
}

func TestSortHotkeyCyclesOrder(t *testing.T) {
	now := time.Now()
	a := &url.UrlItem{
		URL:       "a",
		Recording: url.StageCompleted,
		StartedAt: now.Add(-30 * time.Second),
		StoppedAt: now.Add(-20 * time.Second),
	}
	b := &url.UrlItem{
		URL:       "b",
		Recording: url.StageCompleted,
		StartedAt: now.Add(-30 * time.Second),
		StoppedAt: now.Add(-10 * time.Second),
	}
	m := model{
		urls:            []*url.UrlItem{a, b},
		filterTextInput: textinput.New(),
		table: table.New([]table.Column{}).
			Border(customBorder).
			Focused(true).
			Filtered(true).
			WithBaseStyle(tableActiveStyle).
			WithBorderForeground(tableActiveBorderColor),
	}
	m.applyTableSort()
	m.UpdateTable()

	firstURL := func() string {
		return m.table.GetVisibleRows()[0].Data[columnKeyURL].(string)
	}

	if got := firstURL(); got != "b" {
		t.Fatalf("initial first row = %q, want %q", got, "b")
	}

	for i, want := range []string{"a", "b", "a", "b"} {
		updated, _ := m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
		m = updated.(model)
		if got := firstURL(); got != want {
			t.Fatalf("after f #%d first row = %q, want %q", i+1, got, want)
		}
	}
}

func TestClearCompletedHotkeyRemovesCompletedItems(t *testing.T) {
	m := model{
		urls: []*url.UrlItem{
			{URL: "completed-a", Recording: url.StageCompleted},
			{URL: "active", Recording: url.StageDownloading},
			{URL: "completed-b", Recording: url.StageCompleted},
			{URL: "failed", Recording: url.StageError},
		},
	}

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'C', Text: "C"})
	m = updated.(model)

	got := make([]string, len(m.urls))
	for i, u := range m.urls {
		got[i] = u.URL
	}
	want := []string{"active", "failed"}
	if !slices.Equal(got, want) {
		t.Fatalf("remaining URLs = %v, want %v", got, want)
	}
}

func TestFilterHotkeyFuzzyFiltersItems(t *testing.T) {
	m := model{
		urls: []*url.UrlItem{
			{URL: "https://example.com/alpha", Recording: url.StageNotStarted},
			{URL: "https://example.com/beta", Recording: url.StageNotStarted},
			{URL: "https://example.com/gamma", Recording: url.StageNotStarted},
		},
		filterTextInput: textinput.New(),
		table: table.New([]table.Column{}).
			Border(customBorder).
			Focused(true).
			Filtered(true).
			WithBaseStyle(tableActiveStyle).
			WithBorderForeground(tableActiveBorderColor),
	}
	m.UpdateTable()

	updated, _ := m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	m = updated.(model)
	for _, ch := range "gm" {
		updated, _ = m.Update(tea.KeyPressMsg{Code: ch, Text: string(ch)})
		m = updated.(model)
	}

	rows := m.table.GetVisibleRows()
	if len(rows) != 1 {
		t.Fatalf("visible rows = %d, want 1", len(rows))
	}
	got := rows[0].Data[columnKeyURL].(string)
	want := "https://example.com/gamma"
	if got != want {
		t.Fatalf("filtered URL = %q, want %q", got, want)
	}
}

func TestLastRowHotkeyHighlightsLastItem(t *testing.T) {
	m := model{
		urls: []*url.UrlItem{
			{URL: "https://example.com/alpha", Recording: url.StageNotStarted},
			{URL: "https://example.com/beta", Recording: url.StageNotStarted},
			{URL: "https://example.com/gamma", Recording: url.StageNotStarted},
		},
		filterTextInput: textinput.New(),
		table: table.New([]table.Column{}).
			Border(customBorder).
			Focused(true).
			Filtered(true).
			WithBaseStyle(tableActiveStyle).
			WithBorderForeground(tableActiveBorderColor),
	}
	m.UpdateTable()

	updated, _ := m.Update(tea.KeyPressMsg{Code: 'G', Text: "G"})
	m = updated.(model)

	rows := m.table.GetVisibleRows()
	if got, want := m.table.GetHighlightedRowIndex(), len(rows)-1; got != want {
		t.Fatalf("highlighted row index = %d, want %d", got, want)
	}
	got := m.table.HighlightedRow().Data[columnKeyURL].(string)
	want := "https://example.com/gamma"
	if got != want {
		t.Fatalf("highlighted URL = %q, want %q", got, want)
	}
}

func TestAddAndDeleteHotkeysUpdateTable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	urls := []string{
		"https://example.com/video-one",
		"https://example.com/video-two",
		"https://example.com/video-three",
	}

	m := model{
		urls:            []*url.UrlItem{},
		filterTextInput: textinput.New(),
		addInput:        textinput.New(),
		table: table.New([]table.Column{}).
			Border(customBorder).
			Focused(true).
			Filtered(true).
			WithBaseStyle(tableActiveStyle).
			WithBorderForeground(tableActiveBorderColor),
	}
	m.UpdateTable()

	addItem := func(wantURL string) {
		updated, _ := m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		m = updated.(model)
		if !m.adding {
			t.Fatal("expected add view to be open")
		}

		updated, _ = m.Update(tea.PasteMsg{Content: wantURL})
		m = updated.(model)
		updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		m = updated.(model)

		if m.adding {
			t.Fatal("expected add view to close after enter")
		}
		if len(m.urls) == 0 || m.urls[len(m.urls)-1].URL != wantURL {
			t.Fatalf("urls = %v, want newly added item %q", m.urls, wantURL)
		}

		updated, _ = m.Update(tickMsg{})
		m = updated.(model)
	}

	for _, u := range urls {
		addItem(u)
	}

	rows := m.table.GetVisibleRows()
	if len(rows) != len(urls) {
		t.Fatalf("visible rows = %d, want %d", len(rows), len(urls))
	}
	for i, want := range urls {
		if got := rows[i].Data[columnKeyURL].(string); got != want {
			t.Fatalf("table row %d URL = %q, want %q", i, got, want)
		}
	}

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = updated.(model)
	if got := m.table.HighlightedRow().Data[columnKeyURL].(string); got != urls[1] {
		t.Fatalf("highlighted URL = %q, want %q", got, urls[1])
	}

	updated, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	m = updated.(model)
	updated, _ = m.Update(tickMsg{})
	m = updated.(model)

	wantRemaining := []string{urls[0], urls[2]}
	got := make([]string, len(m.urls))
	for i, u := range m.urls {
		got[i] = u.URL
	}
	if !slices.Equal(got, wantRemaining) {
		t.Fatalf("remaining URLs = %v, want %v", got, wantRemaining)
	}

	rows = m.table.GetVisibleRows()
	if len(rows) != len(wantRemaining) {
		t.Fatalf("visible rows = %d, want %d", len(rows), len(wantRemaining))
	}
	for i, want := range wantRemaining {
		if got := rows[i].Data[columnKeyURL].(string); got != want {
			t.Fatalf("table row %d URL = %q, want %q", i, got, want)
		}
	}
}
