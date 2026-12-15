package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
}

func TestScanDictsOnlyRootRepos(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root,
		"sample-app/.git",
		"nested/sub-project/.git", // repo in subfolder: excluded
		"examples/hello/.git",     // same
		".cache/hidden-repo/.git", // hidden folder: excluded
		"notes/src",               // regular folder: not a repo
	)
	app := filepath.Join(root, "sample-app")
	cfg := &Config{
		Groups:   map[string]string{"Workspace": root},
		RepoTags: map[string][]string{app: {"Go"}},
	}

	got := ScanDicts(cfg)

	if len(got) != 1 || got[0].Name != "sample-app" {
		t.Fatalf("expected only sample-app, got %+v", got)
	}
	if !slices.Equal(got[0].Tags, []string{"Go"}) || got[0].Groups != "Workspace" || got[0].Path != app {
		t.Fatalf("unexpected repo data: %+v", got[0])
	}
}

func TestScanDictsSortedByGroupThenName(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	mkdirs(t, a, "zeta/.git", "alpha/.git")
	mkdirs(t, b, "beta/.git")

	got := ScanDicts(&Config{Groups: map[string]string{"B": b, "A": a}})

	order := []string{"alpha", "zeta", "beta"}
	if len(got) != len(order) {
		t.Fatalf("expected %d repositories, got %+v", len(order), got)
	}
	for i, name := range order {
		if got[i].Name != name {
			t.Fatalf("index %d: expected %s, got %s (list: %+v)", i, name, got[i].Name, got)
		}
	}
}

func TestAddTagRejectsEmptyAndDuplicates(t *testing.T) {
	isolate(t)
	cfg := &Config{Groups: map[string]string{}}

	if err := cfg.AddTag("Apps"); err != nil {
		t.Fatal(err)
	}
	if err := cfg.AddTag("apps"); err == nil {
		t.Error("duplicate tag with different casing should be rejected")
	}
	if err := cfg.AddTag("   "); err == nil {
		t.Error("empty tag should be rejected")
	}
	if !slices.Equal(cfg.Tags, []string{"Apps"}) {
		t.Errorf("tags = %v, expected [Apps]", cfg.Tags)
	}
}

func TestRemoveTagUnlinksFromAllRepos(t *testing.T) {
	isolate(t)
	cfg := &Config{
		Groups:   map[string]string{},
		Tags:     []string{"Apps", "SDKs"},
		RepoTags: map[string][]string{"/r/a": {"Apps", "SDKs"}, "/r/b": {"Apps"}},
	}

	if err := cfg.RemoveTag("Apps"); err != nil {
		t.Fatal(err)
	}

	if slices.Contains(cfg.Tags, "Apps") {
		t.Error("Apps should be removed from tags list")
	}
	if !slices.Equal(cfg.RepoTags["/r/a"], []string{"SDKs"}) {
		t.Errorf("/r/a should only keep SDKs, got %v", cfg.RepoTags["/r/a"])
	}
	if _, ok := cfg.RepoTags["/r/b"]; ok {
		t.Error("/r/b has no remaining tags and should be removed from map")
	}
}

func TestUpdateTagAddsAndRemovesInOneGo(t *testing.T) {
	isolate(t)
	cfg := &Config{
		Groups:   map[string]string{},
		Tags:     []string{"Apps", "SDKs"},
		RepoTags: map[string][]string{"/r/a": {"Apps"}, "/r/b": {"Apps", "SDKs"}},
	}

	if err := cfg.UpdateTag("Apps", []string{"/r/a", "/r/c"}, []string{"/r/b"}); err != nil {
		t.Fatal(err)
	}

	saved, err := InitConfig()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"/r/a": {"Apps"},
		"/r/b": {"SDKs"},
		"/r/c": {"Apps"},
	}
	for path, tags := range want {
		if !slices.Equal(saved.RepoTags[path], tags) {
			t.Errorf("%s on disk = %v, expected %v", path, saved.RepoTags[path], tags)
		}
	}

	if err := cfg.UpdateTag("Apps", nil, []string{"/r/a"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.RepoTags["/r/a"]; ok {
		t.Error("/r/a has no remaining tags and should be removed from config")
	}
}

func TestCleanConfigDropsOrphanRepoTags(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "active-repo/.git")
	active := filepath.Join(root, "active-repo")
	cfg := &Config{
		Groups:   map[string]string{},
		RepoTags: map[string][]string{active: {"Apps"}, filepath.Join(root, "deleted-repo"): {"Apps"}},
	}

	CleanConfig(cfg)

	if len(cfg.RepoTags) != 1 || cfg.RepoTags[active] == nil {
		t.Fatalf("only the existing repo link should remain, got %v", cfg.RepoTags)
	}
}

func TestDestinationsAreGroupRoots(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	mkdirs(t, a, "Apps/mobile-app/.git")

	got := Destinations(&Config{Groups: map[string]string{"Beta": b, "Alpha": a}})

	want := []Destination{{Label: "Alpha", Path: a}, {Label: "Beta", Path: b}}
	if !slices.Equal(got, want) {
		t.Fatalf("destinations = %+v, expected %+v", got, want)
	}
}
