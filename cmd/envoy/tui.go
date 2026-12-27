package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/cloudkucooland/go-envoy"
	"github.com/urfave/cli/v3"
)

type tuiModel struct {
	env         *envoy.Envoy
	ctx         context.Context
	production  *envoy.Production
	inventory   []envoy.Inventory
	err         error
	loading     bool
	lastUpdated time.Time
	width       int
	height      int
}

type tickMsg time.Time
type dataMsg struct {
	prod *envoy.Production
	inv  []envoy.Inventory
}
type errMsg error

func initialTUIModel(env *envoy.Envoy, ctx context.Context) tuiModel {
	return tuiModel{
		env:     env,
		ctx:     ctx,
		loading: true,
	}
}

func (m tuiModel) Init() tea.Cmd {
	return tea.Batch(
		fetchDataCmd(m.env, m.ctx),
		tickCmd(),
	)
}

func tickCmd() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func fetchDataCmd(env *envoy.Envoy, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()

		prod, err := env.Production(pctx)
		if err != nil {
			return errMsg(err)
		}

		invPtr, err := env.Inventory(pctx)
		var inv []envoy.Inventory
		if err == nil && invPtr != nil {
			inv = *invPtr
		}

		return dataMsg{prod: prod, inv: inv}
	}
}

func (m tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, fetchDataCmd(m.env, m.ctx)
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tickMsg:
		return m, tea.Batch(
			fetchDataCmd(m.env, m.ctx),
			tickCmd(),
		)
	case dataMsg:
		m.production = msg.prod
		m.inventory = msg.inv
		m.loading = false
		m.lastUpdated = time.Now()
		m.err = nil
		return m, nil
	case errMsg:
		m.err = msg
		m.loading = false
		return m, nil
	}
	return m, nil
}

func (m tuiModel) View() string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	subStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	boxStyle := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)

	var sb strings.Builder

	sb.WriteString(titleStyle.Render("⚡ Envoy Live Monitor") + "\n")
	if !m.lastUpdated.IsZero() {
		sb.WriteString(subStyle.Render(fmt.Sprintf("Last Updated: %s", m.lastUpdated.Format("15:04:05"))) + "\n")
	} else {
		sb.WriteString(subStyle.Render("Connecting and fetching initial data...") + "\n")
	}

	if m.err != nil {
		sb.WriteString(errStyle.Render(fmt.Sprintf("Error: %v", m.err)) + "\n")
	}

	sb.WriteString("\n")

	// Production / Consumption summary
	var prodW, conW, netW float64
	if m.production != nil {
		for _, p := range m.production.Production {
			if p.Type == "inverters" || p.MeasurementType == "production" {
				prodW += p.WNow
			}
		}
		for _, c := range m.production.Consumption {
			if c.MeasurementType == "total-consumption" {
				conW = c.WNow
			}
			if c.MeasurementType == "net-consumption" {
				netW = c.WNow
			}
		}

		summary := fmt.Sprintf("Solar Production:  %.2f W\nTotal Consumption: %.2f W\nNet Grid:          %.2f W",
			prodW, conW, netW)
		sb.WriteString(boxStyle.Render(summary) + "\n\n")
	}

	// Inventory summary
	if len(m.inventory) > 0 {
		total := 0
		producing := 0
		communicating := 0
		for _, group := range m.inventory {
			for _, d := range group.Devices {
				total++
				if d.Producing {
					producing++
				}
				if d.Communicating {
					communicating++
				}
			}
		}
		invSummary := fmt.Sprintf("Microinverters: %d total | Producing: %d | Communicating: %d",
			total, producing, communicating)
		sb.WriteString(subStyle.Render(invSummary) + "\n")
	}

	sb.WriteString("\n" + subStyle.Render("[r] Refresh  [q] Quit"))

	return sb.String()
}

var tuiCommand = &cli.Command{
	Name:  "tui",
	Usage: "interactive terminal dashboard",
	Action: func(ctx context.Context, cmd *cli.Command) error {
		e, err := setupenvoy(ctx, cmd)
		if err != nil {
			return err
		}

		m := initialTUIModel(e, ctx)
		p := tea.NewProgram(m, tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("tui error: %w", err)
		}
		return nil
	},
}
