package ui

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"qac/internal/commands"
	"qac/internal/config"
	"qac/internal/tasks"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Options struct {
	KeepOpen bool
}

func Run(cfg *config.Config, opts Options) (bool, error) {
	final, err := tea.NewProgram(newModel(cfg, opts), tea.WithAltScreen()).Run()
	if err != nil {
		return false, err
	}
	return final.(model).opened, nil
}

var keys = struct {
	Up, Down, Left, Right, Enter, Complete, Space, Back, Quit key.Binding
}{
	Up:       key.NewBinding(key.WithKeys("up", "ctrl+p")),
	Down:     key.NewBinding(key.WithKeys("down", "ctrl+n")),
	Left:     key.NewBinding(key.WithKeys("left")),
	Right:    key.NewBinding(key.WithKeys("right")),
	Enter:    key.NewBinding(key.WithKeys("enter")),
	Complete: key.NewBinding(key.WithKeys("tab")),
	Space:    key.NewBinding(key.WithKeys(" ")),
	Back:     key.NewBinding(key.WithKeys("esc")),
	Quit:     key.NewBinding(key.WithKeys("ctrl+c")),
}

type helpKeys []key.Binding

func (h helpKeys) ShortHelp() []key.Binding  { return h }
func (h helpKeys) FullHelp() [][]key.Binding { return [][]key.Binding{h} }

func hint(k, desc string) key.Binding { return key.NewBinding(key.WithKeys(k), key.WithHelp(k, desc)) }

var (
	normalHelp = helpKeys{hint("←/→", "tabs"), hint("↑/↓", "navigate"), hint("enter", "open"), hint("/", "commands"), hint("esc", "clear/quit")}
	cmdHelp    = helpKeys{hint("↑/↓", "navigate"), hint("tab", "complete"), hint("enter", "run"), hint("esc", "clear")}
)

var (
	panelBg = lipgloss.Color("#181825")

	tabStyle       = lipgloss.NewStyle().Padding(0, 3).Foreground(lipgloss.Color("#a6adc8")).Background(lipgloss.Color("#2a2440"))
	activeTabStyle = tabStyle.Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color("#6c5a8e")).Bold(true)
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#a6e3a1"))
	statusStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#f9e2af"))
	selStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#cba6f7"))
	itemStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#cdd6f4"))
	dimStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#6c7086"))
	tagStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("#89b4fa"))
	ruleStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#cba6f7"))

	panelBase  = lipgloss.NewStyle().Background(panelBg)
	panelTitle = panelBase.Foreground(lipgloss.Color("#f5c2e7")).Bold(true)
	panelDim   = panelBase.Foreground(lipgloss.Color("#9399b2"))
	panelSel   = panelBase.Foreground(lipgloss.Color("#cba6f7")).Bold(true)
	panelText  = panelBase.Foreground(lipgloss.Color("#cdd6f4"))
	panelErr   = panelBase.Foreground(lipgloss.Color("#f38ba8"))
)

const fixedLines = 8

const (
	mainPrompt      = "> "
	mainPlaceholder = "Filter repositories or / for commands..."
)

type model struct {
	cfg    *config.Config
	input  textinput.Model
	help   help.Model
	repos  []config.Dict
	tabs   []string
	tab    int
	status string

	filtered []config.Dict
	repoTerm string
	cursor   int
	offset   int

	cmds      []commands.Command
	cmdCursor int

	modal *modal

	width, height int
	keepOpen      bool
	openRepo      func(string) error
	opened        bool
	quitting      bool
}

func newModel(cfg *config.Config, opts Options) model {
	ti := textinput.New()
	ti.PromptStyle = selStyle
	ti.Focus()

	m := model{
		cfg:      cfg,
		input:    ti,
		help:     help.New(),
		keepOpen: opts.KeepOpen,
		openRepo: tasks.OpenCodium,
	}
	m.setPrompt(mainPrompt, mainPlaceholder)
	m.reload()
	m.refilter()
	return m
}

