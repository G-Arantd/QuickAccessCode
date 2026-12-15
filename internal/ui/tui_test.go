package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"qac/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

type fixture struct {
	root, home string
	cfg        *config.Config
	opened     []string
	openErr    error
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)

	root := t.TempDir()
	for _, d := range []string{
		"Core/app-mobile/.git",
		"Core/sdk-go/.git",
		"Games/map-editor/.git",
		"Games/quest-engine/.git",
		"Work/billing-api/.git",
	} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	f := &fixture{root: root, home: home}
	f.cfg = &config.Config{
		Groups: map[string]string{
			"Core":  filepath.Join(root, "Core"),
			"Games": filepath.Join(root, "Games"),
			"Work":  filepath.Join(root, "Work"),
		},
		Tags: []string{"Apps", "Internal", "SDKs"},
		RepoTags: map[string][]string{
			f.repo("Core/app-mobile"): {"Apps"},
			f.repo("Core/sdk-go"):     {"SDKs"},
		},
	}
	return f
}

func (f *fixture) repo(rel string) string { return filepath.Join(f.root, rel) }

func (f *fixture) model() model {
	return f.modelWith(Options{})
}

func (f *fixture) modelWith(opts Options) model {
	m := newModel(f.cfg, opts)
	m.openRepo = func(path string) error {
		if f.openErr != nil {
			return f.openErr
		}
		f.opened = append(f.opened, path)
		return nil
	}
	return send(m, tea.WindowSizeMsg{Width: 90, Height: 30})
}

func send(m model, msgs ...tea.Msg) model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(model)
	}
	return m
}

func typed(s string) tea.Msg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

var (
	enter = tea.KeyMsg{Type: tea.KeyEnter}
	right = tea.KeyMsg{Type: tea.KeyRight}
	down  = tea.KeyMsg{Type: tea.KeyDown}
	esc   = tea.KeyMsg{Type: tea.KeyEsc}
	space = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	ctrlU = tea.KeyMsg{Type: tea.KeyCtrlU}
)

func TestFilterReposMatchesNameAndTags(t *testing.T) {
	repos := []config.Dict{
		{Name: "app-mobile", Groups: "Core", Tags: []string{"Apps", "Internal"}},
		{Name: "sdk-go", Groups: "Core", Tags: []string{"SDKs"}},
		{Name: "quest-engine", Groups: "Games"},
	}
	cases := map[string][]string{
		"quest":    {"quest-engine"},
		"internal": {"app-mobile"}, // second tag also matches
		"sdk":      {"sdk-go"},
	}
	for q, want := range cases {
		_, term := parseQuery(strings.ToUpper(q))
		var got []string
		for _, r := range filterRepos(repos, "", term) {
			got = append(got, r.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("filter %q = %v, expected %v", q, got, want)
		}
	}
	if got := filterRepos(repos, "Games", ""); len(got) != 1 {
		t.Errorf("Games tab must not show repos from other groups: %v", got)
	}
}

func TestParseQueryDetectsCommandMode(t *testing.T) {
	cases := []struct {
		in      string
		cmdMode bool
		term    string
	}{
		{"", false, ""},
		{"add", false, "add"},
		{"/", true, ""},
		{"/TAG S", true, "tag s"},
		{"  /add ", true, "add"},
	}
	for _, c := range cases {
		cmdMode, term := parseQuery(c.in)
		if cmdMode != c.cmdMode || term != c.term {
			t.Errorf("parseQuery(%q) = (%v, %q), expected (%v, %q)", c.in, cmdMode, term, c.cmdMode, c.term)
		}
	}
}

func TestFilterCommandsByPrefix(t *testing.T) {
	names := func(term string) []string {
		var out []string
		for _, c := range filterCommands(term) {
			out = append(out, c.Name)
		}
		return out
	}
	if got := names("tag"); !slices.Equal(got, []string{"tag add", "tag remove", "tag set"}) {
		t.Errorf("/tag = %v", got)
	}
	if got := names("tag s"); !slices.Equal(got, []string{"tag set"}) {
		t.Errorf("/tag s = %v", got)
	}
	if got := names("re"); !slices.Equal(got, []string{"remove", "refresh"}) {
		t.Errorf("/re = %v", got)
	}
}

func TestEnterOpensRepoFromCurrentTab(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), right, right, right) // All -> Core -> Games -> Work
	next, cmd := m.Update(enter)
	m = next.(model)

	want := []string{f.repo("Work/billing-api")}
	if !slices.Equal(f.opened, want) {
		t.Fatalf("expected to open %v, got %v", want, f.opened)
	}
	if !m.opened {
		t.Fatal("opening a repo in default mode must signal closing the console")
	}
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("default mode must quit the TUI after opening a repo")
	}
}

