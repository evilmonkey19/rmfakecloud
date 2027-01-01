#!/usr/bin/env python3
"""Live library: lost connection, bursts, quiet times, open dialogs, scroll and sort."""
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
    prefix = "LiveH-" + uuid.uuid4().hex[:6]
    async with browser_page(base, viewport={"width": 1000, "height": 420}) as page, browser_page(base) as other:
        requests = []
        page.on("request", lambda r: requests.append(r.url.split("/ui/api/")[-1]) if "/ui/api/" in r.url else None)
        try:
            for n in range(12):
                await api(other, "POST", "folders", {"name": f"{prefix}-{n:02}", "parentId": ""})
            await page.goto(base + "/")
            await card(page, f"{prefix}-11").wait_for()
            await page.wait_for_timeout(1000)
            check("live.one-connection", requests.count("events") == 1, requests)

            requests.clear()
            await page.wait_for_timeout(5000)
            # The screen share and PIN checks are older than this piece.
            own = [r for r in requests if not r.startswith(("screenshare/", "passcode/"))]
            check("live.quiet", not own, own)

            scroll = """() => { const all = [document.scrollingElement, ...document.querySelectorAll('*')];
                const el = all.find((e) => e.scrollHeight > e.clientHeight + 100 && /auto|scroll/.test(getComputedStyle(e).overflowY)) || all[0];
                window.scroller = el; el.scrollTop = 120; return el.scrollTop; }"""
            top = await page.evaluate(scroll)
            await page.get_by_role("button", name="Folder", exact=True).click()
            dialog = page.get_by_role("dialog")
            await dialog.get_by_label("Folder name").fill("half typed")
            requests.clear()
            await other.evaluate("async () => { await Promise.all([...Array(10)].map(() => fetch('/ui/api/sync'))); }")
            await api(other, "POST", "folders", {"name": f"{prefix}-new", "parentId": ""})
            check("live.dialog", await seen(card(page, f"{prefix}-new"), "attached") is not None
                  and await dialog.get_by_label("Folder name").input_value() == "half typed")
            await page.wait_for_timeout(2500)
            check("live.burst", 1 <= requests.count("library") <= 3, requests)
            now = await page.evaluate("() => window.scroller.scrollTop")
            check("live.scroll", top > 0 and abs(now - top) < 2, f"{top} {now}")
            await page.keyboard.press("Escape")

            # The connection is lost, something changes, and it comes back.
            await page.route("**/ui/api/events", lambda route: route.abort())
            await page.goto(base + "/")
            await card(page, f"{prefix}-new").wait_for()
            await page.wait_for_timeout(1000)
            await api(other, "POST", "folders", {"name": f"{prefix}-missed", "parentId": ""})
            await page.wait_for_timeout(1500)
            lost = await card(page, f"{prefix}-missed").count()
            await page.unroute("**/ui/api/events")
            took = await seen(card(page, f"{prefix}-missed"), "attached", 15000)
            check("live.reconnect", lost == 0 and took is not None, f"{lost} {took} {requests[-12:]}")

            # While the server restarts, the proxy in front of it answers 502.
            await page.route("**/ui/api/events", lambda route: route.fulfill(status=502, body="bad gateway"))
            await page.goto(base + "/")
            await card(page, f"{prefix}-new").wait_for()
            await page.wait_for_timeout(1000)
            await api(other, "POST", "folders", {"name": f"{prefix}-restart", "parentId": ""})
            await page.wait_for_timeout(1000)
            tries = requests.count("events")
            await page.unroute("**/ui/api/events")
            took = await seen(card(page, f"{prefix}-restart"), "attached", 15000)
            check("live.after-502", took is not None and tries < 12, f"{took} {tries}")

            requests.clear()
            await page.locator('[aria-haspopup="menu"][aria-label*="ccount"]').first.click()
            await page.get_by_role("menuitem", name="Log out").click()
            await page.wait_for_url(lambda url: "login" in url)
            await page.wait_for_timeout(4000)
            check("live.logged-out", requests.count("events") == 0, requests)
        finally:
            await remove(other, prefix)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