func parseQuery(q string) (cmdMode bool, term string) {
	q = strings.ToLower(strings.TrimSpace(q))
	if name, ok := strings.CutPrefix(q, "/"); ok {
		return true, name
	}
	return false, q
}

func filterRepos(repos []config.Dict, group, term string) []config.Dict {
	var out []config.Dict
	for _, r := range repos {
		if group != "" && r.Groups != group {
			continue
		}
		match := strings.Contains(strings.ToLower(r.Name), term)
		for _, t := range r.Tags {
			match = match || strings.Contains(strings.ToLower(t), term)
		}
		if match {
			out = append(out, r)
		}
	}
	return out
}

func filterCommands(term string) []commands.Command {
	var out []commands.Command
	for _, c := range commands.List {
		if strings.HasPrefix(c.Name, term) {
			out = append(out, c)
		}
	}
	return out
}

func (m model) cmdMode() bool {
	cmdMode, _ := parseQuery(m.input.Value())
	return m.modal == nil && cmdMode
}

func (m model) currentGroup() string {
	if m.tab == 0 {
		return "" // All tab
	}
	return m.tabs[m.tab]
}

func (m model) groupNames() []string {
	return slices.Sorted(maps.Keys(m.cfg.Groups))
}

func (m model) selectedRepo() *config.Dict {
	if len(m.filtered) == 0 {
		return nil
	}
	r := m.filtered[m.cursor]
	return &r
}

func (m *model) setPrompt(prompt, placeholder string) {
	m.input.Prompt = prompt
	m.input.Placeholder = placeholder
	if m.width > 0 {
		m.input.Width = m.width - lipgloss.Width(prompt) - 1
	}
}

func (m *model) reload() {
	current := m.currentGroupSafe()
	m.repos = config.ScanDicts(m.cfg)
	m.tabs = append([]string{"All"}, m.groupNames()...)
	m.tab = max(0, slices.Index(m.tabs, current))
	m.filtered = filterRepos(m.repos, m.currentGroup(), m.repoTerm)
	m.cursor = max(0, min(m.cursor, len(m.filtered)-1))
}

func (m model) currentGroupSafe() string {
	if m.tab <= 0 || m.tab >= len(m.tabs) {
		return "All"
	}
	return m.tabs[m.tab]
}

func (m *model) applyRepoFilter() {
	m.filtered = filterRepos(m.repos, m.currentGroup(), m.repoTerm)
	m.cursor, m.offset = 0, 0
}

func (m *model) refilter() {
	cmdMode, term := parseQuery(m.input.Value())
	m.cmds = filterCommands(term)
	m.cmdCursor = 0
	if !cmdMode && term != m.repoTerm {
		m.repoTerm = term
		m.applyRepoFilter()
	}
}

func (m model) listCap() int {
	return max(1, m.height-fixedLines-1)
}

func (m *model) scroll() {
	c := m.listCap()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+c {
		m.offset = m.cursor - c + 1
	}
}

func wrap(cursor, delta, n int) int {
	if n == 0 {
		return 0
	}
	return (cursor + delta + n) % n
}

func (m *model) move(delta int) {
	if m.cmdMode() {
		m.cmdCursor = wrap(m.cmdCursor, delta, len(m.cmds))
		return
	}
	m.cursor = wrap(m.cursor, delta, len(m.filtered))
	m.scroll()
}

func (m *model) switchTab(delta int) {
	m.tab = wrap(m.tab, delta, len(m.tabs))
	m.applyRepoFilter()
}

func (m *model) complete() {
	if len(m.cmds) == 0 {
		return
	}
	m.input.SetValue("/" + m.cmds[m.cmdCursor].Name)
	m.input.CursorEnd()
	m.refilter()
}

