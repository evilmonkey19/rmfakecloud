#!/usr/bin/env python3
"""Open document: conflicts, zoom, last page, trash, renames and no refresh loops."""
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
    prefix = "LiveW-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        requests = []
        page.on("request", lambda r: requests.append(r.method + " " + r.url.split("/ui/api/")[-1]) if "/ui/api/" in r.url else None)
        try:
            doc = await notebook(other, prefix, "doc")
            for _ in range(2):
                await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
            one, two, three = await page_ids(other, doc)
            await write(other, doc, three, "last page")

            # Opening a document sends its own sync; that must not go round and round.
            await open_doc(page, base, doc, 3)
            await page.wait_for_timeout(3000)
            requests.clear()
            await page.wait_for_timeout(4000)
            check("live.viewer.quiet", not requests, requests)

            # A new page before this one: the same page stays in view, at the same zoom.
            await page.keyboard.press("Control+Equal")
            await page.wait_for_timeout(300)
            sheet = page.locator("[data-testid=page-sheet]")
            width = (await sheet.bounding_box())["width"]
            await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank", "beforePageId": one})
            await page.wait_for_timeout(2000)
            check("live.page.stays", "last page" in await editor(page).inner_text() and await number(page) == "4",
                  f"{await number(page)} {await editor(page).inner_text()!r}")
            check("live.zoom", abs((await sheet.bounding_box())["width"] - width) < 1)

            # The last page goes away: the nearest one is shown.
            await api(other, "POST", f"documents/{doc}/pages/delete", {"pageIds": [three]})
            await page.wait_for_timeout(2000)
            check("live.page.nearest", await number(page) == "3" and "last page" not in await editor(page).inner_text(), await number(page))

            # The same page changes elsewhere while there is unsaved text: nothing typed is lost and saving says so.
            await write(other, doc, two, "base")
            await page.wait_for_timeout(1500)
            await editor(page).click()
            await page.keyboard.press("Control+End")
            hold = asyncio.Event()

            async def late(route):
                if route.request.method == "PUT":
                    await hold.wait()
                await route.continue_()

            await page.route(f"**/pages/{two}/text", late)
            await page.keyboard.type(" mine")
            await page.wait_for_timeout(100)
            await write(other, doc, two, "theirs")
            await page.wait_for_timeout(1500)
            kept = await editor(page).inner_text()
            hold.set()
            dialog = page.get_by_role("alertdialog")
            check("live.conflict", kept.strip() == "base mine" and await seen(dialog, timeout=6000) is not None
                  and (await editor(page).inner_text()).strip() == "base mine" and await read(other, doc, two) == "theirs", repr(kept))
            await page.unroute(f"**/pages/{two}/text")

            # The cursor of an idle editor stays where it was when an unrelated sync arrives.
            await open_doc(page, base, doc, 3)
            await editor(page).click()
            await page.keyboard.press("Control+Home")
            await page.keyboard.press("ArrowRight")
            await other.evaluate("() => fetch('/ui/api/sync')")
            await page.wait_for_timeout(1500)
            at = await page.evaluate("() => [getSelection().anchorOffset, document.activeElement.getAttribute('role')]")
            check("live.cursor", at == [1, "textbox"], at)

            await api(other, "POST", f"documents/{doc}/trash")
            await page.wait_for_timeout(2000)
            body = await page.locator("body").inner_text()
            check("live.trashed", "theirs" in body or await page.get_by_role("alert").count() > 0, body[:200])
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
