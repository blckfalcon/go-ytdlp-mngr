package ui

import (
	"fmt"
	"reflect"
	"regexp"
	"sync"
	"time"

	"github.com/blckfalcon/go-ytdlp-mngr/internal/url"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/evertras/bubble-table/table"
	"github.com/gofrs/uuid/v5"
	"github.com/sahilm/fuzzy"
)

const (
	columnKeyId           = "id"
	columnKeyURL          = "url"
	columnKeyStatus       = "status"
	columnKeyDuration     = "duration"
	columnKeyDurationSort = "durationSort"
)

type ConfirmAction string

const (
	No     ConfirmAction = "No"
	Yes    ConfirmAction = "Yes"
	Save   ConfirmAction = "Save"
	Cancel ConfirmAction = "Cancel"
)

type tickMsg struct{}

func tick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return tickMsg{}
	})
}

var (
	ansiRe    = regexp.MustCompile(`\x1b[^m]*m`)
	controlRe = regexp.MustCompile(`[\x00-\x1f\x7f]`)
)

type model struct {
	table           table.Model
	tableSort       bool
	urls            []*url.UrlItem
	choice          *url.UrlItem
	choiceBuf       string
	quitting        bool
	quitAction      ConfirmAction
	adding          bool
	addInput        textinput.Model
	addAction       ConfirmAction
	addFocus        string
	width           int
	height          int
	vp              viewport.Model
	filterTextInput textinput.Model
	updateDelay     time.Duration
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(time.Second))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	if m.choice != nil {
		if m.vp.Width == 0 && m.vp.Height == 0 {
			m.vp = viewport.New(m.width, m.height)
			m.vp.Style = loggingViewStyle
		}
		updated, cmd := m.UpdateSelectedChoice(msg)
		consumeUnless(&msg, []tea.Msg{tickMsg{}})
		m = updated.(model)
		cmds = append(cmds, cmd)
	}
	if m.quitting {
		updated, cmd := m.UpdateConfirmQuitView(msg)
		consumeUnless(&msg, []tea.Msg{tickMsg{}})
		m = updated.(model)
		cmds = append(cmds, cmd)
	}
	if m.adding {
		updated, cmd := m.UpdateAddView(msg)
		consumeUnless(&msg, []tea.Msg{tickMsg{}})
		m = updated.(model)
		cmds = append(cmds, cmd)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.table = m.table.
			WithMinimumHeight(m.height).
			WithPageSize(m.height - 6)
		return m, nil

	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			m.table, cmd = m.table.Update(tea.KeyMsg{Type: tea.KeyUp})
			return m, cmd
		case tea.MouseButtonWheelDown:
			m.table, cmd = m.table.Update(tea.KeyMsg{Type: tea.KeyDown})
			return m, cmd
		}

	case tea.KeyMsg:
		if m.filterTextInput.Focused() {
			switch msg.String() {
			case "enter":
				m.filterTextInput.Blur()
			case "backspace":
				if m.filterTextInput.Value() == "" {
					m.filterTextInput.Reset()
					m.filterTextInput.Blur()
				} else {
					m.filterTextInput, cmd = m.filterTextInput.Update(msg)
				}
			case "esc":
				m.filterTextInput.Reset()
				m.filterTextInput.Blur()
			default:
				m.filterTextInput, cmd = m.filterTextInput.Update(msg)
			}
			m.table = m.table.WithFilterInput(m.filterTextInput).WithFilterFunc(shouldInclude)
			return m, cmd
		}

		switch keypress := msg.String(); keypress {
		case "q", "ctrl+c":
			m.quitAction = No
			m.quitting = true
			return m, nil
		case "enter":
			if m.table.TotalRows() == 0 {
				return m, nil
			}
			u, curr := m.FindUrlItemByID(m.table.HighlightedRow().Data[columnKeyId].(uuid.UUID))
			if curr == -1 {
				return m, nil
			}
			m.choice = u
			m.choice.Logging = true
			m.choiceBuf = ""
			return m, nil
		case "a":
			m.adding = true
			m.addInput.Focus()
			m.addFocus = "input"
			m.addAction = Save
			return m, nil
		case "f":
			m.tableSort = !m.tableSort
			if m.tableSort {
				m.table = m.table.SortByAsc(columnKeyStatus).ThenSortByDesc(columnKeyDurationSort)
			} else {
				m.table = m.table.SortByDesc(columnKeyDurationSort).ThenSortByAsc(columnKeyStatus)
			}
			return m, nil
		case "d":
			if m.table.TotalRows() == 0 {
				return m, nil
			}
			u, curr := m.FindUrlItemByID(m.table.HighlightedRow().Data[columnKeyId].(uuid.UUID))
			if curr == -1 {
				return m, nil
			}
			u.Stop()
			m.urls = append(m.urls[:curr], m.urls[curr+1:]...)
			return m, nil
		case "t":
			return m, tick(m.updateDelay)
		case "G":
			m.table = m.table.WithHighlightedRow(len(m.table.GetVisibleRows()))
			return m, nil
		case "C":
			newUrls := make([]*url.UrlItem, 0, len(m.urls))
			for _, item := range m.urls {
				if item.Recording != url.StageCompleted {
					newUrls = append(newUrls, item)
				}
			}
			m.urls = newUrls
			return m, nil
		case "+":
			if m.updateDelay < 3*time.Second {
				m.updateDelay += 100 * time.Millisecond
			}
		case "-":
			if m.updateDelay > 100*time.Millisecond {
				m.updateDelay -= 100 * time.Millisecond
			}
		case "/":
			m.filterTextInput.Focus()
			if m.filterTextInput.Value() != "" {
				m.filterTextInput.Reset()
			}
			m.table = m.table.WithFilterInput(m.filterTextInput)
			return m, nil
		}

	case tickMsg:
		m.UpdateTable()
		return m, tick(m.updateDelay)
	}

	m.table, cmd = m.table.Update(msg)
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

