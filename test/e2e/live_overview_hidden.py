#!/usr/bin/env python3
"""Page overview during live refreshes, and PDFs that are not loaded again for nothing."""
import asyncio
import base64
import json
import sys
import time
import uuid

import fitz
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
    prefix = "LiveO-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            doc = await notebook(other, prefix, "doc")
            await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
            await open_doc(page, base, doc, 1)
            await page.get_by_role("button", name="Page overview").first.click()
            cards = page.get_by_test_id("page-card")
            await cards.nth(1).wait_for()

            # The overview's own reload is slow; the live refresh shows the new page first.
            # What the user selects from then on must stay selected.
            calls = 0

            async def slow_first(route):
                nonlocal calls
                calls += 1
                if calls == 1:
                    await asyncio.sleep(2.5)
                await route.continue_()

            await cards.nth(0).click()
            await page.route(f"**/ui/api/documents/{doc}/pages", slow_first)
            await page.get_by_role("button", name="Duplicate", exact=True).click()
            await cards.nth(2).wait_for(timeout=8000)
            await cards.nth(2).click(timeout=8000)
            await page.wait_for_timeout(3500)
            checked = [await cards.nth(n).get_attribute("aria-checked") == "true" for n in range(await cards.count())]
            check("live.overview.selection", checked[2], checked)
            await page.unroute(f"**/ui/api/documents/{doc}/pages")

            pdf = fitz.open()
            for n in range(3):
                pdf.new_page(width=445, height=594).insert_text((60, 80), f"Page {n + 1}")
            status = await other.evaluate("""async ([name, b64]) => {
                const form = new FormData(); form.append('parent', 'root');
                form.append('file', new File([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], name, {type: 'application/pdf'}));
                return (await fetch('/ui/api/documents/upload', {method: 'POST', body: form})).status; }""",
                [prefix + "-pdf.pdf", base64.b64encode(pdf.tobytes()).decode()])
            assert status == 200, status
            found = await ids(other, prefix)
            doc = next(found[name] for name in found if "-pdf" in name)
            await page.goto(f"{base}/doc/{doc}?page=2")
            await page.locator("[data-testid=pdf-page] canvas").first.wait_for()
            await page.wait_for_timeout(2500)
            loads = []
            page.on("request", lambda r: loads.append(r.url) if "/payload" in r.url else None)
            await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
            await page.wait_for_timeout(3000)
            pager = await page.locator("[data-testid=pager]").inner_text()
            check("live.pdf.kept", not loads and "4" in pager, f"{loads} {pager!r}")
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
