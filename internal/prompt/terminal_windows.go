package prompt

import tea "github.com/charmbracelet/bubbletea"

func runTerminal(m *model, opts Options) (tea.Model, error) {
	return tea.NewProgram(m, tea.WithInput(opts.In), tea.WithOutput(opts.Out)).Run()
}
