#!/usr/bin/env python3
"""Live refreshes leave open dialogs alone, and trashed items leave the selection."""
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


async def pages_doc(other, prefix, name, count):
    doc = await notebook(other, prefix, name)
    for _ in range(count - 1):
        await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
    return doc, await page_ids(other, doc)


async def main(base):
    prefix = "LiveK-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            a, b = [await notebook(other, prefix, n) for n in ("a", "b")]
            await page.goto(base + "/")
            for name in ("a", "b"):
                await card(page, f"{prefix}-{name}").hover()
                await card(page, f"{prefix}-{name}").get_by_role("checkbox").click()
            bar = page.get_by_role("toolbar", name="Selection actions")
            await api(other, "POST", f"documents/{b}/trash")
            await seen(card(page, f"{prefix}-b"), "detached")
            await page.wait_for_timeout(300)
            check("live.dialogs.trashed", "1 selected" in await bar.inner_text(), await bar.inner_text())

            async def keeps(name, field, text):
                await field.fill(text)
                await api(other, "POST", "folders", {"name": f"{prefix}-{name}", "parentId": ""})
                await page.wait_for_timeout(1500)
                check("live.dialogs." + name, await field.input_value() == text, await field.input_value())
                await page.keyboard.press("Escape")

            await api(other, "DELETE", "documents/" + b)
            await page.goto(base + "/")
            await card(page, f"{prefix}-a").hover()
            await card(page, f"{prefix}-a").get_by_role("checkbox").click()
            await bar.get_by_role("button", name="Rename").click()
            await keeps("rename", page.get_by_role("dialog").get_by_role("textbox").first, "half typed name")

            doc, _ = await pages_doc(other, prefix, "pages", 2)
            await open_doc(page, base, doc, 1)
            await page.get_by_role("button", name="Page overview").first.click()
            await page.get_by_test_id("page-card").first.click()
            await page.get_by_test_id("page-overview").get_by_role("button", name="Tag").first.click()
            await keeps("page-tag", page.get_by_role("dialog").get_by_role("textbox").first, "half typed")
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
