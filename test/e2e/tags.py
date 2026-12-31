#!/usr/bin/env python3
"""End-to-end checks for piece 04-tags (tags page, filtering, assignment, pages, rename, delete)."""
import asyncio
import json
import os
import re
import sys
import time

from lib import check, finish, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4140")


async def api(page, path, method="GET", data=None):
    return await page.evaluate(
        """async ([path, method, data]) => {
            const opts = { method, headers: {} };
            if (data !== undefined && data !== null) {
                opts.headers["Content-Type"] = "application/json";
                opts.body = JSON.stringify(data);
            }
            const r = await fetch(path, opts);
            const text = await r.text();
            let body = null;
            try { body = text ? JSON.parse(text) : null; } catch (e) { body = text; }
            return { status: r.status, body };
        }""",
        [path, method, data],
    )


async def library(page):
    res = await api(page, "/ui/api/library")
    body = res.get("body") or {}
    return body.get("entries", []), body.get("pages", [])


async def wait_library(page, predicate, timeout=10.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        entries, pages = await library(page)
        found = predicate(entries, pages)
        if found:
            return found
        await page.wait_for_timeout(120)
    return None


async def wait_entry_tags(page, doc_id, expected, timeout=10.0):
    expected_sorted = sorted(expected)
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        entries, _ = await library(page)
        entry = next((e for e in entries if e.get("id") == doc_id), None)
        if entry is not None and sorted(entry.get("tags") or []) == expected_sorted:
            return entry
        await page.wait_for_timeout(120)
    return None


async def wait_page_tags(page, doc_id, page_id, expected, timeout=10.0):
    expected_sorted = sorted(expected)
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        res = await api(page, f"/ui/api/documents/{doc_id}/pages")
        body = res.get("body") or {}
        p = next((p for p in body.get("pages", []) if p.get("id") == page_id), None)
        if p is not None and sorted(p.get("tags") or []) == expected_sorted:
            return p
        await page.wait_for_timeout(120)
    return None


async def open_card_tag_dialog(page, locator):
    await locator.click(button="right")
    menu = page.get_by_role("menu")
    await menu.wait_for()
    await menu.get_by_role("menuitem", name="Tag", exact=True).click()
    dialog = page.get_by_role("dialog", name="Tags")
    await dialog.wait_for()
    return dialog


async def tag_dialog_chip(dialog, name):
    return dialog.get_by_role("group", name="Tags").get_by_role("button", name=name, exact=True)


async def add_new_tag_in_dialog(page, dialog, name):
    await dialog.get_by_role("button", name="+ New tag", exact=True).click()
    field = dialog.get_by_label("New tag")
    await field.wait_for()
    await field.fill(name)
    await dialog.get_by_role("button", name="Create", exact=True).click()
    chip = await tag_dialog_chip(dialog, name)
    await chip.wait_for()
    if await chip.get_attribute("aria-pressed") != "true":
        await chip.click()
    return chip


async def save_tag_dialog(page, dialog):
    await dialog.get_by_role("button", name="Save", exact=True).click()
    await dialog.wait_for(state="detached")


async def wait_card_names(page, expected, timeout=5000):
    try:
        await page.wait_for_function(
            """(expected) => {
                const names = Array.from(
                    document.querySelectorAll('[data-testid="tag-doc-grid"] [data-testid="tag-card"]')
                ).map((el) => el.dataset.name).sort();
                return JSON.stringify(names) === JSON.stringify(expected);
            }""",
            arg=expected,
            timeout=timeout,
        )
        return True
    except Exception:
        return False


async def wait_page_pairs(page, expected, timeout=5000):
    try:
        await page.wait_for_function(
            """(expected) => {
                const pairs = Array.from(
                    document.querySelectorAll('[data-testid="tag-page-card"]')
                ).map((el) => [el.dataset.docId, el.dataset.pageId]).sort();
                return JSON.stringify(pairs) === JSON.stringify(expected);
            }""",
            arg=expected,
            timeout=timeout,
        )
        return True
    except Exception:
        return False


def effective_tags(entry, pages):
    tags = set(entry.get("tags") or [])
    for page in pages:
        if page.get("docId") == entry.get("id") and not page.get("trashed"):
            tags.update(page.get("tags") or [])
    return tags


async def main():
    suffix = str(int(time.time() * 1000))
    folder_name = f"Tag folder {suffix}"
    notebook_name = f"Tag notebook {suffix}"
    tag_a = f"Tag A {suffix}"
    tag_b = f"Tag B {suffix}"
    page_tag = f"Page tag {suffix}"
    created_ids = []
    page_restore = None

    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/tags")
        await page.get_by_role("heading", level=1, name="Tags").wait_for()

        # --- tags.overview ---
        entries, pages = await library(page)
        expected_tags = sorted(
            {
                tag
                for entry in entries
                if not entry.get("trashed") and entry.get("parent") != "trash"
                for tag in (entry.get("tags") or [])
                if tag
            }
            | {
                tag
                for p in pages
                if not p.get("trashed")
                for tag in (p.get("tags") or [])
                if tag
            }
        )
        active_tag_names = await page.locator('[data-testid="tag-doc-grid"] ~ *').count()  # no-op anchor
        chip_names = sorted(
            await page.locator('[role="group"][aria-label="Tags"] > span button[data-tag]').evaluate_all(
                "els => els.map(e => e.dataset.tag)"
            )
        )
        tab_labels = await page.get_by_role("tab").all_inner_texts()
        pages_label = next((t for t in tab_labels if t.startswith("Pages (")), "")
        docs_label = next((t for t in tab_labels if t.startswith("Documents (")), "")
        pages_n = int(re.search(r"\((\d+)\)", pages_label).group(1)) if re.search(r"\((\d+)\)", pages_label) else -1
        docs_n = int(re.search(r"\((\d+)\)", docs_label).group(1)) if re.search(r"\((\d+)\)", docs_label) else -1
        expected_docs_n = sum(
            1
            for entry in entries
            if not entry.get("trashed")
            and entry.get("parent") != "trash"
            and (entry.get("type") != "folder" or bool(entry.get("tags")))
            and len(effective_tags(entry, pages)) > 0
        )
        expected_pages_n = sum(1 for p in pages if not p.get("trashed"))

        sort_visible = await page.get_by_role("button", name="Sort and view").is_visible()
        cards = page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]')
        await cards.first.wait_for()
        first_card = cards.first
        card_count = await cards.count()
        # At least the two visible rows exist with thumbnails / captions.
        has_caption = len((await cards.first.inner_text()).strip()) > 0
        doc_cards = await cards.evaluate_all(
            "els => els.slice(0,6).map(e => { const r = e.getBoundingClientRect(); return {x:Math.round(r.x), y:Math.round(r.y), w:Math.round(r.width)}; })"
        )
        six_columns = len(doc_cards) == 6 and len({c["y"] for c in doc_cards}) == 1 and all(148 <= c["w"] <= 156 for c in doc_cards)

        project = page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"][data-name="Project handover"]')
        overlay_ok = False
        ellipsis_ok = False
        star_ok = False
        if await project.count():
            overlay_ok = (
                await project.locator('.overlayTag, [data-tag="Important"]').count() >= 1
                and await project.locator('[data-tag="Project Handover"]').count() == 1
            )
            ellipsis_ok = await project.locator('[data-tag="Project Handover"]').evaluate(
                "e => getComputedStyle(e).textOverflow"
            ) == "ellipsis"
            star_ok = await project.locator('[aria-label="Favorite"]').count() == 1
        overview_ok = (
            sort_visible
            and chip_names == expected_tags
            and pages_n == expected_pages_n
            and docs_n == expected_docs_n
            and active_tag_names >= 0
            and card_count == docs_n
            and has_caption
            and six_columns
            and overlay_ok
            and ellipsis_ok
            and star_ok
        )
        check(
            "tags.overview",
            overview_ok,
            f"sort={sort_visible} chips={len(chip_names)}/{len(expected_tags)} pages={pages_n}/{expected_pages_n} docs={docs_n}/{expected_docs_n} cards={card_count} cols={six_columns} overlay={overlay_ok} ellipsis={ellipsis_ok} star={star_ok}",
        )

        # --- create folder and notebook through the UI for tags.assign ---
        await session.goto("/")
        await page.locator('[data-testid="folder-grid"]').wait_for()
        await page.get_by_role("button", name="Folder", exact=True).click()
        folder_dialog = page.get_by_role("dialog", name="New folder")
        await folder_dialog.wait_for()
        await folder_dialog.get_by_label("Folder name").fill(folder_name)
        await folder_dialog.get_by_role("button", name="Create", exact=True).click()
        await folder_dialog.wait_for(state="detached")
        await page.locator('[data-testid="folder-grid"]').get_by_role("link", name=folder_name, exact=True).wait_for()
        folder_entry = await wait_library(
            page, lambda es, ps: next((e for e in es if e.get("name") == folder_name and e.get("type") == "folder"), None)
        )
        folder_id = folder_entry.get("id") if folder_entry else None
        if folder_id:
            created_ids.append(folder_id)

        await page.get_by_role("button", name="Notebook", exact=True).click()
        nb_dialog = page.get_by_role("dialog", name="New notebook")
        await nb_dialog.wait_for()
        await nb_dialog.get_by_label("Notebook name").fill(notebook_name)
        await nb_dialog.get_by_role("button", name="Create", exact=True).click()
        await page.wait_for_function("() => location.pathname.startsWith('/doc/')")
        nb_id = page.url.split("/doc/", 1)[1].split("?", 1)[0]
        created_ids.append(nb_id)
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()

        # --- tags.assign: folder gets existing + new tag ---
        folder_tile = page.locator(f'[data-testid="folder-grid"] [data-id="{folder_id}"]')
        await folder_tile.wait_for()
        dialog = await open_card_tag_dialog(page, folder_tile)
        existing_chip = await tag_dialog_chip(dialog, "Studies")
        await existing_chip.wait_for()
        await existing_chip.click()
        studies_selected = await existing_chip.get_attribute("aria-pressed") == "true"
        await add_new_tag_in_dialog(page, dialog, tag_a)
        await save_tag_dialog(page, dialog)
        folder_saved = await wait_entry_tags(page, folder_id, ["Studies", tag_a])
        check(
            "tags.assign",
            bool(folder_saved and studies_selected),
            f"folder_saved={folder_saved} studies_selected={studies_selected}",
        )

        # Notebook gets the existing new tag + existing "Important", then removes it.
        nb_card = page.locator(f'[data-testid="doc-grid"] [data-id="{nb_id}"]')
        await nb_card.wait_for()
        dialog = await open_card_tag_dialog(page, nb_card)
        chip_a = await tag_dialog_chip(dialog, tag_a)
        await chip_a.wait_for()
        await chip_a.click()
        important_chip = await tag_dialog_chip(dialog, "Important")
        await important_chip.click()
        await save_tag_dialog(page, dialog)
        nb_saved = await wait_entry_tags(page, nb_id, [tag_a, "Important"])
        check(
            "tags.assign",
            bool(nb_saved),
            f"notebook_saved={nb_saved}",
        )
        dialog = await open_card_tag_dialog(page, nb_card)
        important_chip = await tag_dialog_chip(dialog, "Important")
        await important_chip.wait_for()
        if await important_chip.get_attribute("aria-pressed") == "true":
            await important_chip.click()
        await save_tag_dialog(page, dialog)
        nb_removed = await wait_entry_tags(page, nb_id, [tag_a])
        new_tag_created = await page.evaluate(
            """async (tag) => { const d = await (await fetch('/ui/api/library')).json(); return (d.entries||[]).some(e => (e.tags||[]).includes(tag)); }""",
            tag_a,
        )
        check(
            "tags.assign",
            bool(nb_removed and new_tag_created),
            f"notebook_removed={nb_removed} new_tag_created={new_tag_created}",
        )

        # Folder removes the existing tag, keeping the new one.
        dialog = await open_card_tag_dialog(page, folder_tile)
        studies_chip = await tag_dialog_chip(dialog, "Studies")
        await studies_chip.wait_for()
        if await studies_chip.get_attribute("aria-pressed") == "true":
            await studies_chip.click()
        await save_tag_dialog(page, dialog)
        folder_removed = await wait_entry_tags(page, folder_id, [tag_a])
        check("tags.assign", bool(folder_removed), f"folder_removed={folder_removed}")

        # --- tags.page: add/remove a tag on a page from Pages tab ---
        await session.goto("/tags")
        await page.get_by_role("tab", name=re.compile(r"^Pages \(")).click()
        page_grid = page.locator('[data-testid="tag-page-grid"]')
        await page_grid.wait_for()
        page_card = page.locator('[data-testid="tag-page-card"]').first
        await page_card.wait_for()
        doc_id = await page_card.get_attribute("data-doc-id")
        page_id = await page_card.get_attribute("data-page-id")
        pages_res = await api(page, f"/ui/api/documents/{doc_id}/pages")
        page_info = next(
            (p for p in (pages_res.get("body") or {}).get("pages", []) if p.get("id") == page_id),
            None,
        )
        original_page_tags = list((page_info or {}).get("tags") or [])
        page_restore = (doc_id, page_id, original_page_tags)
        page_card_sel = f'[data-testid="tag-page-card"][data-doc-id="{doc_id}"][data-page-id="{page_id}"]'
        dialog = await open_card_tag_dialog(page, page.locator(page_card_sel))
        await add_new_tag_in_dialog(page, dialog, page_tag)
        await save_tag_dialog(page, dialog)
        page_saved = await wait_page_tags(page, doc_id, page_id, original_page_tags + [page_tag])
        await page.locator(f'{page_card_sel} [data-tag="{page_tag}"]').wait_for()
        dialog = await open_card_tag_dialog(page, page.locator(page_card_sel))
        chip_page_tag = await tag_dialog_chip(dialog, page_tag)
        await chip_page_tag.wait_for()
        if await chip_page_tag.get_attribute("aria-pressed") == "true":
            await chip_page_tag.click()
        await save_tag_dialog(page, dialog)
        page_restored = await wait_page_tags(page, doc_id, page_id, original_page_tags)
        await page.locator(f'{page_card_sel} [data-tag="{page_tag}"]').wait_for(state="detached")
        check(
            "tags.page",
            bool(page_saved and page_restored and page_tag not in original_page_tags),
            f"saved={bool(page_saved)} restored={bool(page_restored)} original={original_page_tags}",
        )
        page_restore = None

        # --- tags.filter: AND across selected chips, documents and pages ---
        await session.goto("/tags")
        entries, pages = await library(page)
        docs_visible = [
            e for e in entries if not e.get("trashed") and e.get("parent") != "trash" and len(effective_tags(e, pages)) > 0
        ]
        expected_important = sorted(
            e["name"] for e in docs_visible if "Important" in effective_tags(e, pages)
        )
        expected_both = sorted(
            e["name"]
            for e in docs_visible
            if {"Important", "Legal"}.issubset(effective_tags(e, pages))
        )
        expected_studies_pages = sorted(
            (p["docId"], p["pageId"])
            for p in pages
            if not p.get("trashed") and "Studies" in (p.get("tags") or [])
        )
        important = page.locator('button[data-tag="Important"]')
        await important.wait_for()
        await important.click()
        await page.wait_for_function(
            """() => document.querySelector('button[data-tag="Important"]')?.getAttribute('aria-pressed') === 'true'"""
        )
        important_waited = await wait_card_names(page, expected_important)
        names_important = await page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]').evaluate_all(
            "els => els.map(e => e.dataset.name).sort()"
        )
        legal = page.locator('button[data-tag="Legal"]')
        await legal.click()
        both_waited = await wait_card_names(page, expected_both)
        names_both = await page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]').evaluate_all(
            "els => els.map(e => e.dataset.name).sort()"
        )
        await legal.click()
        back_waited = await wait_card_names(page, expected_important)
        names_back = await page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]').evaluate_all(
            "els => els.map(e => e.dataset.name).sort()"
        )
        await important.click()
        await page.get_by_role("tab", name=re.compile(r"^Pages \(")).click()
        await page.locator('[data-testid="tag-page-grid"]').wait_for()
        studies = page.locator('button[data-tag="Studies"]')
        await studies.click()
        pages_waited = await wait_page_pairs(page, [list(p) for p in expected_studies_pages])
        page_pairs = await page.locator('[data-testid="tag-page-card"]').evaluate_all(
            "els => els.map(e => [e.dataset.docId, e.dataset.pageId]).sort()"
        )
        all_have_studies = await page.locator('[data-testid="tag-page-card"]').evaluate_all(
            "els => els.every(e => [...e.querySelectorAll('[data-tag]')].some(t => t.dataset.tag === 'Studies'))"
        )
        await studies.click()
        filter_ok = (
            important_waited
            and both_waited
            and back_waited
            and pages_waited
            and names_important == expected_important
            and names_both == expected_both
            and names_back == expected_important
            and len(expected_both) >= 1
            and page_pairs == [list(p) for p in expected_studies_pages]
            and len(expected_studies_pages) >= 1
            and all_have_studies
        )
        check(
            "tags.filter",
            filter_ok,
            f"waited={important_waited}/{both_waited}/{back_waited}/{pages_waited} important={names_important}/{expected_important} both={names_both}/{expected_both} back={names_back} pages={len(page_pairs)}/{len(expected_studies_pages)} all={all_have_studies}",
        )

        # --- tags.rename: rename everywhere in one tree update ---
        chip_a = page.locator(f'button[data-tag="{tag_a}"]')
        await chip_a.wait_for()
        await chip_a.click(button="right")
        menu = page.get_by_role("menu")
        await menu.wait_for()
        await menu.get_by_role("menuitem", name="Rename", exact=True).click()
        rename_dialog = page.get_by_role("dialog", name="Rename tag")
        await rename_dialog.wait_for()
        await rename_dialog.get_by_label("Tag name").fill(tag_b)
        await rename_dialog.get_by_role("button", name="Save", exact=True).click()
        await rename_dialog.wait_for(state="detached")
        await page.locator(f'button[data-tag="{tag_b}"]').first.wait_for()
        old_gone = await page.locator(f'button[data-tag="{tag_a}"]').count() == 0
        folder_renamed = await wait_entry_tags(page, folder_id, [tag_b])
        nb_renamed = await wait_entry_tags(page, nb_id, [tag_b])
        check(
            "tags.rename",
            bool(old_gone and folder_renamed and nb_renamed),
            f"old_gone={old_gone} folder={folder_renamed and folder_renamed.get('tags')} nb={nb_renamed and nb_renamed.get('tags')}",
        )

        # --- tags.delete: confirmation text "Yes, delete tag", removes everywhere ---
        chip_b = page.locator(f'button[data-tag="{tag_b}"]')
        await chip_b.wait_for()
        await chip_b.click(button="right")
        menu = page.get_by_role("menu")
        await menu.wait_for()
        await menu.get_by_role("menuitem", name="Delete", exact=True).click()
        confirm = page.get_by_role("dialog", name="Delete tag?")
        await confirm.wait_for()
        confirm_button = confirm.get_by_role("button", name="Yes, delete tag", exact=True)
        confirm_visible = await confirm_button.is_visible()
        await confirm.get_by_role("button", name="Cancel", exact=True).click()
        await confirm.wait_for(state="detached")
        still_there = await page.locator(f'button[data-tag="{tag_b}"]').count() == 1
        await chip_b.click(button="right")
        menu = page.get_by_role("menu")
        await menu.wait_for()
        await menu.get_by_role("menuitem", name="Delete", exact=True).click()
        confirm = page.get_by_role("dialog", name="Delete tag?")
        await confirm.wait_for()
        await confirm.get_by_role("button", name="Yes, delete tag", exact=True).click()
        await confirm.wait_for(state="detached")
        await page.locator(f'button[data-tag="{tag_b}"]').wait_for(state="detached")
        folder_empty = await wait_entry_tags(page, folder_id, [])
        nb_empty = await wait_entry_tags(page, nb_id, [])
        chip_gone = await page.locator(f'button[data-tag="{tag_b}"]').count() == 0
        check(
            "tags.delete",
            bool(confirm_visible and still_there and chip_gone and folder_empty and nb_empty),
            f"confirm={confirm_visible} cancel_kept={still_there} chip_gone={chip_gone} folder={folder_empty and folder_empty.get('tags')} nb={nb_empty and nb_empty.get('tags')}",
        )

        # Accessibility: chip context menu closes with Escape.
        first_chip = page.locator('[role="group"][aria-label="Tags"] button[data-tag]').first
        await first_chip.click(button="right")
        await page.get_by_role("menu").wait_for()
        await page.keyboard.press("Escape")
        esc_closed = await page.get_by_role("menu").count() == 0

        # Phone viewport: no horizontal overflow and menu stays inside.
        await page.set_viewport_size({"width": 390, "height": 844})
        await session.goto("/tags")
        await page.get_by_role("heading", level=1, name="Tags").wait_for()
        await page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]').first.wait_for()
        overflow = await page.evaluate("document.documentElement.scrollWidth <= window.innerWidth + 1")
        phone_boxes = await page.locator('[data-testid="tag-doc-grid"] [data-testid="tag-card"]').evaluate_all(
            "els => els.slice(0,3).map(e => { const r = e.getBoundingClientRect(); return {x:r.x,y:r.y,w:r.width}; })"
        )
        phone_two_cols = (
            len(phone_boxes) >= 2
            and abs(phone_boxes[0]["y"] - phone_boxes[1]["y"]) < 2
            and all(150 <= b["w"] <= 200 for b in phone_boxes[:2])
        )
        chip_phone = page.locator('[role="group"][aria-label="Tags"] button[data-tag]').first
        await chip_phone.click(button="right")
        phone_menu = page.get_by_role("menu")
        await phone_menu.wait_for()
        box = await phone_menu.bounding_box()
        menu_fits = box is not None and box["x"] >= 0 and box["x"] + box["width"] <= 391
        await page.keyboard.press("Escape")
        await page.set_viewport_size({"width": 1280, "height": 733})

        check(
            "tags.overview",
            overflow and phone_two_cols and menu_fits and esc_closed,
            f"overflow={overflow} cols={phone_two_cols} menu_fits={menu_fits} esc_closed={esc_closed} boxes={phone_boxes}",
        )

        check(
            "tags.overview",
            len(session.console_errors) == 0,
            f"console errors: {session.console_errors[:3]}",
        )

        # Cleanup created documents (tags disappear with them).
        for doc_id in reversed(created_ids):
            await api(page, f"/ui/api/documents/{doc_id}", "DELETE")
        created_ids.clear()
        if page_restore:
            doc_id, page_id, tags = page_restore
            await api(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/tags", "PUT", {"tags": tags})

    finish()


if __name__ == "__main__":
    asyncio.run(main())
