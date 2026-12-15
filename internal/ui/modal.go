package ui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"qac/internal/config"
	"qac/internal/tasks"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type modalKind int

const (
	modalText modalKind = iota
	modalSelect
	modalMulti
	modalBrowse
)

type modal struct {
	kind    modalKind
	title   string
	hint    string
	note    string
	prompt  string
	initial string
	options []string
	checked map[string]bool
	dir     string
	cursor  int
	err     string

	allowEmpty bool

	submit func(m *model, value string, picked []string) (*modal, error)
}

func (md *modal) visible(filter string) []string {
	filter = strings.ToLower(strings.TrimSpace(filter))
	var out []string
	for _, o := range md.options {
		if strings.Contains(strings.ToLower(o), filter) {
			out = append(out, o)
		}
	}
	return out
}

func (md *modal) setDir(dir string) {
	md.dir = dir
	md.options = config.SubDirs(dir)
	md.cursor = 0
}

func (md *modal) help() helpKeys {
	switch md.kind {
	case modalText:
		return helpKeys{hint("enter", "confirm"), hint("esc", "cancel")}
	case modalSelect:
		return helpKeys{hint("↑/↓", "navigate"), hint("type", "filter"), hint("enter", "select"), hint("esc", "cancel")}
	case modalMulti:
		return helpKeys{hint("↑/↓", "navigate"), hint("space", "toggle"), hint("enter", "save"), hint("esc", "cancel")}
	default:
		return helpKeys{hint("↑/↓", "move"), hint("→", "enter"), hint("←", "back"), hint("enter", "select"), hint("esc", "cancel")}
	}
}

func (m *model) openModal(md *modal) {
	if md.kind == modalMulti && md.checked == nil {
		md.checked = map[string]bool{}
	}
	if md.kind == modalBrowse {
		md.setDir(md.dir)
	}
	m.modal = md
	m.setPrompt(md.prompt, "")
	m.input.SetValue(md.initial)
	m.input.CursorEnd()
}

func (m *model) closeModal() {
	m.modal = nil
	m.setPrompt(mainPrompt, mainPlaceholder)
	m.input.Reset()
	m.refilter()
}

func (m *model) modalKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	md := m.modal
	vis := md.visible(m.input.Value())
	list := md.kind != modalText

	switch {
	case key.Matches(msg, keys.Back):
		m.closeModal()
		return true, nil
	case list && key.Matches(msg, keys.Up):
		md.cursor = wrap(md.cursor, -1, len(vis))
		return true, nil
	case list && key.Matches(msg, keys.Down):
		md.cursor = wrap(md.cursor, +1, len(vis))
		return true, nil
	case md.kind == modalMulti && key.Matches(msg, keys.Space):
		if len(vis) > 0 {
			o := vis[md.cursor]
			md.checked[o] = !md.checked[o]
		}
		return true, nil
	case md.kind == modalBrowse && key.Matches(msg, keys.Right):
		if len(vis) > 0 {
			md.setDir(filepath.Join(md.dir, vis[md.cursor]))
			m.input.Reset()
		}
		return true, nil
	case md.kind == modalBrowse && key.Matches(msg, keys.Left):
		md.setDir(filepath.Dir(md.dir))
		m.input.Reset()
		return true, nil
	case key.Matches(msg, keys.Enter):
		return true, m.submitModal(vis)
	}
	return false, nil
}

func (m *model) submitModal(vis []string) tea.Cmd {
	md := m.modal
	md.cursor = min(md.cursor, max(0, len(vis)-1))

	var value string
	var picked []string
	switch md.kind {
	case modalText:
		value = strings.TrimSpace(m.input.Value())
	case modalSelect:
		if len(vis) == 0 {
			return nil
		}
		value = vis[md.cursor]
	case modalMulti:
		for _, o := range md.options {
			if md.checked[o] {
				picked = append(picked, o)
			}
		}
		if len(picked) == 0 && !md.allowEmpty {
			md.err = "select at least one option with space"
			return nil
		}
	case modalBrowse:
		value = md.dir
		if len(vis) > 0 {
			value = filepath.Join(md.dir, vis[md.cursor])
		}
	}

	next, err := md.submit(m, value, picked)
	switch {
	case err != nil:
		md.err = err.Error()
	case next != nil:
		m.openModal(next)
	default:
		m.closeModal()
	}
	return nil
}

