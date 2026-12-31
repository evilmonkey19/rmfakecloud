#!/usr/bin/env python3
"""End-to-end checks for piece 08-organize (selection, actions, drag, keys)."""
import asyncio
import os
import sys
import time

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")

PREFIX = "Org"


async def api(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = {method, headers: {'Content-Type': 'application/json'}};
            if (data !== undefined && data !== null) opts.body = JSON.stringify(data);
            const r = await fetch(url, opts);
            const text = await r.text();
            let body = text;
            try { body = JSON.parse(text); } catch (e) {}
            return {status: r.status, body};
        }""",
        [url, method, data],
    )


async def library_entries(page):
    res = await api(page, "/ui/api/library")
    return res["body"].get("entries", []) if isinstance(res["body"], dict) else []


async def wait_until(fn, timeout=8.0, interval=0.12):
    deadline = time.time() + timeout
    value = await fn()
    while not value and time.time() < deadline:
        await asyncio.sleep(interval)
        value = await fn()
    return value


async def entry_by_name(page, name):
    entries = await library_entries(page)
    return next((e for e in entries if e.get("name") == name), None)


def item(page, name):
    return page.locator(f'[data-item-id][data-name="{name}"]').first


async def select_item(page, name):
    row = item(page, name)
    await row.wait_for()
    await row.hover()
    checkbox = row.locator('button[role="checkbox"]').first
    await checkbox.click()
    await page.wait_for_timeout(80)


async def create_folder(page, name):
    await page.get_by_role("button", name="Folder", exact=True).click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_label("Folder name").fill(name)
    await dialog.get_by_role("button", name="Create").click()
    await dialog.wait_for(state="detached")
    await page.locator(f'[data-item-id][data-name="{name}"]').first.wait_for()
    await page.wait_for_timeout(120)
    entry = await wait_until(lambda: entry_by_name(page, name))
    return entry


async def clear_selection(page):
    if await page.get_by_role("toolbar", name="Selection actions").count():
        await page.get_by_role("toolbar", name="Selection actions").get_by_role(
            "button", name="Close", exact=True
        ).click()
        await page.wait_for_timeout(80)


async def cleanup(page):
    try:
        entries = await library_entries(page)
        # Restore the two demo documents used by the test.
        for name in ("To-dos", "Design process"):
            entry = next((e for e in entries if e.get("name") == name and not e.get("trashed")), None)
            if not entry:
                continue
            if (entry.get("parent") or "") != "":
                await api(page, "/ui/api/documents/move", "POST", {"documentIds": [entry["id"]], "parentId": ""})
            if entry.get("pinned"):
                await api(page, "/ui/api/documents/favorite", "POST", {"documentIds": [entry["id"]], "pinned": False})
            if entry.get("tags"):
                await api(page, "/ui/api/documents/tags", "POST", {"documentIds": [entry["id"]], "add": [], "remove": entry.get("tags")})
        entries = await library_entries(page)
        # Delete everything the test created (children before folders).
        created = [e for e in entries if e.get("name", "").startswith(PREFIX) or e.get("name", "").startswith("To-dos copy")]
        created.sort(key=lambda e: e.get("type") != "folder")
        for entry in created:
            await api(page, f'/ui/api/documents/{entry["id"]}', "DELETE")
    except Exception:
        pass


async def main():
    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').wait_for()

        try:
            org_folder = await create_folder(page, "OrgFolder")
            rename_folder = await create_folder(page, "OrgRename")
            trash_folder = await create_folder(page, "OrgTrash")

            # ---------- org.select ----------
            dos = item(page, "To-dos")
            await dos.hover()
            await page.wait_for_timeout(180)
            hover_opacity = await dos.locator('button[role="checkbox"]').first.evaluate(
                "el => getComputedStyle(el).opacity"
            )
            await dos.locator('button[role="checkbox"]').first.click()
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.wait_for()
            count_one = await toolbar.get_by_text("1 selected").count() == 1
            dos_checkbox = dos.locator('button[role="checkbox"]').first
            checkbox_state = (
                await dos_checkbox.get_attribute("aria-label") == "Deselect To-dos"
                and await dos_checkbox.get_attribute("aria-checked") == "true"
            )
            # Checkboxes are always visible once a selection exists.
            await page.wait_for_timeout(200)
            design_checkbox = item(page, "Design process").locator('button[role="checkbox"]').first
            visible_while_selecting = await design_checkbox.evaluate(
                "el => getComputedStyle(el).opacity"
            ) == "1"

            # Ctrl-click adds, Shift-click selects a range.
            await item(page, "Design process").click(modifiers=["Control"])
            await page.wait_for_timeout(80)
            ctrl_ok = await toolbar.get_by_text("2 selected").count() == 1
            await clear_selection(page)
            await item(page, "To-dos").click(modifiers=["Control"])
            await page.wait_for_timeout(80)
            await item(page, "Design process").click(modifiers=["Shift"])
            await page.wait_for_timeout(80)
            range_count = await toolbar.locator("span").filter(has_text="selected").first.inner_text()
            range_ok = "selected" in range_count and int(range_count.split()[0]) >= 2
            await clear_selection(page)

            # Select all then clear it.
            select_all = page.get_by_role("checkbox", name="Select all")
            await select_all.click()
            await page.wait_for_timeout(120)
            all_check = await select_all.get_attribute("aria-checked") == "true"
            entries = await library_entries(page)
            root_count = len([
                e for e in entries
                if not e.get("trashed") and (e.get("parent") or "") == ""
            ])
            toolbar_text = await toolbar.inner_text()
            all_ok = f"{root_count} selected" in toolbar_text
            await select_all.click()
            await page.wait_for_timeout(100)
            cleared_ok = await toolbar.count() == 0 and await select_all.get_attribute("aria-checked") == "false"

            check(
                "org.select",
                hover_opacity == "1"
                and count_one
                and checkbox_state
                and visible_while_selecting
                and ctrl_ok
                and range_ok
                and all_check
                and all_ok
                and cleared_ok,
                f"hover={hover_opacity} one={count_one} state={checkbox_state} vis={visible_while_selecting} ctrl={ctrl_ok} range={range_ok}/{range_count} all={all_check}/{all_ok}/{toolbar_text!r} cleared={cleared_ok}",
            )

            # ---------- org.favorite ----------
            await select_item(page, "To-dos")
            await select_item(page, "Design process")
            await toolbar.get_by_role("button", name="Favorite", exact=True).click()
            favs = await wait_until(
                lambda: _both_pinned(page, "To-dos", "Design process", True)
            )
            label_changed = await wait_until(
                lambda: _has_button(toolbar, "Remove from Favorites")
            )
            await page.reload()
            await page.wait_for_load_state("networkidle")
            reload_stars = (
                await item(page, "To-dos").locator('[aria-label="Favorite"]').count() == 1
                and await item(page, "Design process").locator('[aria-label="Favorite"]').count() == 1
            )
            await select_item(page, "To-dos")
            await select_item(page, "Design process")
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.get_by_role("button", name="Remove from Favorites", exact=True).click()
            unfavs = await wait_until(
                lambda: _both_pinned(page, "To-dos", "Design process", False)
            )
            check(
                "org.favorite",
                favs and label_changed and reload_stars and unfavs,
                f"fav={favs} label={label_changed} reload={reload_stars} unfav={unfavs}",
            )
            await clear_selection(page)

            # ---------- org.rename ----------
            await select_item(page, "OrgRename")
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.get_by_role("button", name="Rename", exact=True).click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_label("Name").fill("OrgRenamed")
            await dialog.get_by_role("button", name="Save").click()
            await dialog.wait_for(state="detached")
            renamed = await wait_until(lambda: entry_by_name(page, "OrgRenamed"))
            await page.reload()
            await page.wait_for_load_state("networkidle")
            rename_reload = await page.locator('[data-item-id][data-name="OrgRenamed"]').count() == 1
            check("org.rename", bool(renamed) and rename_reload, f"renamed={renamed} reload={rename_reload}")

            # ---------- org.duplicate ----------
            await select_item(page, "To-dos")
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.get_by_role("button", name="Duplicate", exact=True).click()
            copy = await wait_until(lambda: entry_by_name(page, "To-dos copy"))
            dup_reload = False
            if copy:
                await page.reload()
                await page.wait_for_load_state("networkidle")
                dup_reload = await page.locator('[data-item-id][data-name="To-dos copy"]').count() == 1
            check(
                "org.duplicate",
                bool(copy) and dup_reload and copy.get("type") == "notebook" and copy.get("pageCount") == 63,
                f"copy={copy} reload={dup_reload}",
            )

            # ---------- org.menu ----------
            menu_item = item(page, "To-dos")
            await menu_item.click(button="right")
            menu = page.get_by_role("menu", name="Item actions")
            await menu.wait_for()
            menu_labels = await menu.get_by_role("menuitem").all_inner_texts()
            expected_labels = ["Favorite", "Rename", "Move", "Duplicate", "Tag", "Export", "Move to trash"]
            labels_ok = all(any(label.strip() == want for label in menu_labels) for want in expected_labels)
            export_disabled = await menu.get_by_role("menuitem", name="Export", exact=True).is_disabled()
            await menu.get_by_role("menuitem", name="Rename", exact=True).click()
            rename_dialog = page.get_by_role("dialog")
            await rename_dialog.wait_for()
            await page.keyboard.press("Escape")
            await rename_dialog.wait_for(state="detached")
            await clear_selection(page)
            # Shift+F10 opens the same menu.
            await item(page, "To-dos").focus()
            await page.keyboard.press("Shift+F10")
            await menu.wait_for()
            shift_f10_ok = await menu.is_visible()
            await page.keyboard.press("Escape")
            await menu.wait_for(state="detached")
            # The ... button opens the same menu.
            await item(page, "To-dos").focus()
            more = item(page, "To-dos").get_by_role("button", name="Options for To-dos")
            await more.click()
            await menu.wait_for()
            more_ok = await menu.is_visible()
            await menu.get_by_role("menuitem", name="Tag", exact=True).click()
            tag_dialog = page.get_by_role("dialog")
            await tag_dialog.wait_for()
            await tag_dialog.get_by_label("Add a tag").fill("OrgTag")
            await tag_dialog.get_by_role("button", name="Add", exact=True).click()
            await tag_dialog.get_by_role("button", name="Save").click()
            await tag_dialog.wait_for(state="detached")
            tagged = await wait_until(lambda: _has_tag(page, "To-dos", "OrgTag"))
            await page.reload()
            await page.wait_for_load_state("networkidle")
            tag_reload = await _has_tag(page, "To-dos", "OrgTag")
            check(
                "org.menu",
                labels_ok
                and export_disabled
                and shift_f10_ok
                and more_ok
                and tagged
                and tag_reload
                and await rename_dialog.count() == 0,
                f"labels={menu_labels} export_disabled={export_disabled} shift={shift_f10_ok} more={more_ok} tag={tagged}/{tag_reload}",
            )

            # ---------- org.move ----------
            # A folder cannot be moved into itself.
            await select_item(page, "OrgFolder")
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.get_by_role("button", name="Move", exact=True).click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            self_disabled = await dialog.get_by_role("button", name="OrgFolder", exact=True).is_disabled()
            await dialog.get_by_role("button", name="Cancel").click()
            await dialog.wait_for(state="detached")
            await clear_selection(page)

            await select_item(page, "To-dos")
            await select_item(page, "Design process")
            move_requests = []
            page.on(
                "request",
                lambda req: move_requests.append(req.url)
                if req.method == "POST" and req.url.endswith("/ui/api/documents/move")
                else None,
            )
            toolbar = page.get_by_role("toolbar", name="Selection actions")
            await toolbar.get_by_role("button", name="Move", exact=True).click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_role("button", name="New folder", exact=True).click()
            await dialog.get_by_label("New folder name").fill("OrgSub")
            await dialog.get_by_role("button", name="Create", exact=True).click()
            await dialog.get_by_role("button", name="OrgSub", exact=True).wait_for()
            await dialog.get_by_role("button", name="OrgFolder", exact=True).click()
            before_moves = len(move_requests)
            await dialog.get_by_role("button", name="Move", exact=True).click()
            await dialog.wait_for(state="detached")
            moved = await wait_until(lambda: _both_parent(page, "To-dos", "Design process", org_folder["id"]))
            one_request = len(move_requests) - before_moves == 1
            # The moved documents leave the root and show inside the folder.
            root_gone = await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').count() == 0
            await item(page, "OrgFolder").click()
            await page.wait_for_url(f"**/folder/{org_folder['id']}")
            await page.get_by_role("heading", level=1, name="OrgFolder").wait_for()
            inside_ok = await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').count() == 1
            undo = page.get_by_role("button", name="Undo", exact=True)
            await undo.wait_for()
            await undo.click()
            restored = await wait_until(lambda: _both_parent(page, "To-dos", "Design process", ""))
            await page.get_by_role("navigation", name="Breadcrumb").get_by_role("link", name="My files").click()
            await page.wait_for_url("**/")
            await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').wait_for()
            root_back = await page.locator('[data-testid="doc-grid"] [data-name="Design process"]').count() == 1
            sub = await entry_by_name(page, "OrgSub")
            check(
                "org.move",
                self_disabled
                and moved
                and one_request
                and root_gone
                and inside_ok
                and restored
                and root_back
                and bool(sub)
                and sub.get("parent") == "",
                f"self={self_disabled} moved={moved} req={len(move_requests)-before_moves} gone={root_gone} inside={inside_ok} restored={restored} back={root_back} sub={sub}",
            )

            # ---------- org.drag ----------
            # Drag one item onto a folder tile.
            await item(page, "To-dos").drag_to(item(page, "OrgFolder"))
            drag_single = await wait_until(lambda: _parent_of(page, "To-dos", org_folder["id"]))
            # Drag from inside the folder onto My files in the sidebar.
            await item(page, "OrgFolder").click()
            await page.wait_for_url(f"**/folder/{org_folder['id']}")
            await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').wait_for()
            await item(page, "To-dos").drag_to(
                page.locator("#app-sidebar").get_by_role("link", name="My files", exact=True)
            )
            sidebar_drop = await wait_until(lambda: _parent_of(page, "To-dos", ""))
            await page.get_by_role("navigation", name="Breadcrumb").get_by_role("link", name="My files").click()
            await page.wait_for_url("**/")
            await page.locator('[data-testid="doc-grid"] [data-name="To-dos"]').wait_for()
            # Drag several selected items onto a folder tile.
            await select_item(page, "To-dos")
            await select_item(page, "Design process")
            await item(page, "To-dos").drag_to(item(page, "OrgFolder"))
            drag_multi = await wait_until(lambda: _both_parent(page, "To-dos", "Design process", org_folder["id"]))
            # Breadcrumb drop: inside the folder, drag one item onto My files crumb.
            await item(page, "OrgFolder").click()
            await page.wait_for_url(f"**/folder/{org_folder['id']}")
            await page.locator('[data-testid="doc-grid"] [data-name="Design process"]').wait_for()
            await item(page, "Design process").drag_to(
                page.get_by_role("navigation", name="Breadcrumb").get_by_role("link", name="My files")
            )
            breadcrumb_drop = await wait_until(lambda: _parent_of(page, "Design process", ""))
            # Return Design process to root for the hover-open part; To-dos stays in folder.
            await page.get_by_role("navigation", name="Breadcrumb").get_by_role("link", name="My files").click()
            await page.wait_for_url("**/")
            await page.locator('[data-testid="doc-grid"] [data-name="Design process"]').wait_for()
            # Hovering a folder tile for a moment while dragging opens it.
            src = item(page, "Design process")
            dst = item(page, "OrgFolder")
            sb = await src.bounding_box()
            db = await dst.bounding_box()
            await page.mouse.move(sb["x"] + sb["width"] / 2, sb["y"] + sb["height"] / 2)
            await page.mouse.down()
            await page.mouse.move(
                sb["x"] + sb["width"] / 2 + 20,
                sb["y"] + sb["height"] / 2 + 20,
                steps=5,
            )
            await page.wait_for_timeout(60)
            await page.mouse.move(db["x"] + db["width"] / 2, db["y"] + db["height"] / 2, steps=8)
            await page.wait_for_timeout(100)
            hover_debug = await page.evaluate(
                """() => {
                    const t = document.querySelector('[data-item-id][data-name="OrgFolder"]');
                    const s = document.querySelector('[data-item-id][data-name="Design process"]');
                    return {target: t && t.className, source: s && s.className};
                }"""
            )
            opened = await wait_until(
                lambda: _url_is(page, f"/folder/{org_folder['id']}"), timeout=3.0, interval=0.2
            )
            await page.mouse.up()
            await page.wait_for_timeout(150)
            check(
                "org.drag",
                drag_single
                and sidebar_drop
                and drag_multi
                and breadcrumb_drop
                and opened,
                f"single={drag_single} sidebar={sidebar_drop} multi={drag_multi} crumb={breadcrumb_drop} hover_open={opened} debug={hover_debug}",
            )

            # ---------- org.keys ----------
            await session.goto("/")
            await page.locator('[data-testid="folder-grid"] [data-name="OrgFolder"]').wait_for()
            # Space toggles selection on the focused item.
            await item(page, "OrgFolder").focus()
            await page.keyboard.press("Space")
            await toolbar.wait_for()
            space_ok = await toolbar.get_by_text("1 selected").count() == 1
            # Arrow keys move focus.
            before_focus = await page.evaluate("document.activeElement.dataset.name")
            await page.keyboard.press("ArrowRight")
            after_focus = await page.evaluate("document.activeElement.dataset.name")
            arrow_ok = bool(after_focus) and after_focus != before_focus
            await page.keyboard.press("Space")
            await page.wait_for_timeout(80)
            space_two = await toolbar.get_by_text("2 selected").count() == 1
            # Esc clears selection.
            await page.keyboard.press("Escape")
            esc_ok = await wait_until(lambda: _toolbar_gone(page))
            # Enter opens the focused folder.
            await item(page, "OrgFolder").focus()
            await page.keyboard.press("Enter")
            await page.wait_for_url(f"**/folder/{org_folder['id']}")
            enter_ok = await page.get_by_role("heading", level=1, name="OrgFolder").is_visible()
            await session.goto("/")
            await page.locator('[data-testid="folder-grid"] [data-name="OrgRenamed"]').wait_for()
            # F2 opens Rename for one selected item.
            await select_item(page, "OrgRenamed")
            await page.keyboard.press("F2")
            rename_dialog = page.get_by_role("dialog")
            await rename_dialog.wait_for()
            f2_ok = await rename_dialog.get_by_label("Name").input_value() == "OrgRenamed"
            await page.keyboard.press("Escape")
            await rename_dialog.wait_for(state="detached")
            await clear_selection(page)
            # Delete moves the selected item to trash, with Undo.
            await select_item(page, "OrgTrash")
            await page.keyboard.press("Delete")
            trashed = await wait_until(lambda: _is_trashed(page, "OrgTrash"))
            undo = page.get_by_role("button", name="Undo", exact=True)
            await undo.wait_for()
            await undo.click()
            delete_restored = await wait_until(lambda: _parent_of(page, "OrgTrash", ""))
            await page.locator('[data-testid="folder-grid"] [data-name="OrgTrash"]').wait_for()
            check(
                "org.keys",
                space_ok
                and arrow_ok
                and space_two
                and esc_ok
                and enter_ok
                and f2_ok
                and trashed
                and delete_restored,
                f"space={space_ok} arrow={arrow_ok}/{before_focus}->{after_focus} two={space_two} esc={esc_ok} enter={enter_ok} f2={f2_ok} trash={trashed} restored={delete_restored}",
            )

            check(
                "org.select",
                len(session.console_errors) == 0,
                f"console errors: {session.console_errors[:3]}",
            )
        finally:
            await cleanup(page)

    for feature in failures():
        print(f"FAILED: {feature}")


async def _both_pinned(page, a, b, pinned):
    e1 = await entry_by_name(page, a)
    e2 = await entry_by_name(page, b)
    return bool(e1 and e2 and e1.get("pinned") == pinned and e2.get("pinned") == pinned)


async def _both_parent(page, a, b, parent):
    e1 = await entry_by_name(page, a)
    e2 = await entry_by_name(page, b)
    return bool(e1 and e2 and (e1.get("parent") or "") == parent and (e2.get("parent") or "") == parent)


async def _parent_of(page, name, parent):
    entry = await entry_by_name(page, name)
    return bool(entry and (entry.get("parent") or "") == parent)


async def _has_button(toolbar, name):
    return await toolbar.get_by_role("button", name=name, exact=True).count() == 1


async def _url_is(page, suffix):
    return page.url.endswith(suffix)


async def _toolbar_gone(page):
    return await page.get_by_role("toolbar", name="Selection actions").count() == 0


async def _has_tag(page, name, tag):
    entry = await entry_by_name(page, name)
    return bool(entry and tag in (entry.get("tags") or []))


async def _is_trashed(page, name):
    entry = await entry_by_name(page, name)
    return bool(entry and (entry.get("trashed") or entry.get("parent") == "trash"))


if __name__ == "__main__":
    asyncio.run(main())
    if failures():
        sys.exit(1)