func TestEnterOpenErrorKeepsTUIOpenWithoutClosingConsole(t *testing.T) {
	f := newFixture(t)
	f.openErr = errors.New("codium not found")
	m := f.model()

	next, cmd := m.Update(enter)
	m = next.(model)

	if m.opened {
		t.Fatal("open error must not signal closing the console")
	}
	if cmd != nil {
		t.Fatal("TUI must remain open to display the error to the user")
	}
	if !strings.Contains(m.status, "codium not found") {
		t.Fatalf("status should expose the error, got %q", m.status)
	}
}

func TestKeepOpenAllowsOpeningMultipleRepos(t *testing.T) {
	f := newFixture(t)
	m := f.modelWith(Options{KeepOpen: true})

	next, cmd := m.Update(enter)
	m = next.(model)
	if cmd != nil {
		t.Fatal("with KeepOpen enabled, opening the first repo must not quit the TUI")
	}
	if !m.opened {
		t.Fatal("opening a repo with KeepOpen must record that a repo was opened")
	}
	if !strings.Contains(m.status, "app-mobile") {
		t.Fatalf("status should report the opened repo, got %q", m.status)
	}

	m = send(m, down)
	next, cmd = m.Update(enter)
	m = next.(model)
	if cmd != nil {
		t.Fatal("opening the second repo with KeepOpen must not quit the TUI")
	}

	want := []string{
		f.repo("Core/app-mobile"),
		f.repo("Core/sdk-go"),
	}
	if !slices.Equal(f.opened, want) {
		t.Fatalf("opened repos = %v, expected %v", f.opened, want)
	}

	next, cmd = m.Update(esc)
	m = next.(model)
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("esc should quit the TUI when the user finishes opening repos")
	}
	if !m.opened {
		t.Fatal("quitting after opening repos in KeepOpen mode must also close the console")
	}
}

func TestKeepOpenQuitWithoutOpeningDoesNotCloseConsole(t *testing.T) {
	f := newFixture(t)
	m := f.modelWith(Options{KeepOpen: true})

	next, cmd := m.Update(esc)
	m = next.(model)
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("esc with empty input should quit")
	}
	if m.opened {
		t.Fatal("quitting KeepOpen mode without opening any repo must not close the console")
	}
}

func TestEscClearsThenQuits(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("quest"), esc)
	if m.input.Value() != "" || len(m.filtered) != 5 {
		t.Fatalf("esc should clear the filter; input=%q, %d repos", m.input.Value(), len(m.filtered))
	}
	next, cmd := m.Update(esc)
	m = next.(model)
	if cmd == nil || cmd() != tea.Quit() {
		t.Fatal("esc with empty input should quit")
	}
	if m.opened || len(f.opened) > 0 {
		t.Fatal("quitting with esc without opening a repo must not open anything or close the console")
	}
}

func TestEnterWithNoMatchesDoesNothing(t *testing.T) {
	f := newFixture(t)
	if m := send(f.model(), typed("zzz"), enter); m.opened || len(f.opened) > 0 {
		t.Fatalf("should not open anything, opened=%v repos=%v", m.opened, f.opened)
	}
}

