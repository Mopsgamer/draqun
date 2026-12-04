package environment

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

func TestLoadMetaUsesLinkerGitInfo(t *testing.T) {
	oldHash, oldHashLong, oldBranch := GitHash, GitHashLong, GitBranch
	oldGitJson, oldGitHubCommit, oldGitHubBranch := GitJson, GitHubCommit, GitHubBranch
	oldPkgJson, oldGoMod := PkgJson, GoMod
	defer func() {
		GitHash, GitHashLong, GitBranch = oldHash, oldHashLong, oldBranch
		GitJson, GitHubCommit, GitHubBranch = oldGitJson, oldGitHubCommit, oldGitHubBranch
		PkgJson, GoMod = oldPkgJson, oldGoMod
	}()

	GitHash = "abc123"
	GitHashLong = "abc123456789"
	GitBranch = "feature/example"
	GitHubCommit = ""
	GitHubBranch = ""

	LoadMeta(fstest.MapFS{
		"package.json": &fstest.MapFile{Data: []byte(`{"name":"draqun","version":"1.0.0"}`)},
		"go.mod":       &fstest.MapFile{Data: []byte("module github.com/Mopsgamer/draqun\n\ngo 1.25.0\n")},
	})

	if GitJson != (GitInfo{Hash: GitHash, HashLong: GitHashLong, Branch: GitBranch}) {
		t.Fatalf("unexpected git info: %#v", GitJson)
	}
	if GitHubCommit != GitHubRepo+"/commit/"+GitHashLong {
		t.Fatalf("unexpected commit URL: %q", GitHubCommit)
	}
	if GitHubBranch != GitHubRepo+"/tree/"+GitBranch {
		t.Fatalf("unexpected branch URL: %q", GitHubBranch)
	}

	data, err := json.Marshal(GitJson)
	if err != nil {
		t.Fatalf("marshal git info: %v", err)
	}
	if string(data) != `{"hash":"abc123","hashLong":"abc123456789","branch":"feature/example"}` {
		t.Fatalf("unexpected git info JSON: %s", data)
	}
}

func TestEnsureEnvFileConcurrentCreation(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	const workers = 16

	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- ensureEnvFile(path)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("ensureEnvFile returned an error: %v", err)
		}
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read generated env file: %v", err)
	}
	if strings.Count(string(content), "JWT_KEY=") != 1 || !strings.Contains(string(content), "DB_PATH=app_data.db") {
		t.Fatalf("generated env file is incomplete: %q", content)
	}
}