func (m *model) openSelectedRepo(repo *config.Dict) tea.Cmd {
	if err := m.openRepo(repo.Path); err != nil {
		m.status = "Error opening VSCodium: " + err.Error()
		return nil
	}
	m.opened = true
	if m.keepOpen {
		m.status = fmt.Sprintf("Opened %s [%s].", repo.Name, repo.Groups)
		return nil
	}
	m.quitting = true
	return tea.Quit
}

func (m model) Init() tea.Cmd { return textinput.Blink }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.help.Width = msg.Width - 1
		m.setPrompt(m.input.Prompt, m.input.Placeholder)
		m.scroll()
		return m, nil

	case tea.KeyMsg:
		if key.Matches(msg, keys.Quit) {
			return m, tea.Quit
		}
		if m.modal != nil {
			if handled, cmd := m.modalKey(msg); handled {
				return m, cmd
			}
			break
		}

		cmdMode := m.cmdMode()
		switch {
		case key.Matches(msg, keys.Back):
			if m.input.Value() == "" {
				return m, tea.Quit
			}
			m.input.Reset()
			m.refilter()
			return m, nil
		case key.Matches(msg, keys.Up):
			m.move(-1)
			return m, nil
		case key.Matches(msg, keys.Down):
			m.move(+1)
			return m, nil
		case !cmdMode && key.Matches(msg, keys.Left):
			m.switchTab(-1)
			return m, nil
		case !cmdMode && key.Matches(msg, keys.Right):
			m.switchTab(+1)
			return m, nil
		case cmdMode && key.Matches(msg, keys.Complete):
			m.complete()
			return m, nil
		case key.Matches(msg, keys.Enter):
			if cmdMode {
				if len(m.cmds) == 0 {
					return m, nil
				}
				return m, m.runCommand(m.cmds[m.cmdCursor].Name)
			}
			if repo := m.selectedRepo(); repo != nil {
				return m, m.openSelectedRepo(repo)
			}
			return m, nil
		}
	}

	before := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != before {
		if m.modal != nil {
			m.modal.cursor, m.modal.err = 0, ""
		} else {
			m.refilter()
		}
	}
	return m, cmd
}

func (m model) View() string {
	if m.width == 0 || m.quitting {
		return ""
	}

	var panel []string
	keymap := normalHelp
	switch {
	case m.modal != nil:
		panel, keymap = m.renderModal(), m.modal.help()
	case m.cmdMode():
		panel, keymap = m.renderCommands(), cmdHelp
	}
	focused := panel == nil

	title := " " + titleStyle.Render(fmt.Sprintf("Repositories (%d)", len(m.filtered)))
	if m.status != "" {
		title += "  " + statusStyle.Render(m.status)
	}

	lines := []string{m.renderTabs(), "", title}
	lines = append(lines, m.renderList(max(1, m.height-fixedLines-len(panel)), focused)...)
	lines = append(lines, "")
	lines = append(lines, panel...)
	rule := ruleStyle.Render(strings.Repeat("─", m.width))
	lines = append(lines, " "+m.help.View(keymap), rule, m.input.View(), rule)

	// Clip wide lines: if the terminal wraps a line, the input would be pushed off the footer.
	clip := lipgloss.NewStyle().MaxWidth(m.width)
	for i, l := range lines {
		lines[i] = clip.Render(l)
	}
	return strings.Join(lines, "\n")
}

func (m model) renderTabs() string {
	rendered := make([]string, len(m.tabs))
	for i, t := range m.tabs {
		style := tabStyle
		if i == m.tab {
			style = activeTabStyle
		}
		rendered[i] = style.Render(t)
	}

	start, end := 0, len(rendered)
	for end-start > 1 && lipgloss.Width(strings.Join(rendered[start:end], " ")) > m.width {
		if end-1 > m.tab {
			end--
		} else {
			start++
		}
	}
	return lipgloss.PlaceHorizontal(m.width, lipgloss.Center, strings.Join(rendered[start:end], " "))
}

