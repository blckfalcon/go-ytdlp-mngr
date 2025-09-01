package ui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/evertras/bubble-table/table"
)

var (
	customBorder = table.Border{
		Top:    "─",
		Left:   "│",
		Right:  "│",
		Bottom: "─",

		TopRight:    "╮",
		TopLeft:     "╭",
		BottomRight: "╯",
		BottomLeft:  "╰",

		TopJunction:    "┬",
		LeftJunction:   "├",
		RightJunction:  "┤",
		BottomJunction: "┴",
		InnerJunction:  "┼",

		InnerDivider: "│",
	}

	tableBaseStyle = lipgloss.NewStyle().
			BorderForeground(lipgloss.Color("#585858")).
			Foreground(lipgloss.Color("#ffffff"))

	tableActiveStyle = tableBaseStyle.BorderForeground(lipgloss.Color("#005effff"))

	tableHeaderStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff"))
	tableMissingStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffaaaa"))

	loggingViewStyle = lipgloss.NewStyle().
				BorderStyle(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("#585858")).
				PaddingRight(2)

	dialogBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#005fff")).
			Padding(0, 0).
			BorderTop(true).
			BorderLeft(true).
			BorderRight(true).
			BorderBottom(true).Align()

	buttonStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ffffff")).
			Background(lipgloss.Color("#585858")).
			Padding(0, 3).Margin(1)

	buttonActiveStyle = buttonStyle.
				Background(lipgloss.Color("#0000d7")).
				Underline(true)
)
