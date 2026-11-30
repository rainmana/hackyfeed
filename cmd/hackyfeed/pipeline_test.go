package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rainmana/hackyfeed/internal/db"
)

const forkURL = "https://reader.example/llm-catalog/"

// The CLI runs in a subprocess because errors exit the program. Only that
// subprocess uses this transport, including for the first published-state check.
type fixtureGitHubRound string

func (round fixtureGitHubRound) RoundTrip(req *http.Request) (*http.Response, error) {
	code := http.StatusOK
	body := `{"items":[]}`
	switch {
	case req.URL.String() == forkURL+"catalog.manifest.json":
		code, body = http.StatusNotFound, ""
	case req.URL.String() == "https://raw.githubusercontent.com/sample/model-viewer/HEAD/README.md":
		body = "Model Viewer lists locally installed models."
	case req.URL.String() == "https://llm.example/v1/chat/completions" && req.Method == http.MethodPost:
		if req.Header.Get("Authorization") == "Bearer valid-test-key" {
			body = `{"choices":[{"message":{"content":"Lists local models."}}]}`
		} else {
			code, body = http.StatusUnauthorized, "Invalid test credential"
		}
	case req.URL.Host == "api.github.com" && req.URL.Path == "/search/repositories":
		if round != "recover" && strings.Contains(req.URL.Query().Get("q"), "topic:llm-serving ") {
			names := []string{"model-viewer"}
			if round == "2" {
				names = append(names, "token-counter")
			}
			var items []string
			for _, name := range names {
				items = append(items, fmt.Sprintf(`{"full_name":"sample/%[1]s","owner":{"login":"sample"},"name":"%[1]s","html_url":"https://github.com/sample/%[1]s","description":"About %[1]s","topics":["llm-serving"],"stargazers_count":20}`, name))
			}
			body = `{"items":[` + strings.Join(items, ",") + `]}`
		}
	default:
		return nil, fmt.Errorf("unexpected network request %s", req.URL)
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestPipelineCLI(t *testing.T) {
	if round := os.Getenv("HACKYFEED_TEST_ROUND"); round != "" {
		http.DefaultTransport = fixtureGitHubRound(round)
		os.Args = []string{"hackyfeed", "all"}
		main()
	}
}

func runPipelineCLI(root, round string) ([]byte, error) {
	cli := exec.Command(os.Args[0], "-test.run=^TestPipelineCLI$")
	cli.Dir = root
	cli.Env = append(os.Environ(), "HACKYFEED_TEST_ROUND="+round)
	return cli.CombinedOutput()
}

func TestLLMFeedUpdates(t *testing.T) {
	hugo := os.Getenv("HUGO_BIN")
	if hugo == "" {
		t.Skip("set HUGO_BIN to run the Hugo integration test")
	}
	root := t.TempDir()
	profile := filepath.Join("feeds", "llm")
	site := filepath.Join(root, profile, "site")
	checkout := filepath.Join("..", "..")
	for _, dir := range []string{"site/themes", "feeds/llm/data", "feeds/llm/site/content/pages", "feeds/llm/site/content/awesome"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(checkout, dir))); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"hackyfeed.toml", "site/hugo.toml"} {
		content := readPipelineFile(t, filepath.Join(checkout, profile, path))
		if err := os.WriteFile(filepath.Join(root, profile, path), content, 0644); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HACKYFEED_CONFIG", filepath.Join(profile, "hackyfeed.toml"))
	t.Setenv("HACKYFEED_BASE_URL", forkURL)
	for _, key := range []string{"HACKYFEED_CATALOG", "HACKYFEED_SITE", "HACKYFEED_DB", "GITHUB_TOKEN"} {
		t.Setenv(key, "")
	}
	seedPath := filepath.Join(root, profile, "data", "catalog.jsonl")
	expected := catalogSummaries(t, seedPath)
	if len(expected) == 0 {
		t.Fatal("expected an offline LLM starter catalog")
	}
	for i, name := range []string{"model-viewer", "token-counter"} {
		if output, err := runPipelineCLI(root, fmt.Sprint(i+1)); err != nil {
			t.Fatalf("update %d: %v\n%s", i+1, err, output)
		}
		build := exec.Command(hugo, "--source", site, "--config", "hugo.toml,hackyfeed.generated.toml", "--minify")
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("Hugo build %d: %v\n%s", i+1, err, output)
		}
		expected["sample/"+name] = "About " + name
		public := filepath.Join(site, "public")
		if catalog := catalogSummaries(t, filepath.Join(public, "catalog.jsonl")); !maps.Equal(catalog, expected) {
			t.Fatalf("update %d catalog = %v, want %v", i+1, catalog, expected)
		}
		var rss struct {
			Items []struct {
				Link        string `xml:"link"`
				GUID        string `xml:"guid"`
				Description string `xml:"description"`
			} `xml:"channel>item"`
		}
		if err := xml.Unmarshal(readPipelineFile(t, filepath.Join(public, "feed.xml")), &rss); err != nil {
			t.Fatal(err)
		}
		if len(rss.Items) != len(expected) {
			t.Fatalf("update %d RSS item count = %d, want %d", i+1, len(rss.Items), len(expected))
		}
		guidSummaries := make(map[string]string)
		for _, item := range rss.Items {
			if item.Link != item.GUID {
				t.Fatalf("item link %q differs from its GUID %q", item.Link, item.GUID)
			}
			guidSummaries[item.GUID] = item.Description
		}
		home := string(readPipelineFile(t, filepath.Join(public, "index.html")))
		for fullName, summary := range expected {
			route := "tools/" + strings.ReplaceAll(strings.ToLower(fullName), "/", "-") + "/"
			if guidSummaries[forkURL+route] != summary || !strings.Contains(home, "/llm-catalog/"+route) {
				t.Fatalf("update %d missing %s from fork RSS or homepage", i+1, fullName)
			}
		}
	}
}

