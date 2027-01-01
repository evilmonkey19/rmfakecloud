#!/usr/bin/env python3
"""Live refreshes: PDFs without a page list, the cursor below new text, trashed documents, a page removed while typing."""
import asyncio
import base64
import io
import json
import sys
import time
import uuid
import zipfile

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


async def pages_doc(other, prefix, name, count):
    doc = await notebook(other, prefix, name)
    for _ in range(count - 1):
        await api(other, "POST", f"documents/{doc}/pages", {"mode": "blank"})
    return doc, await page_ids(other, doc)


async def main(base):
    prefix = "LiveK-" + uuid.uuid4().hex[:6]
    async with browser_page(base) as page, browser_page(base) as other:
        try:
            pdf = fitz.open()
            for n in range(3):
                pdf.new_page(width=445, height=594).insert_text((60, 80), f"Page {n + 1}")
            doc = str(uuid.uuid4())
            out = io.BytesIO()
            with zipfile.ZipFile(out, "w") as z:
                z.writestr(doc + ".metadata", json.dumps({"visibleName": prefix + "-pdf", "type": "DocumentType", "parent": "", "lastModified": "1700000000000"}))
                z.writestr(doc + ".content", json.dumps({"fileType": "pdf", "pages": [], "pageCount": 0}))
                z.writestr(doc + ".pdf", pdf.tobytes())
            status = await other.evaluate("""async ([name, b64]) => {
                const form = new FormData(); form.append('parent', 'root');
                form.append('file', new File([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], name, {type: 'application/zip'}));
                return (await fetch('/ui/api/documents/upload', {method: 'POST', body: form})).status; }""",
                [prefix + "-pdf.rmdoc", base64.b64encode(out.getvalue()).decode()])
            assert status == 200, status
            doc = (await ids(other, prefix))[prefix + "-pdf"]
            await page.goto(f"{base}/doc/{doc}?page=1")
            await page.locator("[data-testid=pdf-page] canvas").first.wait_for()
            pager = page.get_by_test_id("pager")
            await page.wait_for_timeout(1500)
            print("pager", repr(await pager.inner_text()))
            await page.get_by_role("button", name="Next page").click()
            await page.wait_for_timeout(1000)
            await other.evaluate("() => fetch('/ui/api/sync')")
            await page.wait_for_timeout(2000)
            check("live.keep.pdf", await number(page) == "2" and await pager.count() == 1 and "3" in await pager.inner_text(), await number(page))

            # Two paragraphs, the cursor in the second; another device adds one above.
            doc, (one,) = await pages_doc(other, prefix, "cursor", 1)
            path = f"documents/{doc}/pages/{one}/text"

            async def paragraphs(*texts):
                now = json.loads(await api(other, "GET", path))
                await api(other, "PUT", path, {"expectedHash": now["hash"], "paragraphs": [{"style": 1, "runs": [{"text": t}]} for t in texts]})

            await paragraphs("aaaa", "bbbb")
            await open_doc(page, base, doc, 1)
            await editor(page).locator('[data-para="1"]').click()
            await page.keyboard.press("End")
            await paragraphs("new", "aaaa", "bbbb")
            await seen(editor(page).get_by_text("new"))
            await page.keyboard.type("!")
            await page.wait_for_timeout(1500)
            body = json.loads(await api(other, "GET", path))
            texts = ["".join(r["text"] for r in p["runs"]) for p in body["paragraphs"]]
            check("live.keep.cursor", texts == ["new", "aaaa", "bbbb!"], texts)

            # Opening a trashed document gives the same answer before and after its own sync.
            await api(other, "POST", f"documents/{doc}/trash")
            await page.goto(f"{base}/doc/{doc}?page=1")
            await page.wait_for_timeout(700)
            early = await page.get_by_role("alert").count()
            await page.wait_for_timeout(3000)
            late = await page.get_by_role("alert").count()
            check("live.keep.trash-url", early == late, f"{early} {late}")

            # The page itself is removed while typing: the text cannot be saved, and the user is told.
            doc, (one, two) = await pages_doc(other, prefix, "gone", 2)
            await open_doc(page, base, doc, 1)
            await editor(page).click()
            typing = asyncio.create_task(page.keyboard.type("lost words here", delay=120))
            await page.wait_for_timeout(700)
            await api(other, "POST", f"documents/{doc}/pages/delete", {"pageIds": [one]})
            told = 0
            while not typing.done():
                told = max(told, await page.locator('[role=alert], [role=alertdialog]').count())
                await page.wait_for_timeout(100)
            await page.wait_for_timeout(1000)
            told = max(told, await page.locator('[role=alert], [role=alertdialog]').count())
            kept = await editor(page).inner_text() if await editor(page).count() else ""
            check("live.keep.page-removed", told > 0, f"{kept!r} {told}")
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
