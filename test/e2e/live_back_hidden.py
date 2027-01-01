#!/usr/bin/env python3
"""Back on a page whose last save is still on its way, and a page to add next to one that is gone."""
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
    prefix = "LiveF-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            doc, (one, two) = await pages_doc(other, prefix, "back", 2)
            await open_doc(page, base, doc, 1)

            async def slow_save(route):
                if route.request.method == "PUT":
                    await asyncio.sleep(1.5)
                await route.continue_()

            await page.route(f"**/pages/{one}/text", slow_save)
            await editor(page).click()
            await page.keyboard.type("first words")
            await page.get_by_role("button", name="Next page").click()
            await page.wait_for_timeout(200)
            await page.get_by_role("button", name="Previous page").click()
            await editor(page).click()
            await page.keyboard.press("Control+End")
            await page.keyboard.type(" and more")
            await page.wait_for_timeout(6000)
            text = await read(other, doc, one)
            check("live.back.same-page", text == "first words and more" and await page.get_by_role("alertdialog").count() == 0, repr(text))
            await page.unroute(f"**/pages/{one}/text")

            doc, pages = await pages_doc(other, prefix, "add", 3)
            await open_doc(page, base, doc, 2)
            await page.get_by_role("button", name="Page overview").first.click()
            await page.get_by_test_id("page-card").nth(1).click()
            await page.get_by_test_id("page-overview").get_by_role("button", name="Add page").first.click()
            await page.locator("#add-page-anchor").wait_for()
            await api(other, "POST", f"documents/{doc}/pages/delete", {"pageIds": [pages[1]]})
            await page.wait_for_timeout(1500)
            await page.get_by_role("dialog").get_by_role("button", name="Add page").click()
            await page.wait_for_timeout(2000)
            check("live.back.add", len(await page_ids(other, doc)) == 3, len(await page_ids(other, doc)))
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
