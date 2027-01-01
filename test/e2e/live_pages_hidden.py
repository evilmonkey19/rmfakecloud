#!/usr/bin/env python3
"""Live tags and search keep the filter, the results and the place while they refresh."""
import asyncio
import sys
import time
import uuid

from lib import browser_page, check, finish


async def api(page, method, path, body=None):
    result = await page.evaluate(
        """async ([method, path, body]) => {
            const answer = await fetch('/ui/api/' + path, {method, body: body && JSON.stringify(body),
                headers: {'Content-Type': 'application/json'}});
            const text = await answer.text();
            return [answer.status, text];
        }""", [method, path, body])
    assert result[0] < 300, f"{method} {path}: {result}"
    return result[1]


async def ids(page, prefix):
    return await page.evaluate(
        """async (prefix) => Object.fromEntries((await (await fetch('/ui/api/library')).json()).entries
            .filter((e) => e.name.startsWith(prefix)).map((e) => [e.name, e.id]))""", prefix)


def card(page, name):
    return page.locator(f'[data-item-id][data-name="{name}"]')


async def seen(locator, state="visible", timeout=3000):
    """Seconds until the locator reaches the state, or None."""
    start = time.perf_counter()
    try:
        await locator.wait_for(state=state, timeout=timeout)
    except Exception:
        return None
    return round(time.perf_counter() - start, 2)


async def remove(page, prefix):
    for doc_id in (await ids(page, prefix)).values():
        await api(page, "DELETE", "documents/" + doc_id)


async def notebook(page, prefix, name):
    await api(page, "POST", "notebooks", {"name": f"{prefix}-{name}", "parentId": ""})
    return (await ids(page, prefix))[f"{prefix}-{name}"]


async def main(base):
    prefix = "LiveQ-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            one, two = [await notebook(other, prefix, name) for name in ("one", "two")]
            await api(other, "PUT", f"documents/{one}/tags", {"tags": [prefix + "a", prefix + "b"]})
            await page.goto(base + "/tags")
            chip = page.locator(f'button[data-tag="{prefix}a"]').first
            await chip.click()
            pressed = await chip.get_attribute("aria-pressed")
            await api(other, "PUT", f"documents/{two}/tags", {"tags": [prefix + "a"]})
            check("live.tags.filter", await seen(page.locator(f'[data-testid=tag-card][data-id="{two}"]')) is not None
                  and await chip.get_attribute("aria-pressed") == pressed)

            await page.goto(base + "/search?q=" + prefix)
            await page.locator(f'[data-name="{prefix}-one"]').first.wait_for()
            await page.wait_for_timeout(1500)
            # The results must never disappear while the page refreshes, and a burst is not a burst of searches.
            await page.evaluate("""(name) => { window.gone = 0; new MutationObserver(() => {
                if (!document.querySelector(`[data-name="${name}"]`)) window.gone++; }).observe(document.body, {subtree: true, childList: true}); }""",
                f"{prefix}-one")
            searches = []
            page.on("request", lambda r: searches.append(r.url) if "/ui/api/search" in r.url else None)
            await other.evaluate("async () => { await Promise.all([...Array(10)].map(() => fetch('/ui/api/sync'))); }")
            await page.wait_for_timeout(3000)
            check("live.search.burst", 1 <= len(searches) <= 3, len(searches))
            check("live.search.steady", await page.evaluate("() => window.gone") == 0)

            searches.clear()
            await page.goto(base + "/search")
            await page.wait_for_timeout(800)
            await api(other, "POST", "folders", {"name": f"{prefix}-three", "parentId": ""})
            await page.wait_for_timeout(1500)
            check("live.search.empty", not searches, searches)
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
