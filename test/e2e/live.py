#!/usr/bin/env python3
"""The library shows what another device changes, without reloading and without losing the user's place."""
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


async def main(base):
    prefix = "Live-" + uuid.uuid4().hex[:6]
    first, second, third = (f"{prefix}-{n}" for n in ("first", "second", "third"))
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            for name in (first, second):
                await api(other, "POST", "folders", {"name": name, "parentId": ""})
            await page.goto(base + "/")
            await card(page, second).wait_for()
            await page.evaluate("() => { window.sameDocument = true; }")
            for name in (first, second):
                await card(page, name).hover()
                await card(page, name).get_by_role("checkbox").click()
            bar = page.get_by_role("toolbar", name="Selection actions")
            before = await bar.inner_text()

            await api(other, "POST", "folders", {"name": third, "parentId": ""})
            took = await seen(card(page, third))
            check("live.added", took is not None, f"{took} s")
            check("live.selection", await bar.inner_text() == before, await page.locator("body").inner_text())

            await api(other, "DELETE", "documents/" + (await ids(other, first))[first])
            check("live.removed", await seen(card(page, first), "detached") is not None)
            await page.wait_for_timeout(200)
            after = await bar.inner_text()
            check("live.deselected", "2" in before and "1" in after and "2" not in after, f"{before!r} {after!r}")
            check("live.no-reload", await page.evaluate("() => window.sameDocument === true"))
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