func TestUpdatePublishesAndRecoversAfterLLMUnauthorized(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "feed.toml")
	if err := os.WriteFile(config, []byte("[fetch]\ntopics = ['llm-serving']\n[summarize]\nenabled = true\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HACKYFEED_CONFIG", config)
	t.Setenv("HACKYFEED_BASE_URL", forkURL)
	t.Setenv("HACKYFEED_DB", filepath.Join(root, "first.db"))
	t.Setenv("HACKYFEED_SITE", filepath.Join(root, "site"))
	t.Setenv("HACKYFEED_CATALOG", filepath.Join(root, "empty", "catalog.jsonl"))
	t.Setenv("LLM_API_BASE", "https://llm.example/v1")
	t.Setenv("LLM_API_KEY", "expired-test-key")
	t.Setenv("GITHUB_TOKEN", "")
	output, err := runPipelineCLI(root, "unauthorized")
	if err == nil || !bytes.Contains(output, []byte("401")) {
		t.Fatalf("wanted a visible HTTP 401 error, got %v\n%s", err, output)
	}
	published := filepath.Join(root, "site", "static", "catalog.jsonl")
	var pending db.CatalogEntry
	if err := json.Unmarshal(readPipelineFile(t, published), &pending); err != nil {
		t.Fatal(err)
	}
	if pending.FullName != "sample/model-viewer" || !pending.SummaryPending || pending.AISummary != "About model-viewer" {
		t.Fatalf("incorrect pending discovery after 401: %+v", pending)
	}

	// A fresh runner has only the published catalog. GitHub returns zero hits
	// this time so the previous record can reach the LLM only through restore.
	t.Setenv("HACKYFEED_DB", filepath.Join(root, "fresh.db"))
	t.Setenv("HACKYFEED_CATALOG", published)
	t.Setenv("LLM_API_KEY", "valid-test-key")
	if output, err := runPipelineCLI(root, "recover"); err != nil {
		t.Fatalf("enrichment after restoring the catalog: %v\n%s", err, output)
	}
	var enriched db.CatalogEntry
	if err := json.Unmarshal(readPipelineFile(t, published), &enriched); err != nil {
		t.Fatal(err)
	}
	if enriched.FullName != pending.FullName || !enriched.FirstSeen.Equal(pending.FirstSeen) || enriched.SummaryPending || enriched.AISummary != "Lists local models." {
		t.Fatalf("incorrect enriched discovery: %+v", enriched)
	}
}

func readPipelineFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func catalogSummaries(t *testing.T, path string) map[string]string {
	t.Helper()
	entries := make(map[string]string)
	for line := range bytes.Lines(readPipelineFile(t, path)) {
		var entry db.CatalogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		if _, exists := entries[entry.FullName]; exists {
			t.Fatalf("duplicate catalog entry %q", entry.FullName)
		}
		entries[entry.FullName] = entry.AISummary
	}
	return entries
}