func (m model) renderList(height int, focused bool) []string {
	var lines []string

	switch {
	case len(m.repos) == 0:
		lines = introLines()
	case len(m.filtered) == 0:
		lines = append(lines, dimStyle.Render("  No repositories found"))
	}

	capacity, offset := max(1, height-1), m.offset
	if m.cursor >= offset+capacity {
		offset = m.cursor - capacity + 1
	}
	offset = min(offset, m.cursor)
	end := min(len(m.filtered), offset+capacity)
	visible := m.filtered[offset:end]

	nameWidth, groupWidth := 0, 0
	for _, r := range visible {
		nameWidth = max(nameWidth, lipgloss.Width(r.Name))
		groupWidth = max(groupWidth, lipgloss.Width(r.Groups))
	}

	for i, r := range visible {
		name := pad(r.Name, nameWidth)
		prefix, line := dimStyle.Render("  • "), itemStyle.Render(name)
		if offset+i == m.cursor {
			if focused {
				prefix, line = selStyle.Render("  > "), selStyle.Render(name)
			} else {
				prefix = dimStyle.Render("  > ")
			}
		}
		if m.tab == 0 {
			line += dimStyle.Render("  " + pad(r.Groups, groupWidth))
		}
		if len(r.Tags) > 0 {
			line += tagStyle.Render("  " + strings.Join(r.Tags, ", "))
		}
		lines = append(lines, prefix+line)
	}

	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	if end < len(m.filtered) {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↓ %d more", len(m.filtered)-end)))
	} else {
		lines = append(lines, "")
	}
	return lines[:height]
}

func introLines() []string {
	return []string{
		"",
		"  " + titleStyle.Render("Welcome to Quick Access Code"),
		"  " + itemStyle.Render("Open your repositories in Codium in a few keystrokes."),
		"",
		"  " + itemStyle.Render("To get started, type ") + selStyle.Render("/add") + itemStyle.Render(" and choose a group folder."),
		"  " + dimStyle.Render("Then organize with /tag add and /tag set, or create repositories with /new."),
	}
}

func pad(s string, w int) string {
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

type panelItem struct{ left, right string }

func (m model) panel(title, hint string, notes []string, items []panelItem, cursor int) []string {
	w := m.width - 2
	inner := w - 4

	row := func(left, right string) string {
		if lipgloss.Width(left)+lipgloss.Width(right)+1 > inner {
			right = ""
		}
		left = lipgloss.NewStyle().MaxWidth(inner).Render(left)
		gap := max(1, inner-lipgloss.Width(left)-lipgloss.Width(right))
		return " " + panelBase.Width(w).Padding(0, 2).Render(left+panelBase.Render(strings.Repeat(" ", gap))+right)
	}

	lines := []string{row("", ""), row(panelTitle.Render(title), panelDim.Render(hint))}
	for _, n := range notes {
		lines = append(lines, row(n, ""))
	}
	lines = append(lines, row("", ""))

	if len(items) > 0 {
		maxItems := max(1, m.height-fixedLines-len(lines)-1-3)
		start := max(0, cursor-maxItems+1)
		end := min(len(items), start+maxItems)
		for _, it := range items[start:end] {
			lines = append(lines, row(it.left, it.right))
		}
		lines = append(lines, row("", ""))
	}
	return lines
}

func (m model) renderCommands() []string {
	var items []panelItem
	for i, c := range m.cmds {
		name := panelText.Render("  /" + c.Name)
		if i == m.cmdCursor {
			name = panelSel.Render("> /" + c.Name)
		}
		items = append(items, panelItem{name, panelDim.Render(c.Description)})
	}
	if len(items) == 0 {
		items = append(items, panelItem{left: panelDim.Render("  No commands found")})
	}
	return m.panel("/ Commands", "Description", nil, items, m.cmdCursor)
}
