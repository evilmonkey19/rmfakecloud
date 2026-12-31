#!/usr/bin/env python3
"""End-to-end checks for piece 03-myfiles (official library view)."""
import asyncio
import os
import sys

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")
TYPE_ORDER = {"folder": 0, "notebook": 1, "pdf": 2, "epub": 3}


def expected_order(entries, field, direction):
    def name_key(e):
        return (e["name"].casefold(), e["id"])

    def sort_key(e):
        if field == "name":
            return (e["name"].casefold(), e["id"])
        if field == "size":
            return (e.get("size", 0), e["name"].casefold(), e["id"])
        if field == "type":
            return (TYPE_ORDER.get(e.get("type"), 9),)
        if field == "created":
            return (e.get("created", 0), e["name"].casefold(), e["id"])
        if field == "modified":
            return (e.get("modified", 0), e["name"].casefold(), e["id"])
        return (e.get("opened", 0), e["name"].casefold(), e["id"])

    reverse = direction == "desc"
    if field == "type":
        # Type order is reversed, but names inside a type stay ascending.
        result = []
        for t in sorted({e["type"] for e in entries}, key=lambda t: TYPE_ORDER.get(t, 9), reverse=reverse):
            result.extend(sorted([e for e in entries if e["type"] == t], key=name_key))
        return [e["name"] for e in result]
    return [e["name"] for e in sorted(entries, key=sort_key, reverse=reverse)]


async def api_library(page):
    return await page.evaluate(
        """async () => (await (await fetch('/ui/api/library')).json())"""
    )


async def doc_names(page):
    rows = page.locator('[data-testid="doc-grid"] [data-type]:not([data-type="folder"])')
    return await rows.evaluate_all("els => els.map(e => e.dataset.name)")


async def list_doc_names(page):
    rows = page.locator('[data-testid="file-list"] [data-type]:not([data-type="folder"])')
    return await rows.evaluate_all("els => els.map(e => e.dataset.name)")


async def open_sort_menu(page):
    await page.get_by_role("button", name="Sort and view").click()
    await page.get_by_role("menu", name="Sort and view").wait_for()


async def choose_sort_field(page, label):
    await open_sort_menu(page)
    await page.get_by_role("menuitemradio", name=label, exact=True).click()


async def choose_direction(page, label):
    await open_sort_menu(page)
    await page.get_by_role("menuitemradio", name=label, exact=True).click()