func (m model) UpdateConfirmQuitView(msg tea.Msg) (tea.Model, tea.Cmd) {
	quitApp := func() (tea.Model, tea.Cmd) {
		var wg sync.WaitGroup
		for _, u := range m.urls {
			wg.Go(func() {
				u.Stop()
			})
		}
		wg.Wait()
		return m, tea.Quit
	}
	cancelQuit := func() (tea.Model, tea.Cmd) {
		m.quitting = false
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyRight:
			m.quitAction = No
		case tea.KeyLeft:
			m.quitAction = Yes
		case tea.KeyEnter:
			switch m.quitAction {
			case Yes:
				return quitApp()
			case No:
				return cancelQuit()
			}
		default:
			switch msg.String() {
			case "Y", "y":
				return quitApp()
			case "N", "n":
				return cancelQuit()
			}
		}
	}
	return m, nil
}

func (m model) UpdateAddView(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd tea.Cmd
	)

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "tab":
			if m.addFocus == "input" {
				m.addFocus = "buttons"
				m.addInput.Blur()
			} else {
				m.addFocus = "input"
				m.addInput.Focus()
			}
			return m, nil
		case "enter":
			if m.addAction == Save && m.addInput.Value() != "" {
				u := url.NewUrlItem(m.addInput.Value())
				u.Start()
				m.urls = append(m.urls, u)
				m.adding = false
				m.addInput.Reset()
				return m, nil
			} else if m.addAction == Cancel {
				m.adding = false
				m.addInput.Reset()
				return m, nil
			}
		case "esc":
			m.adding = false
			m.addInput.Reset()
			return m, nil
		case "left":
			if m.addFocus == "buttons" {
				m.addAction = Save
			}
		case "right":
			if m.addFocus == "buttons" {
				m.addAction = Cancel
			}
		default:
			if m.addFocus == "input" {
				m.addInput, cmd = m.addInput.Update(msg)
				return m, cmd
			}
		}
	}
	return m, nil
}

func (m model) UpdateSelectedChoice(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	select {
	case data, ok := <-m.choice.StdoutBuf:
		if !ok {
			m.choiceBuf = "yt-dlp is done"
		} else {
			cleaned := ansiRe.ReplaceAllString(string(data), "")
			cleaned = controlRe.ReplaceAllString(cleaned, "")
			m.choiceBuf += cleaned + "\n"
		}
	case data, ok := <-m.choice.StderrBuf:
		if !ok {
			m.choiceBuf = "yt-dlp is done"
		} else {
			cleaned := ansiRe.ReplaceAllString(string(data), "")
			cleaned = controlRe.ReplaceAllString(cleaned, "")
			m.choiceBuf += cleaned + "\n"
		}
	default:
	}
	m.vp.SetContent(m.choiceBuf)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.table = m.table.
			WithMinimumHeight(m.height).
			WithPageSize(m.height - 6)

		m.vp = viewport.New(m.width, m.height)
		m.vp.Style = loggingViewStyle
	case tea.KeyMsg:
		switch keypress := msg.String(); keypress {
		case "q", "ctrl+c":
			m.vp = viewport.New(0, 0)
			m.choice.Logging = false
			m.choice = nil
			m.choiceBuf = ""
			return m, nil
		default:
			m.vp, cmd = m.vp.Update(msg)
			return m, cmd
		}
	}

	m.vp, cmd = m.vp.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m model) View() string {
	if m.choice != nil {
		return lipgloss.Place(m.width, 0,
			lipgloss.Center, lipgloss.Center,
			m.vp.View())
	}

	if m.adding {
		var saveButton, cancelButton string

		switch m.addAction {
		case Cancel:
			saveButton = buttonStyle.Render("Save")
			cancelButton = buttonActiveStyle.Render("Cancel")
		case Save:
			saveButton = buttonActiveStyle.Render("Save")
			cancelButton = buttonStyle.Render("Cancel")
		}

		question := "URL:"
		inputView := m.addInput.View()
		buttons := lipgloss.JoinHorizontal(lipgloss.Top, saveButton, cancelButton)
		ui := lipgloss.JoinVertical(lipgloss.Center, question, inputView, buttons)

		dialogRender := dialogBoxStyle.Render(ui)
		m.table = m.table.
			WithMinimumHeight(m.height - (lipgloss.Height(dialogRender))).
			WithBaseStyle(tableBaseStyle)
		return lipgloss.Place(m.width, m.height,
			lipgloss.Center, lipgloss.Center,
			lipgloss.JoinVertical(lipgloss.Center, m.table.View(), dialogRender),
		)
	}

	if m.quitting {
		var okButton, cancelButton string
		yesLabel, noLabel := "Yes", "No"

		switch m.quitAction {
		case No:
			okButton = buttonStyle.Render(yesLabel)
			cancelButton = buttonActiveStyle.Render(noLabel)
		case Yes:
			okButton = buttonActiveStyle.Render(yesLabel)
			cancelButton = buttonStyle.Render(noLabel)
		}

		question := "Do you want to quit the application?"
		buttons := lipgloss.JoinHorizontal(lipgloss.Top, okButton, cancelButton)
		ui := lipgloss.JoinVertical(lipgloss.Center, question, buttons)

		/*
		 * consider using overlay
		 * https://github.com/charmbracelet/lipgloss/pull/102#issuecomment-2900110821
		 */
		dialogRender := dialogBoxStyle.Render(ui)
		m.table = m.table.
			WithMinimumHeight(m.height - (lipgloss.Height(dialogRender))).
			WithBaseStyle(tableBaseStyle)
		return lipgloss.Place(m.width, m.height,
			lipgloss.Center, lipgloss.Center,
			lipgloss.JoinVertical(lipgloss.Center, m.table.View(), dialogRender),
		)
	}

	return lipgloss.Place(m.width, 0, lipgloss.Center, lipgloss.Center, m.table.View())
}