func (m model) renderModal() []string {
	md := m.modal
	title := md.title
	if md.kind == modalBrowse {
		title += " · " + shortPath(md.dir)
	}

	var notes []string
	if md.note != "" {
		notes = append(notes, panelDim.Render(md.note))
	}
	if md.err != "" {
		notes = append(notes, panelErr.Render("✗ "+md.err))
	}

	var items []panelItem
	if md.kind != modalText {
		vis := md.visible(m.input.Value())
		for i, o := range vis {
			label := o
			switch md.kind {
			case modalMulti:
				box := "[ ] "
				if md.checked[o] {
					box = "[x] "
				}
				label = box + o
			case modalBrowse:
				label = o + "/"
			}
			style, prefix := panelText, "  "
			if i == md.cursor {
				style, prefix = panelSel, "> "
			}
			items = append(items, panelItem{left: style.Render(prefix + label)})
		}
		if len(vis) == 0 {
			empty := "  No options found"
			if md.kind == modalBrowse && len(md.options) == 0 {
				empty = "  No subfolders. Press Enter to select this folder."
			}
			items = append(items, panelItem{left: panelDim.Render(empty)})
		}
	}
	return m.panel(title, md.hint, notes, items, md.cursor)
}

func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(p, home); ok {
			return "~" + rest
		}
	}
	return p
}

func (m *model) runCommand(name string) tea.Cmd {
	m.input.Reset()
	m.refilter()
	m.status = ""

	switch name {
	case "add":
		m.openModal(m.addModal())
	case "remove":
		m.openOrStatus(m.removeModal())
	case "new":
		m.openOrStatus(m.newRepoModal())
	case "tag add":
		m.openModal(m.tagAddModal())
	case "tag remove":
		m.openOrStatus(m.tagRemoveModal())
	case "tag set":
		m.openOrStatus(m.tagSetModal())
	case "config":
		m.openConfig()
	case "refresh":
		m.refresh()
	case "quit":
		return tea.Quit
	}
	return nil
}

func (m *model) openOrStatus(md *modal, reason string) {
	if md == nil {
		m.status = reason
		return
	}
	m.openModal(md)
}

func (m *model) addModal() *modal {
	home, _ := os.UserHomeDir()
	return &modal{
		kind: modalBrowse, title: "/add", hint: "Group folder", prompt: "folder> ", dir: home,
		submit: func(m *model, path string, _ []string) (*modal, error) {
			return &modal{
				kind: modalText, title: "/add · " + shortPath(path), hint: "Group name",
				note:   "Press Enter to keep the folder name; edit to customize.",
				prompt: "name> ", initial: filepath.Base(path),
				submit: func(m *model, name string, _ []string) (*modal, error) {
					if name == "" {
						return nil, errors.New("group name cannot be empty")
					}
					if _, ok := m.cfg.Groups[name]; ok {
						return nil, fmt.Errorf("group %q already exists", name)
					}
					if err := m.cfg.AddGroup(name, path); err != nil {
						return nil, err
					}
					m.reload()
					m.tab = max(0, slices.Index(m.tabs, name)) // open on the new group's tab
					m.applyRepoFilter()
					m.status = fmt.Sprintf("Group %q added.", name)
					return nil, nil
				},
			}, nil
		},
	}
}

func (m *model) removeModal() (*modal, string) {
	groups := m.groupNames()
	if len(groups) == 0 {
		return nil, "No groups to remove."
	}
	return &modal{
		kind: modalSelect, title: "/remove", hint: "Folders on disk are not deleted",
		prompt: "group> ", options: groups,
		submit: func(m *model, name string, _ []string) (*modal, error) {
			if err := m.cfg.RemoveGroup(name); err != nil {
				return nil, err
			}
			m.reload()
			m.status = fmt.Sprintf("Group %q removed.", name)
			return nil, nil
		},
	}, ""
}

