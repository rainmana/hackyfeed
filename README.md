# HackyFeed

[![CI](https://github.com/rainmana/hackyfeed/actions/workflows/ci.yml/badge.svg)](https://github.com/rainmana/hackyfeed/actions/workflows/ci.yml)
[![Update & Deploy](https://github.com/rainmana/hackyfeed/actions/workflows/pages.yml/badge.svg)](https://github.com/rainmana/hackyfeed/actions/workflows/pages.yml)
[RSS feed](https://rainmana.github.io/hackyfeed/feed.xml)

This repository builds two GitHub repository catalogs. HackyFeed covers cybersecurity tools. The LLM Tool Feed tracks model serving, evaluation, and retrieval. Each has its own SQLite database, recovery catalog, website, and RSS feed. Both use the same Go CLI and Hugo theme.

## Try the LLM feed

Install Go 1.25.6 (see `go.mod`) and Hugo Extended 0.164.0. From a fresh checkout, run these commands in PowerShell. The starter catalog contains llama.cpp, Ollama, and vLLM. Previewing it needs no API credentials.

```powershell
go build -o hackyfeed.exe ./cmd/hackyfeed
cd feeds/llm
..\..\hackyfeed.exe catalog-import
..\..\hackyfeed.exe generate
hugo server --source site --config hugo.toml,hackyfeed.generated.toml
```

Open [the local LLM feed](http://localhost:1313/feed.xml). To discover more projects, stop the preview with Ctrl+C, run `..\..\hackyfeed.exe all` in the same directory, then restart Hugo. On macOS or Linux, build with `go build -o hackyfeed ./cmd/hackyfeed` and run `../../hackyfeed` from `feeds/llm`.

To work with HackyFeed, run the same CLI commands from the repository root. Use `catalog-import` for an offline build from its 1,070-entry seed. Use `restore` to merge the latest published history before making a local update. The checked-in HackyFeed configuration points at the original deployment. Set `site.base_url` or `HACKYFEED_BASE_URL` to your own published URL when running a fork locally.

## From discovery to RSS

1. `fetch` searches configured GitHub topics and curated lists. It upserts repository identities in SQLite and preserves their first discovery dates across repeat runs. Topic searches sample up to 300 recently updated matches per topic. The current filter also skips archived repositories and descriptions that fail its mostly-ASCII heuristic.
2. `generate` renders **every discovery**. Entries awaiting enrichment use the repository description, or the repository name when the description is empty. HTML and RSS can update immediately after a fetch.
3. `summarize` optionally replaces the description with a bounded model-written summary. The batch limit caps the number of repositories attempted per run. Failed rows stay in the queue. The LLM Tool Feed uses GitHub descriptions by default.
4. Hugo builds the homepage and `feed.xml`. RSS includes the 50 most recently discovered tools, full UTC publication dates, stable absolute item links, and plain-text descriptions. Re-fetching or enriching an existing project preserves its discovery date.

Upstream READMEs are transient summarizer input. Public pages contain bounded, quoted metadata. The generator stages the tool collection before replacing it, and the theme renders untrusted text with raw HTML disabled.

| Command | Purpose |
| --- | --- |
| `fetch`, `summarize`, `generate` | Run an individual stage. |
| `all` | Fetch, summarize, then generate source pages and recovery files. Reports upstream failures after writing available results. Run Hugo to build or serve the site. |
| `restore` | Verify and merge the published catalog, then fill gaps from the seed. Use `--allow-empty` for a new feed. |
| `doctor` | Check SQLite integrity and report total, summarized, and pending counts. Pending entries can already appear in RSS. |
| `catalog-import [path]`, `catalog-export [path]` | Import or export public catalog JSONL. Export also writes its manifest. |
| `reset`, `purge-readmes` | Clear summaries for regeneration, or remove legacy README bodies from SQLite. |

## Configuration and recovery

The CLI reads `hackyfeed.toml` in its working directory. You can also select `feeds/llm/hackyfeed.toml` with `HACKYFEED_CONFIG` from the repository root. Database, seed, and site defaults follow the selected config file. The LLM profile uses the theme under the root `site/themes/`. The [template guide](docs/template-guide.md) describes how to specialize a feed.

| Variable | Use |
| --- | --- |
| `GITHUB_TOKEN` | Optional GitHub token for higher search limits. |
| `LLM_API_BASE`, `LLM_API_KEY`, `LLM_MODEL` | Optional enrichment endpoint, endpoint-specific key, and model (default `gpt-4o-mini`). Set the base explicitly, including for a local service such as `http://localhost:4000/v1`. |
| `HACKYFEED_CONFIG` | Configuration file, default `hackyfeed.toml`. |
| `HACKYFEED_BASE_URL` | Override the canonical and published-recovery URL, including the feed's path. |
| `HACKYFEED_DB`, `HACKYFEED_SITE`, `HACKYFEED_CATALOG` | Override the selected config's default `hackyfeed.db`, `site/`, or `data/catalog.jsonl`. Explicit relative paths resolve from the working directory. |

Each generated site includes a recovery catalog and a manifest with the record count and SHA-256 digest. New JSONL records with `summary_pending: true` carry fallback display text and stay eligible for enrichment after a restore. Existing version 1 seeds remain readable. Git stores checked-in JSONL with LF line endings so a Windows checkout gets the same digest.

## Publishing a fork

1. In **Settings → Pages → Build and deployment**, select **GitHub Actions**. Enable workflows in the fork. If the schedule shows as inactive, open **Actions → Update & Deploy → Enable workflow**.
2. A push to `main` builds from the recovered catalogs. A manual **Run workflow** or the daily schedule also discovers repositories. Actions uses the repository's actual Pages URL, including a custom domain or project path.
3. Subscribe to `feed.xml` for HackyFeed and `llm/feed.xml` for LLM tools, under that Pages URL. Each feed publishes its own catalog and manifest at the same level as its RSS file.

The built-in GitHub token is sufficient for ordinary discovery. `GH_PAT` is an optional repository secret. Set `LLM_API_BASE`, `LLM_API_KEY` (if needed), and the optional `LLM_MODEL` variable to enable configured AI enrichment. The default HackyFeed batch is 25 attempts. Actions caps each enrichment stage at 15 minutes.

A failed upstream stage can still publish recovered entries and new discoveries. The run reports the failed stage after deploy. Restore, generation, or artifact verification failures stop deployment. CI builds both feeds at a sample fork URL and verifies the recovery digest, RSS count, GUIDs, and rendered item destinations.

## Changelog

### 2026-08-02 — Recovery, security, and reliability overhaul

This release repairs the original end-to-end pipeline and replaces the fragile generated-state model that caused repeated GitHub Pages failures.

#### Safe content generation

- Removed third-party README bodies from the persistent repository model, public catalog, generated pages, and RSS output.
- Restricted published content to bounded repository metadata and bounded AI summaries.
- Kept Hugo's unsafe raw HTML renderer disabled instead of weakening minification to accommodate hostile upstream content.
- Encoded generated front matter defensively so arbitrary repository text cannot alter page structure or trigger local security scanners.
- Changed tool generation to stage a complete replacement before swapping it into place, preventing partial sites after an interrupted run.
- Added stable SHA-256-based source filenames and deterministic URL-slug collision handling while preserving existing non-conflicting URLs.
- Added full RFC 3339 UTC timestamps and token-aware category matching.
- Moved generated branding and canonical URL settings behind the required `[site]` configuration.

#### Durable catalog and recovery

- Added deterministic JSONL catalog import and export with transactional merging.
- Added a versioned manifest containing the record count and SHA-256 digest; corrupt or mismatched published catalogs now fail closed.
- Added atomic catalog replacement with Windows-safe backup and rollback behavior.
- Recovered 74 entries that existed only on the last successful live deployment.
- Checked in a recovery seed containing 1,070 summarized repositories so a clean runner can reproduce the complete site without an old Actions cache.
- Preserved newer local state during catalog merges and normalized repository identities case-insensitively.
- Added explicit legacy README purging without making ordinary database opening destructive.

#### Discovery and summarization

- Changed GitHub discovery ordering to surface recently updated qualifying repositories instead of repeatedly scanning only the most-starred results.
- Canonicalized awesome-list GitHub URLs, bounded response sizes, and made empty or unusable source responses fail visibly.
- Aggregated source failures while allowing useful sources to complete.
- Prevented lower-quality awesome-list metadata from overwriting richer GitHub API metadata.
- Distinguished definitive README absence from transient GitHub failures so temporary outages remain retryable.
- Added bounded, rune-safe README and LLM response handling.
- Added request, response, malformed endpoint, protocol, and persistence error handling throughout the summarizer.
- Added a service-failure circuit breaker that preserves completed work without allowing a few repository-specific failures to starve the remaining queue.

#### RSS and Hugo site

- Replaced the broken default RSS output with a custom feed containing only the newest 50 tool entries.
- Added stable absolute permalinks and GUIDs, complete publication dates, categories, and safe plain-text descriptions.
- Excluded static pages, raw README content, scripts, and relative links from the feed.
- Advertised the feed from every rendered page.
- Filtered the home page and taxonomies to use the explicit generated tool model.
- Renamed the awesome-list-facing site section to the domain-neutral **Curated Sources** for reuse by other catalogs.

#### CLI, configuration, and automation

- Added `restore`, `doctor`, `catalog-import`, `catalog-export`, and `purge-readmes` commands.
- Made configuration files required, rejected unknown TOML keys, and added semantic validation for URLs, limits, categories, and summarization settings.
- Made explicit category-rule tables replace defaults, which prevents domain templates from accidentally inheriting cybersecurity matches.
- Added a dedicated CI workflow for tests, vetting, catalog restoration, generation, and a production Hugo build.
- Rebuilt the Pages workflow so pushes safely republish known state while scheduled and manual runs perform discovery and summarization.
- Replaced the inactivity-disabled workflow identity, reactivated its schedule, and added `main` pushes as a deterministic republish path.
- Pinned Hugo and every reusable GitHub Action to explicit versions or full commit SHAs.
- Replaced secret-shaped example credentials with inert placeholders that do not trigger push-protection scanners.
- Made the SQLite cache resumable but non-authoritative, with public and checked-in catalogs as durable state.
- Added Pages artifact checks and preserved the database cache even when a later deployment step fails.

#### Testing, analysis, and reuse

- Added coverage for configuration, catalog integrity, network failures, retry behavior, queue progress, hostile metadata, atomic generation, slug collisions, and recovery orchestration.
- Added a real Hugo integration test that builds hostile sample content with minification and validates the resulting RSS feed.
- Verified every recovered route and the complete 1,070-page production build.
- Indexed and queried the final Go codebase with Joern to confirm that fetched README content has no dataflow path into generated page writes.
- Added a detailed [recovery journal](docs/recovery-journal.md) for the future article and a [template extraction guide](docs/template-guide.md) for building feeds in other domains.

## Validation

From the repository root, run the Go suite with Hugo on your path. On PowerShell use the following commands.

```powershell
$env:HUGO_BIN = "hugo"
go test ./...
go vet ./...
```

On macOS or Linux, use `HUGO_BIN=hugo go test ./...` and `go vet ./...`. The tests cover repeat discovery, unavailable enrichment, catalog recovery and RSS under a fork URL. CI also builds both sites from their checked-in seeds and validates the finished artifacts.

## Project structure

```text
cmd/hackyfeed/       CLI and recovery orchestration
internal/config/     TOML configuration
internal/db/         SQLite and public catalog import/export
internal/fetch/      GitHub topics and awesome-list discovery
internal/summarize/  README-to-summary pipeline
internal/generate/   Safe Hugo page generation and RSS integration tests
data/                Checked-in recovery seed
site/                Hugo site and custom RSS template
feeds/llm/           LLM Tool Feed configuration, seed, and site
docs/                Recovery journal and template notes
.github/workflows/   CI and Pages deployment
```

## Disclaimer

HackyFeed is an automated aggregator; inclusion is not endorsement. Use listed tools only with authorization and in accordance with applicable law. See the [full disclaimer](https://rainmana.github.io/hackyfeed/pages/disclaimer/).

## License

MIT