async def main():
    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/")

        library = await api_library(page)
        entries = library.get("entries", [])
        root_folders = sorted(
            [e for e in entries if not e.get("trashed") and e.get("parent", "") == "" and e["type"] == "folder"],
            key=lambda e: e["name"],
        )
        root_docs = [e for e in entries if not e.get("trashed") and e.get("parent", "") == "" and e["type"] != "folder"]

        # --- files.grid ---
        await page.locator('[data-testid="folder-grid"] [data-name="Articles"]').wait_for()
        await page.locator('[data-testid="doc-grid"] [data-name="Design process"]').wait_for()

        folder_tiles = page.locator('[data-testid="folder-grid"] [data-type="folder"]')
        folder_boxes = await folder_tiles.evaluate_all(
            "els => els.slice(0,6).map(e => { const r = e.getBoundingClientRect(); return {x:r.x,y:r.y,w:r.width,h:r.height}; })"
        )
        same_row = len({round(b["y"]) for b in folder_boxes}) == 1
        x_sorted = sorted(round(b["x"]) for b in folder_boxes)
        gaps = [x_sorted[i + 1] - x_sorted[i] - folder_boxes[0]["w"] for i in range(len(x_sorted) - 1)]
        folder_geometry = (
            len(folder_boxes) == 6
            and same_row
            and all(148 <= b["w"] <= 156 for b in folder_boxes)
            and all(34 <= b["h"] <= 38 for b in folder_boxes)
            and all(13 <= g <= 17 for g in gaps)
        )

        card_boxes = await page.locator('[data-testid="doc-grid"] [data-type]:not([data-type="folder"])').evaluate_all(
            "els => els.slice(0,6).map(e => { const r = e.getBoundingClientRect(); const t = e.querySelector('a, [class*=thumb]') || e; const tr = t.getBoundingClientRect(); return {x:r.x,y:r.y,w:r.width,thumbW:tr.width,thumbH:tr.height}; })"
        )
        card_same_row = len({round(b["y"]) for b in card_boxes}) == 1
        cx = sorted(round(b["x"]) for b in card_boxes)
        cgaps = [cx[i + 1] - cx[i] - card_boxes[0]["w"] for i in range(len(cx) - 1)]
        card_geometry = (
            len(card_boxes) == 6
            and card_same_row
            and all(148 <= b["w"] <= 156 for b in card_boxes)
            and all(13 <= g <= 17 for g in cgaps)
        )

        # Folder tiles come before the document grid.
        fbox = await folder_tiles.first.bounding_box()
        dbox = await page.locator('[data-testid="doc-grid"]').bounding_box()
        folders_first = fbox is not None and dbox is not None and fbox["y"] < dbox["y"]

        async def caption(name):
            card = page.locator(f'[data-testid="doc-grid"] [data-name="{name}"]')
            return await card.inner_text()

        caps = {
            "Design process": await caption("Design process"),
            "To-dos": await caption("To-dos"),
            "Coverage report": await caption("Coverage report"),
            "eBook": await caption("eBook"),
        }
        captions_ok = (
            "17 pages" in caps["Design process"]
            and "63 pages" in caps["To-dos"]
            and "Page 12 of 67" in caps["Coverage report"]
            and "83% Read" in caps["eBook"]
        )
        stars = await page.locator('[data-testid="doc-grid"] [data-name="eBook"] [aria-label="Favorite"]').count()
        no_star = await page.locator('[data-testid="doc-grid"] [data-name="Design process"] [aria-label="Favorite"]').count()
        stars_ok = stars == 1 and no_star == 0

        # Thumbnails: notebook SVG image, PDF/EPUB rendered page canvas.
        await page.wait_for_function(
            """() => {
              const grid = document.querySelector('[data-testid="doc-grid"]');
              if (!grid) return false;
              const imgs = [...grid.querySelectorAll('img')];
              const rendered = imgs.filter(i => i.complete && i.naturalWidth > 0);
              return imgs.length >= 6 && rendered.length >= 5;
            }""",
            timeout=15000,
        )
        thumbs_ok = True

        # API fields and warm cache timing.
        api_info = await page.evaluate(
            """async () => {
              const t0 = performance.now();
              const r1 = await fetch('/ui/api/library');
              const d1 = await r1.json();
              const t1 = performance.now();
              const r2 = await fetch('/ui/api/library');
              const d2 = await r2.json();
              const t2 = performance.now();
              const required = ['id','parent','name','type','pinned','tags','pageCount','lastOpenedPage','created','modified','opened','size','trashed','thumbnailVersion'];
              const allFields = d1.entries.every(e => required.every(k => k in e));
              const docsHaveThumb = d1.entries.filter(e => e.type !== 'folder').every(e => e.thumbnailVersion);
              const folderTags = d1.entries.filter(e => e.type === 'folder').every(e => Array.isArray(e.tags));
              return {count: d1.entries.length, equal: d1.entries.length === d2.entries.length,
                warmMs: t2 - t1, allFields, docsHaveThumb, folderTags};
            }"""
        )
        check(
            "files.grid",
            folder_geometry and card_geometry and folders_first and captions_ok and stars_ok and thumbs_ok,
            f"folder={folder_geometry} card={card_geometry} first={folders_first} captions={captions_ok} stars={stars_ok}",
        )
        check(
            "files.grid",
            api_info["count"] >= 20
            and api_info["equal"]
            and api_info["warmMs"] < 200
            and api_info["allFields"]
            and api_info["docsHaveThumb"]
            and api_info["folderTags"],
            f"api={api_info}",
        )

        # --- files.open_folder ---
        articles = next(e for e in root_folders if e["name"] == "Articles")
        articles_children = [e for e in entries if e.get("parent") == articles["id"] and not e.get("trashed")]
        await page.locator(f'[data-testid="folder-grid"] [data-id="{articles["id"]}"]').click()
        await page.wait_for_url(f"**/folder/{articles['id']}")
        await page.get_by_role("heading", level=1, name="Articles").wait_for()
        folder_names = await page.locator('[data-testid="doc-grid"] [data-type]:not([data-type="folder"])').evaluate_all(
            "els => els.map(e => e.dataset.name)"
        )
        open_ok = (
            page.url.endswith(f"/folder/{articles['id']}")
            and sorted(folder_names) == sorted(e["name"] for e in articles_children)
            and await page.get_by_role("navigation", name="Breadcrumb").is_visible()
            and await page.get_by_role("link", name="Back").is_visible()
        )
        await page.go_back()
        await page.wait_for_url("**/")
        await page.get_by_role("heading", level=1, name="My files").wait_for()
        back_ok = await page.locator('[data-testid="folder-grid"]').is_visible()
        # Deep link to a folder and the breadcrumb back to root.
        await session.goto(f"/folder/{articles['id']}")
        await page.get_by_role("heading", level=1, name="Articles").wait_for()
        deep_ok = await page.get_by_role("link", name="Back").is_visible()
        await page.get_by_role("navigation", name="Breadcrumb").get_by_role("link", name="My files").click()
        await page.wait_for_url("**/")
        breadcrumb_ok = await page.get_by_role("heading", level=1, name="My files").is_visible()
        dev = next(e for e in root_folders if e["name"] == "Development")
        await session.goto(f"/folder/{dev['id']}")
        await page.get_by_role("heading", level=1, name="Development").wait_for()
        empty_folder_ok = await page.get_by_text("This folder is empty").is_visible()
        check(
            "files.open_folder",
            open_ok and back_ok and deep_ok and breadcrumb_ok and empty_folder_ok,
            f"open={open_ok} back={back_ok} deep={deep_ok} crumb={breadcrumb_ok} empty={empty_folder_ok}",
        )

        # --- files.filter ---
        filters = {
            "Notebooks": ("/filter/notebooks", "Notebooks", lambda e: e["type"] == "notebook"),
            "PDFs": ("/filter/pdfs", "PDFs", lambda e: e["type"] == "pdf"),
            "Ebooks": ("/filter/ebooks", "Ebooks", lambda e: e["type"] == "epub"),
            "Favorites": ("/filter/favorites", "Favorites", lambda e: e.get("pinned")),
        }
        filter_results = {}
        for label, (path, title, pred) in filters.items():
            await page.locator("#app-sidebar").get_by_role("link", name=label, exact=True).click()
            await page.wait_for_url(f"**{path}")
            await page.get_by_role("heading", level=1, name=title).wait_for()
            await page.locator('[data-testid="doc-grid"] [data-type]').first.wait_for()
            dom = await page.locator('[data-testid="doc-grid"] [data-type]').evaluate_all(
                "els => els.map(e => ({name:e.dataset.name, type:e.dataset.type}))"
            )
            expected = sorted(
                e["name"] for e in entries if not e.get("trashed") and pred(e)
            )
            flat_ok = await page.locator('[data-testid="folder-grid"]').count() == 0
            if label == "Favorites":
                only_docs = all(d["type"] != "folder" for d in dom)
            else:
                only_docs = all(d["type"] == next(e["type"] for e in entries if e["name"] == d["name"]) for d in dom)
            filter_results[label] = (
                sorted(d["name"] for d in dom) == expected
                and flat_ok
                and len(dom) == len(expected)
                and only_docs
                and (label != "Notebooks" or "Project handover" in [d["name"] for d in dom])
            )
        check("files.filter", all(filter_results.values()), f"{filter_results}")

        # --- files.sort ---
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        default_order = await doc_names(page)
        default_ok = default_order == expected_order(root_docs, "opened", "desc")

        await open_sort_menu(page)
        menu_text = await page.get_by_role("menu", name="Sort and view").inner_text()
        menu_labels = ["Last opened", "Last modified", "Date created", "Alphabetical", "File size", "File type", "Ascending", "Descending", "Grid view", "List view"]
        menu_ok = all(label in menu_text for label in menu_labels)
        await page.keyboard.press("Escape")
        try:
            await page.get_by_role("menu", name="Sort and view").wait_for(state="detached", timeout=10000)
            esc_ok = True
        except Exception:
            esc_ok = False

        fields = [
            ("Last opened", "opened", "desc"),
            ("Last modified", "modified", "desc"),
            ("Date created", "created", "desc"),
            ("Alphabetical", "name", "asc"),
            ("File size", "size", "desc"),
            ("File type", "type", "asc"),
        ]
        field_results = {}
        for label, field, direction in fields:
            await choose_sort_field(page, label)
            await page.wait_for_timeout(80)
            actual = await doc_names(page)
            expected = expected_order(root_docs, field, direction)
            field_results[label] = actual == expected

        # Both directions on a field, and direction remembered after reload.
        await choose_sort_field(page, "Alphabetical")
        await choose_direction(page, "Descending")
        await page.wait_for_timeout(80)
        alpha_desc_ok = await doc_names(page) == expected_order(root_docs, "name", "desc")
        await page.reload()
        await page.wait_for_load_state("networkidle")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        remembered_sort_ok = (
            await page.get_by_role("button", name="Sort and view").inner_text() == "Alphabetical"
            and await doc_names(page) == expected_order(root_docs, "name", "desc")
        )
        await choose_sort_field(page, "Last opened")
        await choose_direction(page, "Ascending")
        await page.wait_for_timeout(80)
        alpha_asc_opened = await doc_names(page) == expected_order(root_docs, "opened", "asc")
        await choose_direction(page, "Descending")
        await page.wait_for_timeout(80)
        restored = await doc_names(page) == expected_order(root_docs, "opened", "desc")
        check(
            "files.sort",
            default_ok and menu_ok and esc_ok and all(field_results.values()) and alpha_desc_ok and remembered_sort_ok and alpha_asc_opened and restored,
            f"default={default_ok} menu={menu_ok} esc={esc_ok} fields={field_results} desc={alpha_desc_ok} remembered={remembered_sort_ok} asc={alpha_asc_opened} restored={restored}",
        )

        # --- files.view ---
        await open_sort_menu(page)
        await page.get_by_role("menuitemradio", name="List view", exact=True).click()
        await page.locator('[data-testid="file-list"]').wait_for()
        list_names = await list_doc_names(page)
        list_ok = (
            await page.locator('[data-testid="doc-grid"]').count() == 0
            and list_names == expected_order(root_docs, "opened", "desc")
            and await page.locator('[data-testid="file-list"] [data-type="folder"]').count() == len(root_folders)
        )
        await page.reload()
        await page.wait_for_load_state("networkidle")
        await page.locator('[data-testid="file-list"]').wait_for()
        remembered_list_ok = await page.locator('[data-testid="doc-grid"]').count() == 0
        await open_sort_menu(page)
        await page.get_by_role("menuitemradio", name="Grid view", exact=True).click()
        await page.locator('[data-testid="doc-grid"]').wait_for()
        await page.reload()
        await page.wait_for_load_state("networkidle")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        remembered_grid_ok = await page.locator('[data-testid="file-list"]').count() == 0
        check(
            "files.view",
            list_ok and remembered_list_ok and remembered_grid_ok,
            f"list={list_ok} remembered_list={remembered_list_ok} remembered_grid={remembered_grid_ok}",
        )

        # Phone viewport: grid must fit without horizontal overflow and 2 columns.
        await page.set_viewport_size({"width": 390, "height": 844})
        await session.goto("/")
        await page.locator('[data-testid="folder-grid"] [data-type="folder"]').first.wait_for()
        overflow = await page.evaluate("document.documentElement.scrollWidth <= window.innerWidth + 1")
        phone_boxes = await page.locator('[data-testid="folder-grid"] [data-type="folder"]').evaluate_all(
            "els => els.slice(0,3).map(e => { const r = e.getBoundingClientRect(); return {x:r.x,y:r.y,w:r.width}; })"
        )
        phone_two_cols = (
            len(phone_boxes) == 3
            and abs(phone_boxes[0]["y"] - phone_boxes[1]["y"]) < 2
            and phone_boxes[2]["y"] > phone_boxes[0]["y"] + 10
        )
        await open_sort_menu(page)
        mbox = await page.get_by_role("menu", name="Sort and view").bounding_box()
        menu_fits = mbox is not None and mbox["x"] >= 0 and mbox["x"] + mbox["width"] <= 391
        await page.keyboard.press("Escape")
        await page.set_viewport_size({"width": 1280, "height": 733})
        check(
            "files.grid",
            overflow and phone_two_cols and menu_fits,
            f"overflow={overflow} cols={phone_two_cols} menu_fits={menu_fits} boxes={phone_boxes}",
        )

        # Restore default preferences (fresh contexts are isolated, but be clean).
        await page.evaluate(
            """() => { localStorage.removeItem('rm.library.sort'); localStorage.removeItem('rm.library.view'); }"""
        )
        check(
            "files.grid",
            len(session.console_errors) == 0,
            f"console errors: {session.console_errors[:3]}",
        )

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
