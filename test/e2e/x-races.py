#!/usr/bin/env python3
"""Regression checks for library reload/selection races under slow responses."""
import asyncio
import os
import sys
import uuid

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")


async def wait_for(page, predicate, timeout=10.0):
    deadline = asyncio.get_running_loop().time() + timeout
    while True:
        value = await predicate()
        if value:
            return value
        if asyncio.get_running_loop().time() >= deadline:
            return value
        await page.wait_for_timeout(100)


async def cleanup_names(page, prefix):
    try:
        entries = await page.evaluate(
            """async () => (await (await fetch('/ui/api/library')).json()).entries || []"""
        )
        for entry in entries:
            if str(entry.get("name", "")).startswith(prefix):
                await api(page, f'/ui/api/documents/{entry["id"]}', "DELETE")
    except Exception:
        pass


async def api(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = {method, headers: {'Content-Type': 'application/json'}};
            if (data !== undefined && data !== null) opts.body = JSON.stringify(data);
            const r = await fetch(url, opts);
            return {status: r.status};
        }""",
        [url, method, data],
    )


async def create_folder(page, name):
    await page.get_by_role("button", name="Folder", exact=True).click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_label("Folder name").fill(name)
    await dialog.get_by_role("button", name="Create", exact=True).click()
    await dialog.wait_for(state="detached")


async def enter_organize(page, base):
    await page.goto(base + "/")
    await page.wait_for_load_state("networkidle")
    await page.get_by_role("heading", level=1, name="My files").wait_for()


async def check_stale_reload(page, base, suffix):
    a = f"RaceStaleA-{suffix}"
    b = f"RaceStaleB-{suffix}"
    c = f"RaceStaleC-{suffix}"
    await create_folder(page, a)
    await page.locator(f'[data-item-id][data-name="{a}"]').wait_for()
    a_id = await page.locator(f'[data-item-id][data-name="{a}"]').get_attribute("data-item-id")

    held = asyncio.Event()
    release = asyncio.Event()
    released = asyncio.Event()
    calls = {"n": 0}

    async def handler(route):
        calls["n"] += 1
        if calls["n"] == 1:
            response = await route.fetch()
            held.set()
            await release.wait()
            try:
                await route.fulfill(response=response)
            except Exception:
                pass
            finally:
                released.set()
        else:
            await route.continue_()

    await page.route("**/ui/api/library", handler)
    try:
        # First reload snapshots the server while folder A still exists.
        await create_folder(page, b)
        await asyncio.wait_for(held.wait(), 10)
        # Delete A, then trigger a second reload that must win.
        await api(page, f"/ui/api/documents/{a_id}", "DELETE")
        await create_folder(page, c)
        await page.locator(f'[data-item-id][data-name="{c}"]').wait_for()
        await page.locator(f'[data-item-id][data-name="{a}"]').wait_for(state="detached")
        # Release the older response; it must be ignored instead of restoring A.
        release.set()
        await asyncio.wait_for(released.wait(), 10)
        await page.wait_for_timeout(250)
        a_visible = await page.locator(f'[data-item-id][data-name="{a}"]').count()
        c_visible = await page.locator(f'[data-item-id][data-name="{c}"]').count()
        return a_visible == 0 and c_visible == 1, f"a={a_visible} c={c_visible}"
    finally:
        release.set()
        if held.is_set() and not released.is_set():
            try:
                await asyncio.wait_for(released.wait(), 2)
            except Exception:
                pass
        await page.unroute("**/ui/api/library")
        await cleanup_names(page, f"RaceStale")


async def check_selection_race(page, base, suffix):
    a = f"RaceSelA-{suffix}"
    b = f"RaceSelB-{suffix}"
    await create_folder(page, a)
    await create_folder(page, b)
    a_card = page.locator(f'[data-item-id][data-name="{a}"]')
    b_card = page.locator(f'[data-item-id][data-name="{b}"]')
    await a_card.wait_for()
    await b_card.wait_for()
    a_id = await a_card.get_attribute("data-item-id")
    b_id = await b_card.get_attribute("data-item-id")

    held = asyncio.Event()
    release = asyncio.Event()
    released = asyncio.Event()
    held_once = {"done": False}

    async def handler(route):
        if not held_once["done"]:
            held_once["done"] = True
            response = await route.fetch()
            held.set()
            await release.wait()
            try:
                await route.fulfill(response=response)
            except Exception:
                pass
            finally:
                released.set()
        else:
            await route.continue_()

    await page.route("**/ui/api/library", handler)
    try:
        await a_card.hover()
        await page.get_by_role("button", name=f"Options for {a}", exact=True).click()
        menu = page.get_by_role("menu", name=f"Options for {a}")
        await menu.wait_for()
        await menu.get_by_role("menuitem", name="Move to trash", exact=True).click()
        await asyncio.wait_for(held.wait(), 10)

        # Select B while the move of A is still waiting for its library reload.
        await b_card.hover()
        checkbox = b_card.locator('button[role="checkbox"]').first
        await checkbox.click()
        toolbar = page.get_by_role("toolbar", name="Selection actions")
        await toolbar.wait_for()
        await toolbar.get_by_text("2 selected").wait_for()

        release.set()
        await asyncio.wait_for(released.wait(), 10)
        await a_card.wait_for(state="detached")
        # The completed move of A must not clear the newly selected B.
        await page.wait_for_timeout(200)
        selected = await toolbar.count() == 1 and await toolbar.get_by_text("1 selected").count() == 1
        checked = await b_card.locator('button[role="checkbox"]').first.get_attribute("aria-checked") == "true"
        return selected and checked, f"selected={selected} checked={checked}"
    finally:
        release.set()
        if held.is_set() and not released.is_set():
            try:
                await asyncio.wait_for(released.wait(), 2)
            except Exception:
                pass
        await page.unroute("**/ui/api/library")
        await cleanup_names(page, f"RaceSel")


async def main():
    suffix = uuid.uuid4().hex[:6]
    async with logged_in(BASE) as session:
        page = session.page
        await enter_organize(page, session.base_url)
        try:
            ok, detail = await check_stale_reload(page, session.base_url, suffix)
            check("races.library_reload", ok, detail)
        except Exception as error:
            check("races.library_reload", False, f"{type(error).__name__}: {error}")
            await cleanup_names(page, "RaceStale")
        try:
            await enter_organize(page, session.base_url)
            ok, detail = await check_selection_race(page, session.base_url, suffix)
            check("races.selection_clear", ok, detail)
        except Exception as error:
            check("races.selection_clear", False, f"{type(error).__name__}: {error}")
            await cleanup_names(page, "RaceSel")
        check("races.console", len(session.console_errors) == 0, f"console errors: {session.console_errors[:3]}")

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)
        sys.exit(1)


if __name__ == "__main__":
    asyncio.run(main())