func TestCommandModeKeepsRepoSelection(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), down, typed("/"), right)
	if r := m.selectedRepo(); r == nil || r.Name != "sdk-go" {
		t.Fatalf("selection should stay on sdk-go, got %+v", r)
	}
	if m.tab != 0 {
		t.Fatalf("tab changed to %d while in command mode", m.tab)
	}
}

func TestTagAddPersists(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag add"), enter, typed("Legacy"), enter)

	if m.modal != nil {
		t.Fatal("modal should close after creating tag")
	}
	saved, err := config.InitConfig()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(saved.Tags, "Legacy") {
		t.Fatalf("tag was not saved to disk: %v", saved.Tags)
	}
}

func TestTagAddDuplicateKeepsModalOpen(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag add"), enter, typed("apps"), enter)

	if m.modal == nil || m.modal.err == "" {
		t.Fatal("duplicate tag should keep modal open with an error")
	}
	if len(f.cfg.Tags) != 3 {
		t.Fatalf("no tag should have been created: %v", f.cfg.Tags)
	}
}

func TestEscCancelsModalWithoutSaving(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag add"), enter, typed("Draft"), esc)

	if m.modal != nil {
		t.Fatal("esc should close the modal")
	}
	if slices.Contains(f.cfg.Tags, "Draft") {
		t.Fatal("esc must not create the tag")
	}
	if m.input.Prompt != mainPrompt {
		t.Fatalf("input should return to main prompt, got %q", m.input.Prompt)
	}
}

func TestTagSetEditsManyReposAtOnce(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag set"), enter)
	if m.modal == nil || !slices.Equal(m.modal.options, []string{"Apps", "Internal", "SDKs"}) {
		t.Fatalf("first step should list tags, got %+v", m.modal)
	}

	m = send(m, typed("apps"), enter)
	if m.modal == nil || len(m.modal.options) != 5 {
		t.Fatalf("second step should list all 5 repositories, got %+v", m.modal)
	}
	var checked []string
	for _, o := range m.modal.options {
		if m.modal.checked[o] {
			checked = append(checked, strings.Fields(o)[0])
		}
	}
	if !slices.Equal(checked, []string{"app-mobile"}) {
		t.Fatalf("only repos with Apps should be pre-checked, got %v", checked)
	}

	send(m, space, down, space, down, down, space, enter)

	cases := map[string][]string{
		"Core/app-mobile":    nil,
		"Core/sdk-go":        {"Apps", "SDKs"},
		"Games/quest-engine": {"Apps"},
		"Games/map-editor":   nil,
	}
	for rel, want := range cases {
		if got := f.cfg.RepoTags[f.repo(rel)]; !slices.Equal(got, want) {
			t.Errorf("%s = %v, expected %v", rel, got, want)
		}
	}
}

func TestTagSetFilterKeepsHiddenChecks(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag set"), enter, typed("apps"), enter)
	m = send(m, typed("games"), space, enter) // filters Games and checks map-editor

	if got := f.cfg.RepoTags[f.repo("Games/map-editor")]; !slices.Equal(got, []string{"Apps"}) {
		t.Fatalf("map-editor should gain Apps, got %v", got)
	}
	if got := f.cfg.RepoTags[f.repo("Core/app-mobile")]; !slices.Equal(got, []string{"Apps"}) {
		t.Fatalf("app-mobile was checked outside the filter and must keep the tag, got %v", got)
	}
}

func TestTagSetWithoutChangesKeepsConfig(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/tag set"), enter, typed("sdks"), enter, enter)

	if m.modal != nil {
		t.Fatal("modal should close")
	}
	if got := f.cfg.RepoTags[f.repo("Core/sdk-go")]; !slices.Equal(got, []string{"SDKs"}) {
		t.Fatalf("nothing should have changed, got %v", got)
	}
}

