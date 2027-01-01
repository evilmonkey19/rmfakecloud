#!/usr/bin/env python3
"""Live refreshes: a slow first load, text that cannot be saved when leaving, tags changed elsewhere."""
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
            # The first load of the text answers late, after a live refresh.
            doc, (one,) = await pages_doc(other, prefix, "slow", 1)
            await write(other, doc, one, "old ")
            calls = 0

            async def slow_first(route):
                nonlocal calls
                calls += route.request.method == "GET"
                if route.request.method == "GET" and calls == 1:
                    answer = await route.fetch()
                    await asyncio.sleep(3)
                    await route.fulfill(response=answer)
                else:
                    await route.continue_()

            await page.route(f"**/pages/{one}/text", slow_first)
            await page.goto(f"{base}/doc/{doc}?page=1")
            await page.wait_for_timeout(500)
            await api(other, "POST", "folders", {"name": f"{prefix}-sync", "parentId": ""})
            await editor(page).click()
            await page.keyboard.press("Control+End")
            await page.keyboard.type("hello", delay=30)
            await page.wait_for_timeout(4500)
            text = await read(other, doc, one)
            check("live.first.slow", text == "old hello" and "hello" in await editor(page).inner_text(), repr(text))
            await page.unroute(f"**/pages/{one}/text")

            # Same page changed elsewhere, and the user leaves before the save.
            await page.goto(base + "/")
            await page.evaluate("(to) => { history.pushState({}, '', to); dispatchEvent(new PopStateEvent('popstate')); }", f"/doc/{doc}?page=1")
            await editor(page).click()
            await page.keyboard.press("Control+End")
            typing = asyncio.create_task(page.keyboard.type(" unsaved words", delay=100))
            await page.wait_for_timeout(500)
            await write(other, doc, one, "changed elsewhere")
            await typing
            await page.evaluate("() => { history.pushState({}, '', '/'); dispatchEvent(new PopStateEvent('popstate')); }")
            told = page.get_by_role("alert").filter(has_text="unsaved words")
            check("live.first.leave", await seen(told) is not None, await read(other, doc, one))
            await page.wait_for_timeout(3000)
            check("live.first.leave-stays", await told.count() == 1)

            # Tags changed elsewhere while the dialog is open are not undone.
            tags = [f"{prefix}-{n}" for n in "abc"]
            await api(other, "PUT", f"documents/{doc}/tags", {"tags": tags[:1]})
            helper = await notebook(other, prefix, "helper")
            await api(other, "PUT", f"documents/{helper}/tags", {"tags": tags[2:]})
            await page.goto(base + "/")
            await card(page, f"{prefix}-slow").hover()
            await card(page, f"{prefix}-slow").get_by_role("checkbox").click()
            await page.get_by_role("toolbar", name="Selection actions").get_by_role("button", name="Tag").click()
            dialog = page.get_by_role("dialog")
            await dialog.get_by_role("button", name=tags[2]).click()
            await api(other, "PUT", f"documents/{doc}/tags", {"tags": tags[:2]})
            await page.wait_for_timeout(1500)
            await dialog.get_by_role("button", name="Save").click()
            await page.wait_for_timeout(1500)
            entries = json.loads(await api(other, "GET", "library"))["entries"]
            now = sorted(next(e for e in entries if e["id"] == doc).get("tags") or [])
            check("live.first.tags", now == tags, now)
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
