async function loadLatestLLMTools() {
  const list = document.getElementById('llm-latest');
  const feedURL = document.getElementById('llm-rss').href;
  const toolsURL = new URL('tools/', feedURL);
  const response = await fetch(feedURL);
  if (!response.ok) return;

  const xml = new DOMParser().parseFromString(await response.text(), 'application/xml');
  for (const item of xml.querySelectorAll('rss > channel > item')) {
    const title = item.querySelector('title')?.textContent.trim();
    const link = item.querySelector('link')?.textContent.trim();
    if (!title || !link || !link.startsWith(toolsURL.href)) continue;
    const url = new URL(link);
    if (url.origin !== toolsURL.origin || !url.pathname.startsWith(toolsURL.pathname)) continue;

    const anchor = document.createElement('a');
    anchor.href = url.href;
    anchor.textContent = title;
    const row = document.createElement('li');
    row.append(anchor);
    list.append(row);
    if (list.childElementCount === 3) break;
  }
  list.hidden = list.childElementCount === 0;
}

// The catalog and subscription links also work when the preview is unavailable.
loadLatestLLMTools().catch(() => {});