func (m *model) newRepoModal() (*modal, string) {
	dests := config.Destinations(m.cfg)
	if len(dests) == 0 {
		return nil, "Add a group first (/add)."
	}
	labels := make([]string, len(dests))
	paths := make(map[string]string, len(dests))
	for i, d := range dests {
		labels[i], paths[d.Label] = d.Label, d.Path
	}

	return &modal{
		kind: modalSelect, title: "/new", hint: "Where to create the repository", prompt: "dest> ", options: labels,
		submit: func(m *model, label string, _ []string) (*modal, error) {
			return &modal{
				kind: modalText, title: "/new · " + label, hint: "Repository name",
				note: "Creates the folder and runs git init.", prompt: "name> ",
				submit: func(m *model, name string, _ []string) (*modal, error) {
					if name == "" || name == "." || name == ".." || strings.ContainsRune(name, '/') {
						return nil, errors.New("invalid name (cannot be empty or contain '/')")
					}
					path := filepath.Join(paths[label], name)
					if err := tasks.InitRepo(path); err != nil {
						return nil, err
					}
					m.reload()
					m.status = fmt.Sprintf("Repository %q created in %s.", name, label)
					return nil, nil
				},
			}, nil
		},
	}, ""
}

func (m *model) tagAddModal() *modal {
	return &modal{
		kind: modalText, title: "/tag add", hint: "New tag name", prompt: "tag> ",
		submit: func(m *model, name string, _ []string) (*modal, error) {
			if err := m.cfg.AddTag(name); err != nil {
				return nil, err
			}
			m.status = fmt.Sprintf("Tag %q created. Use /tag set to assign it.", name)
			return nil, nil
		},
	}
}

func (m *model) tagRemoveModal() (*modal, string) {
	if len(m.cfg.Tags) == 0 {
		return nil, "No tags created. Use /tag add."
	}
	return &modal{
		kind: modalSelect, title: "/tag remove", hint: "Removes from all repositories",
		prompt: "tag> ", options: slices.Clone(m.cfg.Tags),
		submit: func(m *model, tag string, _ []string) (*modal, error) {
			if err := m.cfg.RemoveTag(tag); err != nil {
				return nil, err
			}
			m.reload()
			m.status = fmt.Sprintf("Tag %q deleted.", tag)
			return nil, nil
		},
	}, ""
}

func (m *model) tagSetModal() (*modal, string) {
	if len(m.cfg.Tags) == 0 {
		return nil, "No tags created. Use /tag add."
	}
	if len(m.repos) == 0 {
		return nil, "No repositories to tag. Use /add."
	}
	return &modal{
		kind: modalSelect, title: "/tag set", hint: "Choose a tag", prompt: "tag> ", options: slices.Clone(m.cfg.Tags),
		submit: func(m *model, tag string, _ []string) (*modal, error) {
			labels, paths := repoLabels(m.repos)
			before := make(map[string]bool, len(labels)) // current tag state
			for i, r := range m.repos {
				before[labels[i]] = slices.Contains(r.Tags, tag)
			}
			return &modal{
				kind: modalMulti, title: "/tag set · " + tag, hint: "Checked items have the tag",
				prompt: "repos> ", options: labels, checked: maps.Clone(before), allowEmpty: true,
				submit: func(m *model, _ string, picked []string) (*modal, error) {
					var add, remove []string
					for _, l := range labels {
						now := slices.Contains(picked, l)
						switch {
						case now && !before[l]:
							add = append(add, paths[l])
						case !now && before[l]:
							remove = append(remove, paths[l])
						}
					}
					if len(add)+len(remove) == 0 {
						m.status = fmt.Sprintf("Tag %q: no changes.", tag)
						return nil, nil
					}
					if err := m.cfg.UpdateTag(tag, add, remove); err != nil {
						return nil, err
					}
					m.reload()
					m.status = fmt.Sprintf("Tag %q: +%d added, -%d removed.", tag, len(add), len(remove))
					return nil, nil
				},
			}, nil
		},
	}, ""
}

func repoLabels(repos []config.Dict) ([]string, map[string]string) {
	w := 0
	for _, r := range repos {
		w = max(w, lipgloss.Width(r.Name))
	}
	labels := make([]string, len(repos))
	paths := make(map[string]string, len(repos))
	for i, r := range repos {
		labels[i] = pad(r.Name, w) + "  " + r.Groups
		paths[labels[i]] = r.Path
	}
	return labels, paths
}

func (m *model) openConfig() {
	path, err := config.Path()
	if err == nil {
		err = tasks.OpenCodium(path)
	}
	if err != nil {
		m.status = "Error opening config.json: " + err.Error()
		return
	}
	m.status = "config.json opened in Codium. Use /refresh after saving."
}

func (m *model) refresh() {
	cfg, err := config.InitConfig()
	if err != nil {
		m.status = "Error reloading config: " + err.Error()
		return
	}
	config.CleanConfig(cfg)
	*m.cfg = *cfg
	m.reload()
	m.status = "Config reloaded."
}
