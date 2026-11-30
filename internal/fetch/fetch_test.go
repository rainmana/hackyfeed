package fetch

import (
	"bytes"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rainmana/hackyfeed/internal/config"
	"github.com/rainmana/hackyfeed/internal/db"
)

type searchReply string

func (reply searchReply) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(reply)))}, nil
}

func TestTopicSearchDistinguishesEmptyMalformedAndPartialPages(t *testing.T) {
	for _, test := range []struct {
		name        string
		body        string
		wantError   bool
		wantWarning string
		count       int
	}{
		{name: "empty", body: `{"items":[],"incomplete_results":false}`},
		{name: "missing items", body: `{}`, wantError: true},
		{name: "null items", body: `{"items":null}`, wantError: true},
		{name: "empty incomplete", body: `{"items":[],"incomplete_results":true}`, wantError: true},
		{name: "usable incomplete", body: `{"items":[{"full_name":"owner/library"}],"incomplete_results":true}`, wantWarning: "incomplete results", count: 1},
		{name: "invalid row followed by valid rows", body: `{"items":[{"full_name":"owner/../library"},{"full_name":"legacy--/dataset"},{"full_name":"owner/library"}]}`, wantWarning: "skipping invalid repository identity", count: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			database, err := db.Open(filepath.Join(t.TempDir(), "topic.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer database.Close()
			var logs bytes.Buffer
			defer log.SetOutput(log.Writer())
			log.SetOutput(&logs)
			client := &http.Client{Transport: searchReply(test.body)}
			err = fetchTopic(client, database, "", "llm", 10)
			if (err != nil) != test.wantError {
				t.Fatalf("unexpected search error: %v", err)
			}
			if !strings.Contains(logs.String(), test.wantWarning) {
				t.Fatalf("missing %q warning: %s", test.wantWarning, logs.String())
			}
			if count, err := db.Count(database); err != nil || count != test.count {
				t.Fatalf("count = %d, want %d (error %v)", count, test.count, err)
			}
		})
	}
}

func TestDatabaseWriteFailureIsFatalAfterSuccessfulSource(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "write-failure.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`CREATE TRIGGER fail_writes BEFORE INSERT ON repos
			WHEN new.full_name='owner/second' BEGIN SELECT RAISE(ABORT,'test write failed'); END`); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "- [library](https://github.com/owner"+r.URL.Path+")")
	}))
	defer server.Close()
	err = Run(database, "", &config.FetchConfig{AwesomeLists: []string{server.URL + "/first", server.URL + "/second"}})
	if !errors.Is(err, errCatalogWrite) {
		t.Fatalf("expected catalog write failure to reach caller, got %v", err)
	}
}

func TestParseAwesomeMarkdown(t *testing.T) {
	md := `## Go
- [owner/tool1](https://github.com/owner/tool1) - A pentesting tool for networks
- [org/scanner](https://github.com/org/scanner) - Fast port scanner
- This line has no link
## Python
- [dev/exploit-kit](https://github.com/dev/exploit-kit) - Exploit framework
`
	repos := ParseAwesomeMarkdown(md)
	if len(repos) != 3 {
		t.Fatalf("expected 3 repos, got %d", len(repos))
	}

	if repos[0].FullName != "owner/tool1" {
		t.Errorf("expected owner/tool1, got %s", repos[0].FullName)
	}
	if repos[0].Description != "A pentesting tool for networks" {
		t.Errorf("expected description, got %q", repos[0].Description)
	}
	if repos[0].Owner != "owner" {
		t.Errorf("expected owner, got %s", repos[0].Owner)
	}
	if repos[0].Source != "awesome-list" {
		t.Errorf("expected awesome-list source, got %s", repos[0].Source)
	}

	if repos[1].FullName != "org/scanner" {
		t.Errorf("expected org/scanner, got %s", repos[1].FullName)
	}

	if repos[2].FullName != "dev/exploit-kit" {
		t.Errorf("expected dev/exploit-kit, got %s", repos[2].FullName)
	}
}

func TestRunFailsWhenAllDiscoverySourcesFail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		http.Error(response, "upstream failed", http.StatusBadGateway)
	}))
	defer server.Close()
	database, err := db.Open(filepath.Join(t.TempDir(), "fetch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	err = Run(database, "", &config.FetchConfig{AwesomeLists: []string{server.URL}})
	if err == nil {
		t.Fatal("expected complete discovery failure to be returned")
	}
}

func TestRunReportsFailedSourcesAndKeepsSuccessfulRows(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if strings.HasPrefix(request.URL.Path, "/failed") {
			http.Error(response, "upstream failed", http.StatusBadGateway)
			return
		}
		response.Write([]byte("- [tool](https://github.com/owner/tool) - useful tool\n"))
	}))
	defer server.Close()
	database, err := db.Open(filepath.Join(t.TempDir(), "fetch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	err = Run(database, "", &config.FetchConfig{AwesomeLists: []string{server.URL + "/failed-first", server.URL + "/ok", server.URL + "/failed-last"}})
	if err == nil || !strings.Contains(err.Error(), "/failed-first") || !strings.Contains(err.Error(), "/failed-last") {
		t.Fatalf("expected both failed source URLs, got %v", err)
	}
	count, err := db.Count(database)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected successful source to be retained, got %d records", count)
	}
}

func TestRunRejectsEmptyAwesomeListAsFailedDiscovery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Write([]byte("<html>not the configured Markdown list</html>"))
	}))
	defer server.Close()
	database, err := db.Open(filepath.Join(t.TempDir(), "fetch.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := Run(database, "", &config.FetchConfig{AwesomeLists: []string{server.URL}}); err == nil {
		t.Fatal("expected a source with no repository links to fail discovery")
	}
}

func TestParseAwesomeMarkdownEdgeCases(t *testing.T) {
	// Multiple links on one line
	md := `- [a/b](https://github.com/a/b) and [c/d](https://github.com/c/d) - two tools`
	repos := ParseAwesomeMarkdown(md)
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos from multi-link line, got %d", len(repos))
	}

	// No links
	md = `Just some text with no GitHub links`
	repos = ParseAwesomeMarkdown(md)
	if len(repos) != 0 {
		t.Fatalf("expected 0 repos, got %d", len(repos))
	}

	// Non-GitHub link
	md = `- [tool](https://gitlab.com/owner/tool) - Not GitHub`
	repos = ParseAwesomeMarkdown(md)
	if len(repos) != 0 {
		t.Fatalf("expected 0 repos for non-GitHub link, got %d", len(repos))
	}
}

func TestParseAwesomeMarkdownCanonicalizesAndRejectsNonRepositoryPaths(t *testing.T) {
	markdown := strings.Join([]string{
		`- [fragment](https://github.com/owner/tool#readme) - fragment`,
		`- [query](https://github.com/org/scanner?tab=readme-ov-file) - query`,
		`- [title](https://github.com/dev/exploit-kit "Project home") - title`,
		`- [tree](https://github.com/owner/tool/tree/main) - not a repository root`,
		`- [bad owner](https://github.com/owner%2Fevil/tool) - encoded separator`,
	}, "\n")
	repos := ParseAwesomeMarkdown(markdown)
	if len(repos) != 3 {
		t.Fatalf("expected 3 canonical repository links, got %#v", repos)
	}
	want := []string{"owner/tool", "org/scanner", "dev/exploit-kit"}
	for index, repo := range repos {
		if repo.FullName != want[index] {
			t.Errorf("repo %d: got %q, want %q", index, repo.FullName, want[index])
		}
		if repo.HTMLURL != "https://github.com/"+want[index] {
			t.Errorf("repo %d: non-canonical URL %q", index, repo.HTMLURL)
		}
	}
}

func TestReGHLinkRegex(t *testing.T) {
	tests := []struct {
		input    string
		expected int
	}{
		{`[name](https://github.com/owner/repo)`, 1},
		{`[name](https://github.com/owner/repo) - desc`, 1},
		{`[a](https://github.com/a/b) [c](https://github.com/c/d)`, 2},
		{`no links here`, 0},
		{`[name](https://gitlab.com/owner/repo)`, 0},
	}

	for _, tt := range tests {
		matches := ReGHLink.FindAllStringSubmatch(tt.input, -1)
		if len(matches) != tt.expected {
			t.Errorf("input %q: expected %d matches, got %d", tt.input, tt.expected, len(matches))
		}
	}
}

func TestIsLikelyEnglish(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"A pentesting tool for networks", true},
		{"", true},
		{"工具描述在这里", false},
		{"Инструмент для тестирования", false},
		{"Tool with some émojis 🔥", true},
		{"Mixed 中文 and English text here for testing", true}, // >70% ASCII
	}
	for _, tt := range tests {
		got := IsLikelyEnglish(tt.input)
		if got != tt.expected {
			t.Errorf("IsLikelyEnglish(%q) = %v, want %v", tt.input, got, tt.expected)
		}
	}
}

func TestGitHubSearchPrioritizesRecentlyUpdatedRepositories(t *testing.T) {
	searchURL := githubSearchURL("security tools", 10, 2)
	if !strings.Contains(searchURL, "sort=updated&order=desc") {
		t.Fatalf("search does not prioritize recent projects: %s", searchURL)
	}
	if !strings.Contains(searchURL, "page=2") || !strings.Contains(searchURL, "topic%3Asecurity+tools") {
		t.Fatalf("search URL lost query parameters: %s", searchURL)
	}
}
