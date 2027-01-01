#!/usr/bin/env python3
"""The open document shows what another device changes, and typed text is never lost."""
import asyncio
import json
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


async def page_ids(page, doc):
    return [p["id"] for p in json.loads(await api(page, "GET", f"documents/{doc}/pages"))["pages"]]


async def write(page, doc, page_id, text):
    """Another device saves the text of a page."""
    path = f"documents/{doc}/pages/{page_id}/text"
    now = json.loads(await api(page, "GET", path))
    await api(page, "PUT", path, {"expectedHash": now["hash"], "paragraphs": [{"style": 1, "runs": [{"text": text}]}]})


async def read(page, doc, page_id):
    body = json.loads(await api(page, "GET", f"documents/{doc}/pages/{page_id}/text"))
    return "".join(r.get("text", "") for p in body["paragraphs"] for r in p["runs"])


def editor(page):
    return page.locator('[data-testid=text-editor] [role=textbox]')


async def open_doc(page, base, doc, number):
    await page.goto(f"{base}/doc/{doc}?page={number}")
    await editor(page).wait_for()
    await page.wait_for_timeout(300)


def number(page):
    return page.evaluate("() => new URLSearchParams(location.search).get('page')")


async def main(base):
    prefix = "LiveV-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            doc = await notebook(other, prefix, "doc")
            for _ in range(2):
                await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
            one, two, three = await page_ids(other, doc)
            await write(other, doc, two, "old words")
            await open_doc(page, base, doc, 2)
            await page.evaluate("() => { window.sameDocument = true; }")

            await write(other, doc, two, "new words")
            check("live.page.changed", await seen(editor(page).get_by_text("new words")) is not None)

            # Another page changes while this one is being written: text and cursor stay.
            await editor(page).click()
            await page.keyboard.press("Control+End")
            await page.keyboard.type(" typed here")
            await write(other, doc, one, "somewhere else")
            await page.wait_for_timeout(1500)
            await page.keyboard.type(" and here")
            await page.wait_for_timeout(1500)
            text = await editor(page).inner_text()
            check("live.typing", text.strip() == "new words typed here and here"
                  and await read(other, doc, two) == "new words typed here and here", repr(text))

            await api(other, "POST", f"documents/{doc}/pages/delete", {"pageIds": [two]})
            pager = page.locator("[data-testid=pager]")
            check("live.page.removed", await seen(pager.get_by_text("3"), "detached") is not None
                  and await number(page) == "2" and len(await page_ids(other, doc)) == 2, await pager.inner_text())
            check("live.viewer.no-reload", await page.evaluate("() => window.sameDocument === true"))

            await api(other, "DELETE", "documents/" + doc)
            gone = page.get_by_role("alert")
            check("live.document.removed", await seen(gone) is not None and await gone.get_by_role("link").count() > 0)
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
