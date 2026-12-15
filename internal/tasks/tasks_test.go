package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitRepoCreatesGitDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Workspace", "new-repo")

	if err := InitRepo(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		t.Fatalf(".git was not created: %v", err)
	}
}

func TestInitRepoRefusesExistingFolder(t *testing.T) {
	path := t.TempDir()

	if err := InitRepo(path); err == nil {
		t.Fatal("should reject an existing folder")
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		t.Fatal("should not create .git inside an existing folder")
	}
}
