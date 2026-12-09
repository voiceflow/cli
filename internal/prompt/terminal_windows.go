package prompt

import tea "github.com/charmbracelet/bubbletea"

func runTerminal(m *model, opts Options) (tea.Model, error) {
	return runStandardTerminal(m, opts)
}
