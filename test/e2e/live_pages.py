#!/usr/bin/env python3
"""Tags, trash and search show what another device changes, without reloading."""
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
    prefix = "LiveP-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            doc = await notebook(other, prefix, "one")
            await page.goto(base + "/search?q=" + prefix)
            await page.locator(f'[data-name="{prefix}-one"]').first.wait_for()
            await page.evaluate("() => { window.sameDocument = true; }")
            await api(other, "POST", "folders", {"name": f"{prefix}-two", "parentId": ""})
            took = await seen(page.locator(f'[data-testid=search-page] [data-name="{prefix}-two"]'))
            check("live.search", took is not None, f"{took} s")
            check("live.search.no-reload", await page.evaluate("() => window.sameDocument === true"))

            await page.goto(base + "/tags")
            await page.get_by_role("heading", level=1).wait_for()
            await page.wait_for_timeout(500)
            await api(other, "PUT", f"documents/{doc}/tags", {"tags": [prefix]})
            check("live.tags", await seen(page.locator(f'[data-testid=tag-card][data-id="{doc}"]')) is not None)

            await page.goto(base + "/trash")
            await page.get_by_role("heading", level=1, name="Trash").wait_for()
            await page.wait_for_timeout(500)
            await api(other, "POST", f"documents/{doc}/trash")
            check("live.trash", await seen(page.locator(f'[data-id="{doc}"]').first) is not None)
            await api(other, "POST", f"documents/{doc}/restore")
            check("live.restored", await seen(page.locator(f'[data-id="{doc}"]').first, "detached") is not None)
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