func TestAddUsesFolderNameByDefault(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.home, "Projects", "website", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	m := send(f.model(), typed("/add"), enter)
	if m.modal == nil || m.modal.dir != f.home {
		t.Fatalf("browser should open at home, got %+v", m.modal)
	}
	m = send(m, enter)
	if m.input.Value() != "Projects" {
		t.Fatalf("group name should default to folder name, got %q", m.input.Value())
	}
	m = send(m, enter)

	if f.cfg.Groups["Projects"] != filepath.Join(f.home, "Projects") {
		t.Fatalf("group was not added: %v", f.cfg.Groups)
	}
	if m.currentGroup() != "Projects" || len(m.filtered) != 1 {
		t.Fatalf("should open on the new group tab with its repo, tab=%q repos=%d", m.currentGroup(), len(m.filtered))
	}
}

func TestAddAcceptsCustomName(t *testing.T) {
	f := newFixture(t)
	if err := os.MkdirAll(filepath.Join(f.home, "Projects"), 0o755); err != nil {
		t.Fatal(err)
	}

	send(f.model(), typed("/add"), enter, enter, ctrlU, typed("Personal"), enter)

	if f.cfg.Groups["Personal"] != filepath.Join(f.home, "Projects") {
		t.Fatalf("expected Personal group pointing to Projects, got %v", f.cfg.Groups)
	}
	if _, ok := f.cfg.Groups["Projects"]; ok {
		t.Fatal("should not also create a group with the folder name")
	}
}

func TestRemoveGroupUpdatesTabsAndList(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/remove"), enter, typed("games"), enter)

	if _, ok := f.cfg.Groups["Games"]; ok {
		t.Fatal("Games should have been removed")
	}
	if slices.Contains(m.tabs, "Games") || len(m.repos) != 3 {
		t.Fatalf("tabs/list did not reload: tabs=%v repos=%d", m.tabs, len(m.repos))
	}
}

func TestNewCreatesRepoAndReloadsList(t *testing.T) {
	f := newFixture(t)
	m := send(f.model(), typed("/new"), enter, typed("work"), enter, typed("new-repo"))

	next, cmd := m.Update(enter)
	m = next.(model)

	path := f.repo("Work/new-repo")
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		t.Fatalf(".git was not created at %s: %v", path, err)
	}
	if m.modal != nil {
		t.Fatal("modal should close after creating the repository")
	}
	if len(f.opened) != 0 || m.opened {
		t.Fatalf("/new must not open the repository in Codium, got %v", f.opened)
	}
	if cmd != nil {
		t.Fatal("/new must not quit the TUI")
	}
	found := false
	for _, r := range m.repos {
		if r.Path == path && r.Name == "new-repo" && r.Groups == "Work" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list should reload containing the new repo %s: %+v", path, m.repos)
	}
}

func TestViewFillsTerminalHeight(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		name   string
		height int
		keys   []tea.Msg
	}{
		{"normal", 30, nil},
		{"commands", 30, []tea.Msg{typed("/")}},
		{"commands in short terminal", 16, []tea.Msg{typed("/")}},
		{"text modal", 30, []tea.Msg{typed("/tag add"), enter}},
		{"multi-select modal", 16, []tea.Msg{typed("/tag set"), enter, enter}},
	}
	for _, c := range cases {
		m := send(newModel(f.cfg, Options{}), tea.WindowSizeMsg{Width: 90, Height: c.height})
		m = send(m, c.keys...)
		if got := strings.Count(m.View(), "\n") + 1; got != c.height {
			t.Errorf("%s: View has %d lines, expected %d", c.name, got, c.height)
		}
	}
}

func TestEmptyStateShowsIntro(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m := send(newModel(&config.Config{Groups: map[string]string{}}, Options{}), tea.WindowSizeMsg{Width: 90, Height: 24})
	view := m.View()
	for _, want := range []string{"Welcome to Quick Access Code", "/add"} {
		if !strings.Contains(view, want) {
			t.Errorf("intro should contain %q", want)
		}
	}
	if strings.Contains(view, "No repositories found") {
		t.Error("empty state with no repositories should not look like an empty filter result")
	}
}
