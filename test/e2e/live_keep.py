#!/usr/bin/env python3
"""Live refreshes keep unsaved text, the scroll and the place in the open document."""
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
            # Typing without a pause while another device moves the document to the trash.
            doc, (one,) = await pages_doc(other, prefix, "typed", 1)
            await open_doc(page, base, doc, 1)
            await editor(page).click()
            typing = asyncio.create_task(page.keyboard.type("abcdefghijklmnopqrstuvwxyz", delay=120))
            await page.wait_for_timeout(1500)
            await api(other, "POST", f"documents/{doc}/trash")
            await typing
            await page.wait_for_timeout(2000)
            text = await read(other, doc, one)
            check("live.keep.trashed", text.startswith("abcdefghij"), repr(text))

            # The picture of the page fails to load while typing.
            doc, (one, two) = await pages_doc(other, prefix, "picture", 2)
            await write(other, doc, one, "start")
            await open_doc(page, base, doc, 1)
            await editor(page).click()
            await page.keyboard.press("Control+End")
            picture = lambda url: f"/pages/{one}" in url and "/text" not in url
            await page.route(picture, lambda route: route.fulfill(status=500, body="no"))
            await page.keyboard.type(" first")
            await page.wait_for_timeout(700)
            await page.keyboard.type(" second words", delay=120)
            await page.wait_for_timeout(2000)
            text = await read(other, doc, one)
            check("live.keep.picture", text == "start first second words" and await editor(page).count() == 1, repr(text))
            await page.unroute(picture)

            # A page is added before this one: same page, same scroll.
            await open_doc(page, base, doc, 2)
            scroller = page.get_by_test_id("viewer-scroller")
            top = await scroller.evaluate("(s) => { s.scrollTop = 150; return s.scrollTop; }")
            await page.wait_for_timeout(300)
            await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank", "beforePageId": one})
            await page.wait_for_timeout(2000)
            now = await scroller.evaluate("(s) => s.scrollTop")
            check("live.keep.scroll", await number(page) == "3" and top > 50 and abs(now - top) < 2, f"{await number(page)} {top} {now}")

            # Pages 1 to 3 of 6 are removed while page 3 is open: the nearest one left was page 4.
            doc, pages = await pages_doc(other, prefix, "many", 6)
            await write(other, doc, pages[3], "fourth page")
            await open_doc(page, base, doc, 3)
            await api(other, "POST", f"documents/{doc}/pages/delete", {"pageIds": pages[:3]})
            check("live.keep.nearest", await seen(editor(page).get_by_text("fourth page")) is not None and await number(page) == "1",
                  await number(page))
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
