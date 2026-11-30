# Specialize a feed for your fork

Both feeds use the same Go CLI and Hugo theme. A fork can keep the existing `go.mod` and Go imports under any GitHub owner. Choose the feed you want to customize using its working directory or the `HACKYFEED_CONFIG` environment variable.

| Feed | Working directory | RSS path under your Pages URL |
| --- | --- | --- |
| HackyFeed | Repository root | `feed.xml` |
| LLM Tool Feed | `feeds/llm/` | `llm/feed.xml` |

Each directory contains its own `hackyfeed.toml`, `data/catalog.jsonl`, matching manifest, and `site/`. Each gets its own `hackyfeed.db`. The LLM site loads the shared theme from the root `site/themes/` directory.

## Preview the LLM feed

From the repository root, use Go 1.25.6 and Hugo Extended 0.164.0. These PowerShell commands build from the three checked-in projects, llama.cpp, Ollama, and vLLM. You can preview the site without GitHub or model credentials.

```powershell
go build -o hackyfeed.exe ./cmd/hackyfeed
cd feeds/llm
..\..\hackyfeed.exe catalog-import
..\..\hackyfeed.exe generate
hugo server --source site --config hugo.toml,hackyfeed.generated.toml
```

Open the [local RSS feed](http://localhost:1313/feed.xml) and follow an item to its tool page. For macOS and Linux, build with `go build -o hackyfeed ./cmd/hackyfeed` and run `../../hackyfeed` from `feeds/llm`.

## Customize discovery and summaries

Edit the selected feed's `hackyfeed.toml`. Set `[site]` for its name, description, and canonical URL. For local updates against your published fork, use your own Pages URL including the feed's path. The environment override is `HACKYFEED_BASE_URL`. Both the recovery download and RSS item links use this URL.

In `[fetch]`, set the GitHub topics, minimum stars, and curated lists. The LLM profile searches model serving, evaluation, and retrieval topics and sets `awesome_lists = []`. Set the fallback category in `[categories]`, supply your keywords in `[categories.rules]`, and update the selected site's Curated Sources, About, and Disclaimer pages.

Discovery can publish immediately using the GitHub description or, when empty, the repository name. For model-written summaries, set `[summarize].enabled = true`, choose a prompt and batch limit, and supply `LLM_API_BASE`. Set `LLM_API_KEY` if the endpoint requires it and `LLM_MODEL` for your chosen model. The LLM profile uses descriptions by default. To update locally, run `all` from the selected directory and rebuild Hugo.

## Keep recovery data with its feed

Use `catalog-import` for an offline build from the seed. Use `restore` to verify and merge the published catalog and local seed. A restored entry with `summary_pending: true` already has display text and can receive a model summary later. Enrichment keeps the original discovery date and item link.

For a new subject, give it a fresh database and export the seed and matching manifest with `catalog-export`. A fresh empty database exports a valid zero-record seed. Commit both files together. Each deployed site also serves `catalog.jsonl` and `catalog.manifest.json` alongside its RSS feed.

## Publish both feeds

In your fork, enable Actions and select **Settings → Pages → Build and deployment → GitHub Actions**. Push to `main` to publish the recovered catalogs. To look for new repositories immediately, select **Actions → Update & Deploy → Run workflow**. The daily schedule runs the same update. Use **Enable workflow** on that page if GitHub has paused it for inactivity.

Actions obtains the fork's Pages URL at build time and publishes both feeds in one deployment. For example, if Pages reports `https://example.github.io/catalog/`, the subscriptions are `https://example.github.io/catalog/feed.xml` and `https://example.github.io/catalog/llm/feed.xml`. Before uploading the sites, the workflow checks each feed's item count, unique GUIDs, tool pages, and recovery digest. A fetch or enrichment failure appears in the run summary after available entries publish.
