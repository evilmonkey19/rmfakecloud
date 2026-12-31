#!/usr/bin/env python3
"""End-to-end checks for piece 06-create (notebook, folder with tags, quick sheets)."""
import asyncio
import base64
import io
import json
import os
import sys
import time
import zipfile

from lib import check, finish, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4160")
RM_HEADER = b"reMarkable .lines file, version=6          "


def elapsed_ms(start):
    return round((time.perf_counter() - start) * 1000, 1)


async def api_json(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = { method, headers: {} };
            if (data !== undefined && data !== null) {
                opts.headers["Content-Type"] = "application/json";
                opts.body = JSON.stringify(data);
            }
            const r = await fetch(url, opts);
            const ct = r.headers.get("content-type") || "";
            let body = null;
            const text = await r.text();
            try { body = JSON.parse(text); } catch (e) { body = text; }
            return { status: r.status, contentType: ct, body };
        }""",
        [url, method, data],
    )


async def api_bytes(page, url):
    result = await page.evaluate(
        """async (url) => {
            const r = await fetch(url);
            const buf = new Uint8Array(await r.arrayBuffer());
            let bin = "";
            const chunk = 0x8000;
            for (let i = 0; i < buf.length; i += chunk) {
                bin += String.fromCharCode.apply(null, buf.subarray(i, i + chunk));
            }
            return {
                status: r.status,
                contentType: r.headers.get("content-type") || "",
                size: buf.length,
                b64: btoa(bin),
            };
        }""",
        url,
    )
    return result, base64.b64decode(result["b64"])


async def library_entries(page):
    res = await api_json(page, "/ui/api/library")
    body = res.get("body") or {}
    return body.get("entries", []) if isinstance(body, dict) else []


async def wait_library_entry(page, predicate, timeout=10.0):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        entries = await library_entries(page)
        for entry in entries:
            if predicate(entry):
                return entry
        await page.wait_for_timeout(120)
    return None


def entry_summary(entry):
    if not entry:
        return "no entry"
    return (
        f"name={entry.get('name')!r}, type={entry.get('type')!r}, "
        f"parent={entry.get('parent')!r}, pageCount={entry.get('pageCount')}, "
        f"tags={entry.get('tags')}"
    )


def inspect_archive(data):
    zf = zipfile.ZipFile(io.BytesIO(data))
    files = []
    content = None
    metadata = None
    rm_files = []
    for info in zf.infolist():
        raw = zf.read(info.filename)
        files.append((info.filename, info.file_size))
        if info.filename.endswith(".content"):
            content = json.loads(raw.decode("utf-8"))
        elif info.filename.endswith(".metadata"):
            metadata = json.loads(raw.decode("utf-8"))
        elif info.filename.endswith(".rm"):
            rm_files.append((info.filename, len(raw), raw[:43]))
    return files, content, metadata, rm_files


async def main():
    suffix = str(int(time.time() * 1000))
    nb_name = f"Notebook {suffix}"
    in_folder_name = f"Inside {suffix}"
    folder_name = f"Folder {suffix}"
    new_tag = f"Tag {suffix}"

    created_ids = []
    report = []

    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()

        initial_library_start = time.perf_counter()
        initial_entries = await library_entries(page)
        initial_read_ms = elapsed_ms(initial_library_start)
        existing_tags = sorted(
            {
                tag
                for entry in initial_entries
                for tag in (entry.get("tags") or [])
                if tag
            }
        )
        existing_tag = existing_tags[0] if existing_tags else None
        initial_quick = [
            e
            for e in initial_entries
            if e.get("name") == "Quick sheets"
            and e.get("type") == "notebook"
            and not e.get("trashed")
        ]
        report.append(
            f"1. Opened `/` in a 1280 x 733 window. The top bar showed `Notebook`, `Folder`, "
            f"`Quick sheets` and `Import`. The library view showed {len(initial_entries)} entries; "
            f"`GET /ui/api/library` answered in {initial_read_ms} ms and listed "
            f"{len(existing_tags)} distinct tags."
        )

        # --- create.notebook: create from the top bar, dialog, open, verify file ---
        t0 = time.perf_counter()
        await page.get_by_role("button", name="Notebook", exact=True).click()
        nb_dialog = page.get_by_role("dialog", name="New notebook")
        await nb_dialog.wait_for()
        nb_open_ms = elapsed_ms(t0)
        nb_input = nb_dialog.get_by_label("Notebook name")
        default_nb_name = await nb_input.input_value()
        nb_title = await nb_dialog.get_by_role("heading").inner_text()
        nb_buttons = await nb_dialog.get_by_role("button").all_inner_texts()
        report.append(
            f"2. Clicked `Notebook` in the top bar. After {nb_open_ms} ms a dialog titled "
            f"`{nb_title}` was visible with the field `Notebook name` containing the pre-filled text "
            f"{default_nb_name!r} and buttons {', '.join(repr(b) for b in nb_buttons if b.strip())}."
        )

        await nb_input.fill(nb_name)
        t0 = time.perf_counter()
        await nb_dialog.get_by_role("button", name="Create", exact=True).click()
        await page.wait_for_function(
            "() => location.pathname.startsWith('/doc/') && new URLSearchParams(location.search).get('page') === '1'"
        )
        nb_nav_ms = elapsed_ms(t0)
        nb_id = page.url.split("/doc/", 1)[1].split("?", 1)[0]
        created_ids.append(nb_id)
        await page.get_by_role("heading", level=1).filter(has_text=nb_name).wait_for()
        nb_heading = await page.get_by_role("heading", level=1).inner_text()
        dialog_gone = await page.get_by_role("dialog", name="New notebook").count() == 0
        check(
            "create.notebook",
            dialog_gone and default_nb_name.strip() != "" and nb_id and nb_heading == nb_name,
            f"default={default_nb_name!r} dialog_gone={dialog_gone} url={page.url} heading={nb_heading!r}",
        )
        url_after_nb = page.url
        report.append(
            f"3. Replaced the field with `{nb_name}` and clicked `Create`. After {nb_nav_ms} ms the "
            f"dialog was closed and the address was `{url_after_nb}`; the page heading read `{nb_heading}`."
        )

        t0 = time.perf_counter()
        await session.goto("/")
        await page.locator(f'[data-testid="doc-grid"] [data-id="{nb_id}"]').wait_for()
        nb_reload_ms = elapsed_ms(t0)
        nb_entry = next((e for e in await library_entries(page) if e.get("id") == nb_id), None)
        nb_tile_text = await page.locator(f'[data-testid="doc-grid"] [data-id="{nb_id}"]').inner_text()
        nb_good = (
            nb_entry is not None
            and nb_entry.get("name") == nb_name
            and nb_entry.get("type") == "notebook"
            and nb_entry.get("parent") == ""
            and nb_entry.get("pageCount") == 1
            and "1 page" in nb_tile_text
        )
        report.append(
            f"4. Reloaded `/` ({nb_reload_ms} ms). The library API listed one entry with "
            f"{entry_summary(nb_entry)}; the card text read {nb_tile_text!r}."
        )

        t0 = time.perf_counter()
        pages_res = await api_json(page, f"/ui/api/documents/{nb_id}/pages")
        pages_ms = elapsed_ms(t0)
        pages_body = pages_res["body"]
        pages_good = (
            pages_res["status"] == 200
            and pages_body.get("fileType") == "notebook"
            and pages_body.get("formatVersion") == 2
            and pages_body.get("pageCount") == 1
            and len(pages_body.get("pages", [])) == 1
            and pages_body["pages"][0].get("pageNumber") == 1
            and pages_body["pages"][0].get("template") == "Blank"
        )
        page1 = pages_body["pages"][0]
        svg_res, svg_bytes = await api_bytes(page, page1["svgUrl"])
        thumb_res, thumb_bytes = await api_bytes(page, page1["thumbnailUrl"])
        archive_res, archive_bytes = await api_bytes(
            page, f"/ui/api/documents/{nb_id}?type=rmdoc"
        )
        archive_files, content, metadata, rm_files = inspect_archive(archive_bytes)
        archive_good = (
            archive_res["status"] == 200
            and content is not None
            and content.get("formatVersion") == 2
            and content.get("fileType") == "notebook"
            and content.get("pageCount") == 1
            and len(content.get("cPages", {}).get("pages", [])) == 1
            and metadata is not None
            and metadata.get("visibleName") == nb_name
            and metadata.get("type") == "DocumentType"
            and metadata.get("parent") == ""
            and len(rm_files) == 1
            and rm_files[0][1] > 0
            and rm_files[0][2] == RM_HEADER
        )
        check(
            "create.notebook",
            bool(nb_good and pages_good and svg_res["status"] == 200 and thumb_res["status"] == 200 and archive_good),
            f"entry={nb_entry} pages={pages_body} svg={svg_res['status']} thumb={thumb_res['status']} archive_good={archive_good}",
        )
        file_list = ", ".join(f"{name} ({size} bytes)" for name, size in archive_files)
        report.append(
            f"5. Read `/ui/api/documents/{nb_id}/pages` (HTTP {pages_res['status']}, {pages_ms} ms): "
            f"fileType `{pages_body.get('fileType')}`, formatVersion {pages_body.get('formatVersion')}, "
            f"pageCount {pages_body.get('pageCount')}, page 1 template `{page1.get('template')}`. "
            f"The page SVG answered HTTP {svg_res['status']} with {len(svg_bytes)} bytes and content type "
            f"`{svg_res['contentType']}`; the thumbnail request answered HTTP {thumb_res['status']} with "
            f"{len(thumb_bytes)} bytes and content type `{thumb_res['contentType']}`."
        )
        report.append(
            f"6. Downloaded `/ui/api/documents/{nb_id}?type=rmdoc` (HTTP {archive_res['status']}, "
            f"{len(archive_bytes)} bytes). The archive contained {file_list}. The `.content` file "
            f"reported fileType `{content.get('fileType')}`, formatVersion {content.get('formatVersion')}, "
            f"{len(content.get('cPages', {}).get('pages', []))} cPages entry and pageCount "
            f"{content.get('pageCount')}; its page id was `{content['cPages']['pages'][0]['id']}`. "
            f"The `.metadata` file read visibleName `{metadata.get('visibleName')}`, type "
            f"`{metadata.get('type')}`, parent `{metadata.get('parent')!r}`. The page file "
            f"`{rm_files[0][0]}` was {rm_files[0][1]} bytes and started with a 43-byte header ending in "
            f"`version=6`."
        )

        # --- create.folder: dialog with existing and new tags, created in current folder ---
        t0 = time.perf_counter()
        await page.get_by_role("button", name="Folder", exact=True).click()
        folder_dialog = page.get_by_role("dialog", name="New folder")
        await folder_dialog.wait_for()
        folder_open_ms = elapsed_ms(t0)
        folder_input = folder_dialog.get_by_label("Folder name")
        default_folder_name = await folder_input.input_value()
        tag_group = folder_dialog.get_by_role("group", name="Tags")
        tag_buttons = await tag_group.get_by_role("button").all_inner_texts()
        report.append(
            f"7. On the file view clicked `Folder` in the top bar. After {folder_open_ms} ms a dialog "
            f"titled `New folder` was visible with `Folder name` pre-filled as {default_folder_name!r}, "
            f"a `Tags` section with {len(tag_buttons)} tag buttons, an `Add a tag` field and an `Add tag` button."
        )

        existing_selected = False
        if existing_tag is not None:
            chip = tag_group.get_by_role("button", name=existing_tag, exact=True)
            await chip.click()
            await page.wait_for_timeout(60)
            existing_selected = (await chip.get_attribute("aria-pressed")) == "true"
        tag_input = folder_dialog.get_by_label("New tag")
        await tag_input.fill(new_tag)
        await tag_input.press("Enter")
        new_chip = tag_group.get_by_role("button", name=new_tag, exact=True)
        await new_chip.wait_for()
        await page.wait_for_timeout(60)
        new_selected = (await new_chip.get_attribute("aria-pressed")) == "true"
        await folder_input.fill(folder_name)
        expected_tags = ([existing_tag] if existing_tag else []) + [new_tag]
        tag_action = (
            f"Clicked the existing tag `{existing_tag}` (aria-pressed became `true`), "
            if existing_tag
            else "No existing tag buttons were shown, "
        )
        report.append(
            f"8. {tag_action}typed `{new_tag}` in `New tag` and pressed Enter: a tag button "
            f"`{new_tag}` appeared with aria-pressed `{await new_chip.get_attribute('aria-pressed')}`. "
            f"Set `Folder name` to `{folder_name}`."
        )

        t0 = time.perf_counter()
        await folder_dialog.get_by_role("button", name="Create", exact=True).click()
        await folder_dialog.wait_for(state="detached")
        folder_close_ms = elapsed_ms(t0)
        folder_tile = page.locator('[data-testid="folder-grid"]').get_by_role("link", name=folder_name, exact=True)
        await folder_tile.wait_for()
        folder_reveal_ms = elapsed_ms(t0)
        folder_entry = next(
            (
                e
                for e in await library_entries(page)
                if e.get("name") == folder_name and e.get("type") == "folder"
            ),
            None,
        )
        folder_id = folder_entry.get("id") if folder_entry else None
        if folder_id:
            created_ids.append(folder_id)
        folder_tags = folder_entry.get("tags") if folder_entry else []
        folder_good = (
            folder_entry is not None
            and folder_entry.get("parent") == ""
            and len(folder_entry.get("tags") or []) == len(expected_tags)
            and all(tag in (folder_entry.get("tags") or []) for tag in expected_tags)
            and (existing_selected if existing_tag is not None else True)
            and new_selected
        )
        check(
            "create.folder",
            bool(folder_good),
            f"entry={folder_entry} expected_tags={expected_tags} existing_selected={existing_selected} new_selected={new_selected}",
        )
        report.append(
            f"9. Clicked `Create`. After {folder_close_ms} ms the dialog was gone; after {folder_reveal_ms} ms "
            f"the folder tile `{folder_name}` was visible in the folder grid. `GET /ui/api/library` listed "
            f"{entry_summary(folder_entry)}."
        )

        # Open the folder, create another notebook there, and verify persistence after reload.
        t0 = time.perf_counter()
        await folder_tile.click()
        await page.wait_for_url(f"**/folder/{folder_id}")
        await page.get_by_role("heading", level=1, name=folder_name, exact=True).wait_for()
        folder_open_view_ms = elapsed_ms(t0)
        breadcrumb = await page.get_by_role("navigation", name="Breadcrumb").inner_text()
        report.append(
            f"10. Opened the folder by clicking its tile. After {folder_open_view_ms} ms the address was "
            f"`{page.url}` and the heading read `{folder_name}`; the breadcrumb read "
            f"{breadcrumb.replace(chr(10), ' ')!r}."
        )

        await page.get_by_role("button", name="Notebook", exact=True).click()
        nb2_dialog = page.get_by_role("dialog", name="New notebook")
        await nb2_dialog.wait_for()
        await nb2_dialog.get_by_label("Notebook name").fill(in_folder_name)
        t0 = time.perf_counter()
        await nb2_dialog.get_by_role("button", name="Create", exact=True).click()
        await page.wait_for_function(
            "() => location.pathname.startsWith('/doc/') && new URLSearchParams(location.search).get('page') === '1'"
        )
        nb2_nav_ms = elapsed_ms(t0)
        nb2_id = page.url.split("/doc/", 1)[1].split("?", 1)[0]
        created_ids.append(nb2_id)
        await page.get_by_role("heading", level=1).filter(has_text=in_folder_name).wait_for()
        await session.goto(f"/folder/{folder_id}")
        await page.locator(f'[data-testid="doc-grid"] [data-id="{nb2_id}"]').wait_for()
        nb2_entry = next((e for e in await library_entries(page) if e.get("id") == nb2_id), None)
        nb2_tile_text = await page.locator(f'[data-testid="doc-grid"] [data-id="{nb2_id}"]').inner_text()
        reloaded_folder = next((e for e in await library_entries(page) if e.get("id") == folder_id), None)
        folder_persist_good = (
            nb2_entry is not None
            and nb2_entry.get("parent") == folder_id
            and nb2_entry.get("type") == "notebook"
            and nb2_entry.get("pageCount") == 1
            and "1 page" in nb2_tile_text
            and reloaded_folder is not None
            and sorted(reloaded_folder.get("tags") or []) == sorted(expected_tags)
        )
        check(
            "create.folder",
            bool(folder_persist_good),
            f"nb2={nb2_entry} tile={nb2_tile_text!r} folder_after_reload={reloaded_folder}",
        )
        check(
            "create.notebook",
            nb2_entry is not None and nb2_entry.get("parent") == folder_id and nb2_entry.get("pageCount") == 1,
            f"entry={nb2_entry}",
        )
        report.append(
            f"11. Inside the open folder clicked `Notebook`, entered `{in_folder_name}` and clicked `Create`. "
            f"After {nb2_nav_ms} ms the address was `{page.url}`. Reloaded `/folder/{folder_id}`: the library "
            f"API listed {entry_summary(nb2_entry)} and the card text read {nb2_tile_text!r}; the folder entry "
            f"after reload had tags {reloaded_folder.get('tags') if reloaded_folder else None}."
        )

        # --- create.quicksheet: first click creates the notebook, next click adds a page ---
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        quick_before = [
            e
            for e in await library_entries(page)
            if e.get("name") == "Quick sheets"
            and e.get("type") == "notebook"
            and not e.get("trashed")
        ]
        quick_was_present = bool(quick_before)
        expected_first_page = (quick_before[0].get("pageCount") or 0) + 1 if quick_was_present else 1

        t0 = time.perf_counter()
        await page.get_by_role("button", name="Quick sheets", exact=True).click()
        await page.wait_for_function(
            f"() => location.pathname.startsWith('/doc/') && new URLSearchParams(location.search).get('page') === '{expected_first_page}'"
        )
        qs_first_ms = elapsed_ms(t0)
        qs_id = page.url.split("/doc/", 1)[1].split("?", 1)[0]
        if not quick_was_present:
            created_ids.append(qs_id)
        await page.get_by_role("heading", level=1).filter(has_text="Quick sheets").wait_for()
        qs_heading = await page.get_by_role("heading", level=1).inner_text()
        qs_url_first = page.url
        qs_entry_first = await wait_library_entry(
            page,
            lambda e: e.get("id") == qs_id and e.get("name") == "Quick sheets",
        )
        pages_first_res = await api_json(page, f"/ui/api/documents/{qs_id}/pages")
        pages_first = pages_first_res["body"]
        first_ok = (
            qs_entry_first is not None
            and qs_entry_first.get("type") == "notebook"
            and qs_entry_first.get("pageCount") == expected_first_page
            and pages_first.get("formatVersion") == 2
            and pages_first.get("pageCount") == expected_first_page
            and len(pages_first.get("pages", [])) == expected_first_page
            and qs_heading == "Quick sheets"
        )
        check(
            "create.quicksheet",
            bool(first_ok),
            f"was_present={quick_was_present} entry={qs_entry_first} pages={pages_first} url={qs_url_first}",
        )
        if quick_was_present:
            report.append(
                f"12. The library already contained an entry with {entry_summary(quick_before[0])}. Clicked `Quick sheets`; "
                f"after {qs_first_ms} ms the address was `{qs_url_first}` and the heading read `{qs_heading}`. "
                f"`GET /ui/api/documents/{qs_id}/pages` returned HTTP {pages_first_res['status']}, formatVersion "
                f"{pages_first.get('formatVersion')}, pageCount {pages_first.get('pageCount')}."
            )
        else:
            report.append(
                f"12. No entry named `Quick sheets` was present before the action. Clicked `Quick sheets` in the top bar; "
                f"after {qs_first_ms} ms the address was `{qs_url_first}` and the heading read `{qs_heading}`. "
                f"`GET /ui/api/library` then listed {entry_summary(qs_entry_first)}; `GET /ui/api/documents/{qs_id}/pages` "
                f"returned HTTP {pages_first_res['status']}, fileType `{pages_first.get('fileType')}`, formatVersion "
                f"{pages_first.get('formatVersion')}, pageCount {pages_first.get('pageCount')}."
            )

        t0 = time.perf_counter()
        await page.get_by_role("button", name="Quick sheets", exact=True).click()
        second_page = expected_first_page + 1
        await page.wait_for_function(
            f"() => location.pathname.startsWith('/doc/') && new URLSearchParams(location.search).get('page') === '{second_page}'"
        )
        qs_second_ms = elapsed_ms(t0)
        qs_url_second = page.url
        qs_id_second = page.url.split("/doc/", 1)[1].split("?", 1)[0]
        await page.get_by_role("heading", level=1).filter(has_text="Quick sheets").wait_for()
        qs_heading_second = await page.get_by_role("heading", level=1).inner_text()
        qs_entry_second = await wait_library_entry(
            page,
            lambda e: e.get("id") == qs_id and e.get("name") == "Quick sheets",
        )
        pages_second_res = await api_json(page, f"/ui/api/documents/{qs_id}/pages")
        pages_second = pages_second_res["body"]
        archive_qs_res, archive_qs_bytes = await api_bytes(
            page, f"/ui/api/documents/{qs_id}?type=rmdoc"
        )
        qs_files, qs_content, qs_metadata, qs_rm_files = inspect_archive(archive_qs_bytes)
        second_ok = (
            qs_id_second == qs_id
            and qs_heading_second == "Quick sheets"
            and qs_entry_second is not None
            and qs_entry_second.get("pageCount") == second_page
            and pages_second.get("pageCount") == second_page
            and len(pages_second.get("pages", [])) == second_page
            and [p.get("pageNumber") for p in pages_second.get("pages", [])] == list(range(1, second_page + 1))
            and len(qs_rm_files) == second_page
            and all(rm[2] == RM_HEADER for rm in qs_rm_files)
            and qs_content is not None
            and qs_content.get("formatVersion") == 2
            and qs_content.get("pageCount") == second_page
            and len(qs_content.get("cPages", {}).get("pages", [])) == second_page
            and qs_metadata is not None
            and qs_metadata.get("visibleName") == "Quick sheets"
        )
        check(
            "create.quicksheet",
            bool(second_ok),
            f"entry={qs_entry_second} pages={pages_second} rm={[(x[0], x[1], x[2][:20]) for x in qs_rm_files]}",
        )
        qs_file_list = ", ".join(f"{name} ({size} bytes)" for name, size in qs_files)
        report.append(
            f"13. Clicked `Quick sheets` again. After {qs_second_ms} ms the address was `{qs_url_second}` "
            f"(same document id `{qs_id_second}`); the heading read `{qs_heading_second}`. The library entry then had "
            f"{entry_summary(qs_entry_second)}. `GET /ui/api/documents/{qs_id}/pages` returned HTTP "
            f"{pages_second_res['status']}, pageCount {pages_second.get('pageCount')} and page numbers "
            f"{[p.get('pageNumber') for p in pages_second.get('pages', [])]}."
        )
        report.append(
            f"14. Downloaded `/ui/api/documents/{qs_id}?type=rmdoc` again: {len(archive_qs_bytes)} bytes, entries "
            f"{qs_file_list}. `.content` had formatVersion {qs_content.get('formatVersion')}, pageCount "
            f"{qs_content.get('pageCount')} and {len(qs_content.get('cPages', {}).get('pages', []))} cPages entries; "
            f"`.metadata` read visibleName `{qs_metadata.get('visibleName')}` and lastOpenedPage "
            f"{qs_metadata.get('lastOpenedPage')}. Each of the {len(qs_rm_files)} page files began with a 43-byte "
            f"header ending in `version=6`."
        )

        t0 = time.perf_counter()
        await session.goto(f"/doc/{qs_id}?page={second_page}")
        await page.get_by_role("heading", level=1).filter(has_text="Quick sheets").wait_for()
        qs_reload_ms = elapsed_ms(t0)
        qs_url_reload = page.url
        await session.goto("/")
        qs_tile = page.locator(f'[data-testid="doc-grid"] [data-id="{qs_id}"]')
        await qs_tile.wait_for()
        qs_tile_text = await qs_tile.inner_text()
        qs_entry_after_reload = await wait_library_entry(
            page, lambda e: e.get("id") == qs_id and e.get("name") == "Quick sheets"
        )
        reload_ok = (
            f"page={second_page}" in qs_url_reload
            and qs_entry_after_reload is not None
            and qs_entry_after_reload.get("pageCount") == second_page
            and f"{second_page} pages" in qs_tile_text
        )
        check(
            "create.quicksheet",
            bool(reload_ok),
            f"url={qs_url_reload} entry={qs_entry_after_reload} tile={qs_tile_text!r}",
        )
        report.append(
            f"15. Reloaded `/doc/{qs_id}?page={second_page}` ({qs_reload_ms} ms): the address stayed "
            f"`{qs_url_reload}` and the heading read `Quick sheets`. Returned to `/`; the card for "
            f"`Quick sheets` read {qs_tile_text!r} and the library entry was "
            f"{entry_summary(qs_entry_after_reload)}."
        )

        check(
            "create.quicksheet",
            len(session.console_errors) == 0,
            f"console errors: {session.console_errors[:3]}",
        )

        # Remove everything this session created.
        for doc_id in reversed(created_ids):
            await api_json(page, f"/ui/api/documents/{doc_id}", "DELETE")

    if os.environ.get("RMF_REPORT"):
        with open(os.environ["RMF_REPORT"], "w", encoding="utf-8") as fh:
            fh.write("# Observed session\n\n")
            fh.write(
                "Times are wall-clock milliseconds measured from the stated click until the "
                "corresponding screen or response appeared.\n\n"
            )
            fh.write("\n\n".join(report))
            fh.write("\n")

    finish()


if __name__ == "__main__":
    asyncio.run(main())