// Returns a pointer to the item and its index, or nil and -1 if not found.
func (m model) FindUrlItemByID(id uuid.UUID) (item *url.UrlItem, index int) {
	for i := range m.urls {
		if m.urls[i].ID == id {
			return m.urls[i], i
		}
	}
	return nil, -1
}

func (m *model) UpdateTable() {
	var columnUrlTitle string
	if m.table.GetIsFilterActive() {
		columnUrlTitle = fmt.Sprintf("%s (%d)/(%d) Refresh: %s", "URL", len(m.table.GetVisibleRows()), len(m.urls), m.updateDelay.String())
	} else {
		columnUrlTitle = fmt.Sprintf("%s (%d) Refresh: %s", "URL", len(m.urls), m.updateDelay.String())
	}

	columns := []table.Column{
		table.NewColumn(columnKeyURL, columnUrlTitle, 50).WithFiltered(true),
		table.NewColumn(columnKeyStatus, "Status", 16),
		table.NewColumn(columnKeyDuration, "Duration", 16),
	}

	rows := make([]table.Row, 0, len(m.urls))
	for _, u := range m.urls {
		rows = append(
			rows,
			table.NewRow(table.RowData{
				columnKeyId:           u.ID,
				columnKeyURL:          u.URL,
				columnKeyStatus:       table.NewStyledCell(u.Recording.String(), stageStyles[u.Recording]),
				columnKeyDuration:     u.DurationString(),
				columnKeyDurationSort: u.Duration(),
			}),
		)
	}

	m.table = m.table.WithColumns(columns).WithRows(rows)
}

func shouldInclude(input table.FilterFuncInput) bool {
	u := input.Row.Data[columnKeyURL].(string)

	matches := fuzzy.FindNoSort(input.Filter, []string{u})
	return len(matches) != 0
}

func rowStyle(input table.RowStyleFuncInput) lipgloss.Style {
	if input.IsHighlighted {
		return tableRowSelected
	}
	if input.Index%2 == 0 {
		return tableRowEvenBg
	}
	return tableRowOddBg
}

func consumeUnless(msg *tea.Msg, preserve []tea.Msg) {
	for _, p := range preserve {
		if reflect.TypeOf(*msg) == reflect.TypeOf(p) {
			return
		}
	}
	*msg = nil
}

func NewApp() *tea.Program {
	t := table.New([]table.Column{}).
		Border(customBorder).
		HeaderStyle(tableHeaderStyle).
		Focused(true).
		Filtered(true).
		WithBaseStyle(tableActiveStyle).
		SortByDesc(columnKeyDurationSort).
		WithMissingDataIndicatorStyled(table.StyledCell{
			Style: tableMissingStyle,
			Data:  "N/A",
		}).
		WithRowStyleFunc(rowStyle)

	addInput := textinput.New()
	addInput.Placeholder = "Enter URL"
	addInput.Width = 80

	m := model{
		table:           t,
		urls:            []*url.UrlItem{},
		filterTextInput: textinput.New(),
		addInput:        addInput,
		addAction:       Save,
		addFocus:        "input",
		updateDelay:     200 * time.Millisecond,
	}
	m.UpdateTable()

	app := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())

	return app
}
