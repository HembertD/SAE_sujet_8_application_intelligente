package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	bridge "gitelligence-bridge"
	"gitelligence-bridge/models"
	"gitelligence-cli/views"
)

func TestReleaseNotesFilePathUsesTagsThenSha(t *testing.T) {
	cases := []struct {
		from, to models.CommitItem
		want     string
	}{
		{models.CommitItem{Sha: "a1b2c3d", Tag: "v1.0.0"}, models.CommitItem{Sha: "e4f5a6b", Tag: "v1.1.0"}, "v1.0.0_v1.1.0.md"},
		{models.CommitItem{Sha: "a1b2c3d", Tag: "v1.0.0"}, models.CommitItem{Sha: "e4f5a6b"}, "v1.0.0_e4f5a6b.md"},
		{models.CommitItem{Sha: "a1b2c3d", Tag: "release/2.0"}, models.CommitItem{Sha: "e4f5a6b", Tag: "v2:rc"}, "release-2.0_v2-rc.md"},
		{models.CommitItem{Tag: ".."}, models.CommitItem{Sha: "e4f5a6b"}, "inconnu_e4f5a6b.md"},
	}
	for _, c := range cases {
		got := views.ReleaseNotesFilePath(c.from, c.to)
		want := filepath.Join(views.ReleaseNotesDir, c.want)
		if got != want {
			t.Errorf("ReleaseNotesFilePath(%+v, %+v) = %q, attendu %q", c.from, c.to, got, want)
		}
	}
}

func TestSaveMarkdownFileCreatesReleaseNotesDir(t *testing.T) {
	repoRoot := t.TempDir()
	client := bridge.NewMockClient(repoRoot)
	relPath := filepath.Join(views.ReleaseNotesDir, "v1.0.0_v1.1.0.md")

	if err := client.SaveMarkdownFile(relPath, "# Release Notes\n"); err != nil {
		t.Fatalf("SaveMarkdownFile a échoué : %v", err)
	}
	data, err := os.ReadFile(filepath.Join(repoRoot, relPath))
	if err != nil {
		t.Fatalf("fichier non créé dans le dossier release-notes : %v", err)
	}
	if string(data) != "# Release Notes\n" {
		t.Errorf("contenu inattendu : %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "RELEASE_NOTES.md")); err == nil {
		t.Error("aucun RELEASE_NOTES.md ne doit plus être écrit à la racine du dépôt")
	}
}

func TestSaveMarkdownFileFromSubdirWritesAtGitRoot(t *testing.T) {
	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repoRoot, "src", "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}

	client := bridge.NewMockClient(sub)
	relPath := filepath.Join(views.ReleaseNotesDir, "v1.0.0_v1.1.0.md")
	if err := client.SaveMarkdownFile(relPath, "contenu"); err != nil {
		t.Fatalf("SaveMarkdownFile a échoué : %v", err)
	}

	if _, err := os.Stat(filepath.Join(repoRoot, relPath)); err != nil {
		t.Errorf("le fichier doit être à la racine du dépôt : %v", err)
	}
	if _, err := os.Stat(filepath.Join(sub, views.ReleaseNotesDir)); err == nil {
		t.Error("aucun dossier release-notes/ ne doit être créé dans le sous-dossier")
	}
}

func TestFindGitRootOutsideRepoReturnsDir(t *testing.T) {
	dir := t.TempDir()
	if got := bridge.FindGitRoot(dir); got != dir {
		t.Errorf("FindGitRoot(%q) = %q, attendu le dossier lui-même hors dépôt", dir, got)
	}
}
