package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Config struct {
	Groups   map[string]string   `json:"groups"`
	Tags     []string            `json:"tags,omitempty"`
	RepoTags map[string][]string `json:"repo_tags,omitempty"`
}

func (c *Config) AddGroup(name, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("the path specified is not a directory")
	}

	if c.Groups == nil {
		c.Groups = make(map[string]string)
	}

	c.Groups[name] = path

	err = SaveConfig(c)

	if err != nil {
		return err
	}

	return nil
}

func (c *Config) RemoveGroup(name string) error {
	delete(c.Groups, name)
	return SaveConfig(c)
}

func (c *Config) AddTag(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("tag name cannot be empty")
	}
	for _, t := range c.Tags {
		if strings.EqualFold(t, name) {
			return fmt.Errorf("tag %q already exists", t)
		}
	}
	c.Tags = append(c.Tags, name)
	slices.Sort(c.Tags)
	return SaveConfig(c)
}

func (c *Config) RemoveTag(name string) error {
	c.Tags = slices.DeleteFunc(c.Tags, func(t string) bool { return t == name })
	for path := range c.RepoTags {
		c.unlink(path, name)
	}
	return SaveConfig(c)
}

func (c *Config) UpdateTag(tag string, add, remove []string) error {
	if c.RepoTags == nil {
		c.RepoTags = make(map[string][]string)
	}
	for _, path := range add {
		if current := c.RepoTags[path]; !slices.Contains(current, tag) {
			current = append(current, tag)
			slices.Sort(current)
			c.RepoTags[path] = current
		}
	}
	for _, path := range remove {
		c.unlink(path, tag)
	}
	return SaveConfig(c)
}

func (c *Config) unlink(repoPath, tag string) {
	left := slices.DeleteFunc(c.RepoTags[repoPath], func(t string) bool { return t == tag })
	if len(left) == 0 {
		delete(c.RepoTags, repoPath)
		return
	}
	c.RepoTags[repoPath] = left
}

type Dict struct {
	Name   string
	Groups string
	Tags   []string
	Path   string
}

type Destination struct {
	Label string
	Path  string
}

const (
	configFile = "config.json"
)

func InitConfig() (*Config, error) {
	configPath, err := getDefaultConfigPath()
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			if err := setupConfig(); err != nil {
				return nil, err
			}
			info, err = os.Stat(configPath)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("config path is not a regular file: %s", configPath)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	if cfg.Groups == nil {
		cfg.Groups = make(map[string]string)
	}

	return &cfg, nil
}

func CleanConfig(cfg *Config) error {
	for key, path := range cfg.Groups {
		info, err := os.Stat(expandPath(path))

		if err != nil || !info.IsDir() {
			delete(cfg.Groups, key)
		}
	}

	for path := range cfg.RepoTags {
		if !isRepo(path) {
			delete(cfg.RepoTags, path)
		}
	}

	return nil
}

func SaveConfig(cfg *Config) error {
	cfgPath, err := getDefaultConfigPath()
	if err != nil {
		return err
	}

	cfgDir := filepath.Dir(cfgPath)

	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return err
	}

	return os.WriteFile(cfgPath, data, 0644)
}

func ScanDicts(cfg *Config) []Dict {
	var repos []Dict

	for category, dirPath := range cfg.Groups {
		resolvedPath := expandPath(dirPath)

		for _, name := range SubDirs(resolvedPath) {
			if path := filepath.Join(resolvedPath, name); isRepo(path) {
				repos = append(repos, Dict{Name: name, Groups: category, Tags: slices.Clone(cfg.RepoTags[path]), Path: path})
			}
		}
	}

	sort.Slice(repos, func(i, j int) bool {
		if repos[i].Groups == repos[j].Groups {
			return repos[i].Name < repos[j].Name
		}
		return repos[i].Groups < repos[j].Groups
	})

	return repos
}

func Destinations(cfg *Config) []Destination {
	var out []Destination
	for group, dirPath := range cfg.Groups {
		out = append(out, Destination{Label: group, Path: expandPath(dirPath)})
	}
	slices.SortFunc(out, func(a, b Destination) int { return strings.Compare(a.Label, b.Label) })
	return out
}

func SubDirs(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func setupConfig() error {
	cfg := Config{
		Groups: map[string]string{},
	}

	if err := SaveConfig(&cfg); err != nil {
		return err
	}

	return nil
}

func Path() (string, error) {
	return getDefaultConfigPath()
}

func getDefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()

	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".config", "qac", configFile), nil
}

func expandPath(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
