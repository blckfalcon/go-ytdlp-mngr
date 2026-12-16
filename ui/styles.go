package ui

import (
	"charm.land/lipgloss/v2"
	"github.com/blckfalcon/go-ytdlp-mngr/internal/url"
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

	tableInactiveBorderColor = lipgloss.Color("#585858")
	tableActiveBorderColor   = lipgloss.Color("#005eff")

	tableBaseStyle = lipgloss.NewStyle().
			BorderForeground(tableInactiveBorderColor).
			Foreground(lipgloss.Color("#ffffff"))

	tableActiveStyle = tableBaseStyle.BorderForeground(tableActiveBorderColor)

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

	stageStyles = map[url.DownloadStage]lipgloss.Style{
		url.StageNotStarted:  lipgloss.NewStyle().Foreground(lipgloss.Color("#00f")),
		url.StageDownloading: lipgloss.NewStyle().Foreground(lipgloss.Color("#0f0")),
		url.StageCompleted:   lipgloss.NewStyle().Foreground(lipgloss.Color("#088")),
		url.StageProcessing:  lipgloss.NewStyle().Foreground(lipgloss.Color("#f0f")),
		url.StageError:       lipgloss.NewStyle().Foreground(lipgloss.Color("#f00")),
	}

	tableRowEvenBg   = lipgloss.NewStyle().Background(lipgloss.Color("#1d1a25"))
	tableRowOddBg    = lipgloss.NewStyle().Background(lipgloss.Color("#171420"))
	tableRowSelected = lipgloss.NewStyle().Background(lipgloss.Color("#323260"))
)
