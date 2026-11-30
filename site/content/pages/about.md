---
title: "About"
layout: "single"
---

## About HackyFeed

HackyFeed is an open-source catalog of cybersecurity tools on GitHub, inspired by KitPloit. Browse the [latest discoveries]({{< relref "/" >}}) or subscribe to the [RSS feed]({{< relref path="/" outputFormat="rss" >}}). The feed lists the 50 most recent discoveries. An item's date tells you when the catalog first saw the repository.

### How a repository gets listed

A scheduled or manual update searches GitHub topics and the configured [curated sources]({{< relref "/awesome" >}}). Each new entry links to the upstream repository and shows its GitHub description. If the project has no description, the entry uses its name. When model enrichment is enabled, a later update can replace that text with a short summary based on the project's README. The entry keeps its original link and discovery date.

### Other feeds

The [LLM Tool Feed](../../llm/) tracks model serving, evaluation, and retrieval. It uses the same software and has its own [RSS subscription](../../llm/feed.xml).

The source code, setup instructions, and issue tracker are available in the [HackyFeed project on GitHub](https://github.com/rainmana/hackyfeed). HackyFeed uses the MIT License.
