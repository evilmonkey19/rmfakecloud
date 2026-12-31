#!/usr/bin/env python3
"""End-to-end checks for piece 09-trash (move, restore, delete, empty)."""
import asyncio
import os
import sys
import time
import uuid

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")


async def api_entries(page):
    return await page.evaluate(
        """async () => (await (await fetch('/ui/api/library')).json()).entries || []"""
    )


async def wait_for_entry(page, predicate, timeout=15.0):
    deadline = time.monotonic() + timeout
    last = None
    while time.monotonic() < deadline:
        entries = await api_entries(page)
        last = entries
        for entry in entries:
            if predicate(entry):
                return entry
        await page.wait_for_timeout(150)
    raise AssertionError(f"entry not found in {[(e.get('name'), e.get('parent'), e.get('trashed')) for e in (last or [])]}")


async def wait_for_gone(page, entry_id, timeout=15.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        entries = await api_entries(page)
        if not any(e["id"] == entry_id for e in entries):
            return True
        await page.wait_for_timeout(150)
    return False


async def create_folder(page, name):
    await page.get_by_role("button", name="Folder", exact=True).click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_label("Folder name").fill(name)
    await dialog.get_by_role("button", name="Create", exact=True).click()
    await dialog.wait_for(state="detached")
    return await wait_for_entry(page, lambda e: e["name"] == name and e["type"] == "folder")


async def create_notebook(page, name, parent_id=""):
    await page.get_by_role("button", name="Notebook", exact=True).click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_label("Notebook name").fill(name)
    await dialog.get_by_role("button", name="Create", exact=True).click()
    await dialog.wait_for(state="detached")
    return await wait_for_entry(
        page,
        lambda e: e["name"] == name and e["type"] == "notebook" and (e.get("parent") or "") == parent_id,
    )


async def move_to_trash(page, name):
    card = page.locator(f'[data-name="{name}"]').first
    await card.wait_for()
    await card.hover()
    button = page.get_by_role("button", name=f"Options for {name}")
    await button.click()
    menu = page.get_by_role("menu", name=f"Options for {name}")
    await menu.wait_for()
    await menu.get_by_role("menuitem", name="Move to trash", exact=True).click()


async def trash_action(page, name, action):
    card = page.locator(f'[data-name="{name}"]').first
    await card.wait_for()
    await card.hover()
    button = page.get_by_role("button", name=f"Options for {name}")
    await button.click()
    menu = page.get_by_role("menu", name=f"Options for {name}")
    await menu.wait_for()
    await menu.get_by_role("menuitem", name=action, exact=True).click()


async def goto_trash(page, base):
    await page.goto(base + "/trash")
    await page.wait_for_load_state("networkidle")
    await page.get_by_role("heading", level=1, name="Trash").wait_for()


async def goto_home(page, base):
    await page.goto(base + "/")
    await page.wait_for_load_state("networkidle")
    await page.get_by_role("heading", level=1, name="My files").wait_for()


async def cleanup(page, base, prefix):
    try:
        for _ in range(3):
            entries = await api_entries(page)
            mine = [e for e in entries if str(e.get("name", "")).startswith(prefix)]
            if not mine:
                break
            for entry in mine:
                await page.evaluate(
                    """async (id) => {
                        await fetch(`/ui/api/documents/${encodeURIComponent(id)}`, {method: 'DELETE'});
                    }""",
                    entry["id"],
                )
    except Exception:
        pass


async def main():
    suffix = uuid.uuid4().hex[:6]
    prefix = f"TrashTest-{suffix}-"
    folder_name = prefix + "Folder"
    child_name = prefix + "Child"
    doc_a_name = prefix + "DocA"
    doc_b_name = prefix + "DocB"
    async with logged_in(BASE) as session:
        page = session.page
        base = session.base_url
        try:
            await session.goto("/")

            # Create a folder with a child notebook and two root notebooks.
            folder = await create_folder(page, folder_name)
            await page.goto(base + f"/folder/{folder['id']}")
            await page.wait_for_load_state("networkidle")
            child = await create_notebook(page, child_name, folder["id"])
            await goto_home(page, base)
            doc_a = await create_notebook(page, doc_a_name)
            await goto_home(page, base)
            doc_b = await create_notebook(page, doc_b_name)
            await goto_home(page, base)

            # --- trash.move ---
            await page.locator(f'[data-testid="doc-grid"] [data-name="{doc_a_name}"]').wait_for()
            await move_to_trash(page, doc_a_name)
            moved_doc = await wait_for_entry(
                page, lambda e: e["id"] == doc_a["id"] and e["parent"] == "trash" and e["trashed"]
            )
            await goto_home(page, base)
            await page.locator('[data-testid="doc-grid"]').wait_for()
            doc_gone_home = await page.locator(f'[data-name="{doc_a_name}"]').count() == 0

            # Move the folder; its child must travel with it and stay hidden.
            await page.locator(f'[data-testid="folder-grid"] [data-name="{folder_name}"]').wait_for()
            await move_to_trash(page, folder_name)
            moved_folder = await wait_for_entry(
                page, lambda e: e["id"] == folder["id"] and e["parent"] == "trash" and e["trashed"]
            )
            moved_child = await wait_for_entry(
                page, lambda e: e["id"] == child["id"] and e["trashed"] and e["parent"] == folder["id"]
            )
            await goto_home(page, base)
            folder_gone_home = await page.locator(f'[data-name="{folder_name}"]').count() == 0

            # Filters and deep links must exclude trashed items and their content.
            await page.goto(base + "/filter/notebooks")
            await page.wait_for_load_state("networkidle")
            await page.get_by_role("heading", level=1, name="Notebooks").wait_for()
            filters_exclude = (
                await page.locator(f'[data-name="{doc_a_name}"]').count() == 0
                and await page.locator(f'[data-name="{child_name}"]').count() == 0
            )
            await page.goto(base + f"/folder/{folder['id']}")
            await page.wait_for_load_state("networkidle")
            try:
                await page.get_by_text("Folder not found").wait_for(timeout=5000)
                trashed_folder_hidden = True
            except Exception:
                trashed_folder_hidden = False

            await goto_trash(page, base)
            await page.locator(f'[data-testid="doc-grid"] [data-name="{doc_a_name}"]').wait_for()
            await page.locator(f'[data-testid="folder-grid"] [data-name="{folder_name}"]').wait_for()
            trash_shows_folder_only = await page.locator(f'[data-name="{child_name}"]').count() == 0
            empty_trash_enabled = await page.get_by_role("button", name="Empty Trash").is_enabled()
            check(
                "trash.move",
                doc_gone_home
                and moved_doc["parent"] == "trash"
                and moved_folder["trashed"]
                and moved_child["trashed"]
                and folder_gone_home
                and filters_exclude
                and trashed_folder_hidden
                and trash_shows_folder_only
                and empty_trash_enabled,
                f"doc_gone={doc_gone_home} folder_gone={folder_gone_home} child={moved_child} filters={filters_exclude} hidden={trashed_folder_hidden} folder_only={trash_shows_folder_only} enabled={empty_trash_enabled}",
            )

            # --- trash.restore ---
            # Restore the folder: it goes back to My files with its content.
            await trash_action(page, folder_name, "Restore")
            restored_folder = await wait_for_entry(
                page,
                lambda e: e["id"] == folder["id"] and not e["trashed"] and (e.get("parent") or "") == "",
            )
            restored_child = await wait_for_entry(
                page,
                lambda e: e["id"] == child["id"] and not e["trashed"] and e.get("parent") == folder["id"],
            )
            await goto_home(page, base)
            await page.locator(f'[data-testid="folder-grid"] [data-name="{folder_name}"]').wait_for()
            await page.locator(f'[data-testid="folder-grid"] [data-name="{folder_name}"]').click()
            await page.wait_for_url(f"**/folder/{folder['id']}")
            await page.locator(f'[data-testid="doc-grid"] [data-name="{child_name}"]').wait_for()
            folder_with_child_ok = True

            # Restore a root document back to My files.
            await goto_trash(page, base)
            await trash_action(page, doc_a_name, "Restore")
            restored_doc = await wait_for_entry(
                page,
                lambda e: e["id"] == doc_a["id"] and not e["trashed"] and (e.get("parent") or "") == "",
            )
            await goto_home(page, base)
            await page.locator(f'[data-testid="doc-grid"] [data-name="{doc_a_name}"]').wait_for()

            # Restore fallback: previous folder is in trash, so child returns to root.
            await page.goto(base + f"/folder/{folder['id']}")
            await page.wait_for_load_state("networkidle")
            await move_to_trash(page, child_name)
            await wait_for_entry(page, lambda e: e["id"] == child["id"] and e["parent"] == "trash")
            await goto_home(page, base)
            await move_to_trash(page, folder_name)
            await wait_for_entry(
                page, lambda e: e["id"] == folder["id"] and e["parent"] == "trash"
            )
            await goto_trash(page, base)
            await trash_action(page, child_name, "Restore")
            fallback_child = await wait_for_entry(
                page,
                lambda e: e["id"] == child["id"] and not e["trashed"] and (e.get("parent") or "") == "",
            )
            await trash_action(page, folder_name, "Restore")
            restored_folder2 = await wait_for_entry(
                page,
                lambda e: e["id"] == folder["id"] and not e["trashed"] and (e.get("parent") or "") == "",
            )
            check(
                "trash.restore",
                restored_folder["id"] == folder["id"]
                and restored_child["parent"] == folder["id"]
                and folder_with_child_ok
                and restored_doc["parent"] == ""
                and fallback_child["parent"] == ""
                and restored_folder2["id"] == folder["id"],
                f"folder={restored_folder['parent']} child={restored_child['parent']} doc={restored_doc['parent']} fallback={fallback_child['parent']}",
            )

            # --- trash.delete ---
            await goto_home(page, base)
            await move_to_trash(page, doc_a_name)
            await wait_for_entry(page, lambda e: e["id"] == doc_a["id"] and e["parent"] == "trash")
            await goto_trash(page, base)
            await trash_action(page, doc_a_name, "Delete permanently")
            deleted_ok = await wait_for_gone(page, doc_a["id"])
            await page.locator(f'[data-name="{doc_a_name}"]').wait_for(state="detached")
            await goto_home(page, base)
            gone_home = await page.locator(f'[data-name="{doc_a_name}"]').count() == 0
            check("trash.delete", deleted_ok and gone_home, f"deleted={deleted_ok} gone_home={gone_home}")

            # --- trash.empty ---
            await move_to_trash(page, doc_b_name)
            await wait_for_entry(page, lambda e: e["id"] == doc_b["id"] and e["parent"] == "trash")
            await move_to_trash(page, folder_name)
            await wait_for_entry(page, lambda e: e["id"] == folder["id"] and e["parent"] == "trash")
            await goto_trash(page, base)
            await page.locator(f'[data-testid="doc-grid"] [data-name="{doc_b_name}"]').wait_for()
            await page.locator(f'[data-testid="folder-grid"] [data-name="{folder_name}"]').wait_for()
            await page.get_by_role("button", name="Empty Trash").click()
            dialog = page.get_by_role("dialog", name="Empty Trash")
            await dialog.wait_for()
            confirmed_dialog = await dialog.get_by_role("button", name="Empty Trash").is_visible()
            await dialog.get_by_role("button", name="Cancel").click()
            await dialog.wait_for(state="detached")
            cancel_keeps = (
                await page.locator(f'[data-name="{doc_b_name}"]').count() == 1
                and await page.locator(f'[data-name="{folder_name}"]').count() == 1
            )
            await page.get_by_role("button", name="Empty Trash").click()
            dialog = page.get_by_role("dialog", name="Empty Trash")
            await dialog.wait_for()
            await dialog.get_by_role("button", name="Empty Trash").click()
            await dialog.wait_for(state="detached")
            empty_doc = await wait_for_gone(page, doc_b["id"])
            empty_folder = await wait_for_gone(page, folder["id"])
            await page.get_by_text("Trash is empty").wait_for()
            # Phone layout: Trash page fits and Empty Trash stays reachable.
            await page.set_viewport_size({"width": 390, "height": 844})
            await goto_trash(page, base)
            no_overflow = await page.evaluate(
                "document.documentElement.scrollWidth <= window.innerWidth + 1"
            )
            empty_button_visible = await page.get_by_role("button", name="Empty Trash").is_visible()
            await page.set_viewport_size({"width": 1280, "height": 733})
            check(
                "trash.empty",
                confirmed_dialog
                and cancel_keeps
                and empty_doc
                and empty_folder
                and no_overflow
                and empty_button_visible,
                f"dialog={confirmed_dialog} cancel={cancel_keeps} docs={empty_doc} folder={empty_folder} overflow={not no_overflow} btn={empty_button_visible}",
            )

            check(
                "trash.empty",
                len(session.console_errors) == 0,
                f"console errors: {session.console_errors[:3]}",
            )
        finally:
            try:
                await page.set_viewport_size({"width": 1280, "height": 733})
            except Exception:
                pass
            await cleanup(page, base, prefix)

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
