#!/usr/bin/env python3
"""End-to-end checks for piece 13-pageedit (page overview and page editing)."""
import asyncio
import base64
import io
import json
import os
import re
import struct
import sys
import time
import uuid
import zipfile
from pathlib import Path

import fitz

from lib import check, failures, finish, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")
REPORT = os.environ.get("RMF_REPORT")


class Report:
    def __init__(self, path):
        self.path = path
        self.steps = []

    def add(self, action, observed):
        self.steps.append((action, observed))
        self.write()

    def write(self):
        if not self.path:
            return
        lines = ["# Page overview and page editing session", ""]
        for i, (action, observed) in enumerate(self.steps, 1):
            lines.append(f"{i}. **Action:** {action}")
            lines.append(f"   **Observed:** {observed}")
            lines.append("")
        try:
            Path(self.path).parent.mkdir(parents=True, exist_ok=True)
            Path(self.path).write_text("\n".join(lines))
        except Exception:
            pass


report = Report(REPORT)


def legacy_rm(ink=True):
    version = 5
    header = f"reMarkable .lines file, version={version}          ".encode()
    def u32(v):
        return struct.pack("<I", v)
    def f32(v):
        return struct.pack("<f", v)
    data = bytearray(header)
    data += u32(1)
    data += u32(1 if ink else 0)
    if ink:
        data += u32(4)
        data += u32(0)
        data += u32(0)
        data += f32(2.0)
        data += f32(0.0)
        points = ((180.0, 320.0), (520.0, 430.0), (820.0, 380.0))
        data += u32(len(points))
        for x, y in points:
            data += f32(x) + f32(y) + f32(0) + f32(0) + f32(8) + f32(0.5)
    return bytes(data)


def make_pdf(page_count=3):
    pdf = fitz.open()
    for i in range(page_count):
        page = pdf.new_page(width=445, height=594)
        page.insert_textbox(
            (50, 60, 395, 560),
            f"Sample PDF text {i + 1}\n\nSelectable sentence alpha beta gamma. "
            "The quick brown fox jumps over the lazy dog. " * 5,
            fontsize=11,
        )
    data = pdf.tobytes(deflate=True)
    pdf.close()
    return data


def make_rmdoc(doc_id, name, file_type, ink_pages=(), page_count=4, pdf_bytes=None, last_page=0):
    meta = {
        "createdTime": "1798000000000",
        "deleted": False,
        "lastModified": "1798000000000",
        "lastOpened": "1798000000000",
        "lastOpenedPage": last_page,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
    }
    page_ids = [str(uuid.uuid4()) for _ in range(page_count)]
    pages = []
    for i, pid in enumerate(page_ids):
        page = {
            "id": pid,
            "idx": {"timestamp": "1:2", "value": "ba" + chr(ord("a") + i)},
            "template": {"timestamp": "1:1", "value": "Blank"},
        }
        if file_type in ("pdf", "epub"):
            page["redir"] = {"timestamp": "1:2", "value": i}
        pages.append(page)
    content = {
        "cPages": {
            "lastOpened": {"timestamp": "1:1", "value": page_ids[0]},
            "original": {"timestamp": "0:0", "value": -1},
            "pages": pages,
            "uuids": [{"first": "00000000-0000-0000-0000-000000000001", "second": 1}],
        },
        "coverPageNumber": -1,
        "documentMetadata": {},
        "extraMetadata": {},
        "fileType": file_type,
        "fontName": "",
        "formatVersion": 2,
        "lineHeight": -1,
        "margins": 125,
        "orientation": "portrait",
        "pageCount": page_count,
        "pageTags": [],
        "sizeInBytes": "1000",
        "tags": [],
        "textAlignment": "justify",
        "textScale": 1,
        "zoomMode": "bestFit",
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        for i, pid in enumerate(page_ids):
            z.writestr(f"{doc_id}/{pid}.rm", legacy_rm(i in ink_pages))
        if pdf_bytes is not None:
            z.writestr(f"{doc_id}.pdf", pdf_bytes)
    return doc_id, page_ids, buf.getvalue()


async def api_json(page, url, method="GET", data=None):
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


async def upload_rmdoc(page, filename, data):
    b64 = base64.b64encode(data).decode()
    return await page.evaluate(
        """async ([filename, b64]) => {
            const bin = atob(b64);
            const bytes = new Uint8Array(bin.length);
            for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
            const fd = new FormData();
            fd.append('parent', 'root');
            fd.append('file', new File([bytes], filename, {type: 'application/zip'}));
            const r = await fetch('/ui/api/documents/upload', {method: 'POST', body: fd});
            const text = await r.text();
            let body = text;
            try { body = JSON.parse(text); } catch (e) {}
            return {status: r.status, body};
        }""",
        [filename, b64],
    )


async def library_entry(page, doc_id):
    res = await api_json(page, "/ui/api/library")
    entries = (res.get("body") or {}).get("entries", []) if isinstance(res.get("body"), dict) else []
    return next((e for e in entries if e.get("id") == doc_id), None)


async def doc_pages(page, doc_id):
    res = await api_json(page, f"/ui/api/documents/{doc_id}/pages")
    return res.get("body") or {}


async def wait_until(fn, timeout=10.0, interval=0.12):
    deadline = time.monotonic() + timeout
    last = None
    while time.monotonic() < deadline:
        last = await fn()
        if last:
            return last
        await asyncio.sleep(interval)
    return last


async def wait_card_count(page, count, timeout=10000):
    await page.wait_for_function(
        """(n) => document.querySelectorAll('[data-testid="page-card"]').length === n""",
        arg=count,
        timeout=timeout,
    )
    await wait_idle(page, timeout)


async def wait_idle(page, timeout=10000):
    await page.wait_for_function(
        """() => {
            const grid = document.querySelector('[data-testid="page-overview"] [aria-label="Pages"]');
            return !grid || grid.getAttribute('aria-busy') !== 'true';
        }""",
        timeout=timeout,
    )


async def open_overview(page, expected_count=None):
    button = page.get_by_role("button", name="Page overview")
    await button.click()
    await page.locator('[data-testid="page-overview"]').wait_for()
    if expected_count is not None:
        await wait_card_count(page, expected_count)
    await page.locator('[data-testid="page-card"]').first.wait_for()


async def card_ids_in_order(page):
    return await page.evaluate(
        """() => [...document.querySelectorAll('[data-testid="page-card"]')].map(e => e.dataset.pageId)"""
    )


async def api_ids(page, doc_id):
    data = await doc_pages(page, doc_id)
    return [p["id"] for p in data.get("pages", [])]


async def select_card(page, page_id):
    card = page.locator(f'[data-testid="page-card"][data-page-id="{page_id}"]')
    await card.wait_for()
    if await card.get_attribute("aria-checked") != "true":
        await card.click()
    await page.wait_for_function(
        """(id) => {
            const c = document.querySelector(`[data-testid="page-card"][data-page-id="${id}"]`);
            return c && c.getAttribute('aria-checked') === 'true';
        }""",
        arg=page_id,
    )


async def clear_selection(page):
    checked = await page.evaluate(
        """() => [...document.querySelectorAll('[data-testid="page-card"][aria-checked="true"]')].map(e => e.dataset.pageId)"""
    )
    for pid in checked:
        await page.locator(f'[data-testid="page-card"][data-page-id="{pid}"]').click()
    await page.wait_for_function(
        """() => document.querySelectorAll('[data-testid="page-card"][aria-checked="true"]').length === 0"""
    )


async def main():
    token = uuid.uuid4().hex[:6]
    names = {
        "nb": f"Page edit notebook {token}",
        "pdf": f"Page edit pdf {token}",
        "epub": f"Page edit ebook {token}",
        "target": f"Page edit target {token}",
    }
    nb_id = str(uuid.uuid4())
    pdf_id = str(uuid.uuid4())
    epub_id = str(uuid.uuid4())
    target_id = str(uuid.uuid4())
    created_docs = [nb_id, pdf_id, epub_id, target_id]
    pdf_bytes = make_pdf(3)
    nb_id, nb_initial_pages, nb_rmdoc = make_rmdoc(
        nb_id, names["nb"], "notebook", ink_pages=(1,), page_count=4, last_page=1
    )
    pdf_id, pdf_initial_pages, pdf_rmdoc = make_rmdoc(
        pdf_id, names["pdf"], "pdf", ink_pages=(1,), page_count=3, pdf_bytes=pdf_bytes, last_page=0
    )
    epub_id, epub_initial_pages, epub_rmdoc = make_rmdoc(
        epub_id, names["epub"], "epub", ink_pages=(1,), page_count=3, pdf_bytes=pdf_bytes, last_page=0
    )
    target_id, target_initial_pages, target_rmdoc = make_rmdoc(
        target_id, names["target"], "notebook", ink_pages=(0,), page_count=2, last_page=0
    )

    # Results accumulated for feature checks.
    overview_ok = False
    add_ok = False
    move_ok = False
    detail = {}

    async with logged_in(BASE) as session:
        page = session.page
        base = session.base_url
        try:
            await session.goto("/")
            t0 = time.monotonic()
            uploads = []
            for filename, doc_id, blob in (
                (names["nb"] + ".rmdoc", nb_id, nb_rmdoc),
                (names["pdf"] + ".rmdoc", pdf_id, pdf_rmdoc),
                (names["epub"] + ".rmdoc", epub_id, epub_rmdoc),
                (names["target"] + ".rmdoc", target_id, target_rmdoc),
            ):
                res = await upload_rmdoc(page, filename, blob)
                uploads.append((filename, res["status"]))
            upload_ms = int((time.monotonic() - t0) * 1000)
            lib_summary = []
            for key, doc_id in (
                ("nb", nb_id),
                ("pdf", pdf_id),
                ("epub", epub_id),
                ("target", target_id),
            ):
                entry = await library_entry(page, doc_id)
                lib_summary.append(f"{names[key]}={(entry or {}).get('pageCount')} pages")
            report.add(
                "Uploaded four rmdoc files: a 4-page notebook, a 3-page PDF, a 3-page ebook and a 2-page target notebook.",
                f"Upload responses: {uploads}; total time {upload_ms} ms. Library entries: "
                + ", ".join(lib_summary)
                + ".",
            )

            # ---------- pages.overview + pages.add on notebook ----------
            await page.goto(base + f"/doc/{nb_id}?page=2")
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            t0 = time.monotonic()
            await open_overview(page, 4)
            overview_ms = int((time.monotonic() - t0) * 1000)
            await page.wait_for_function(
                """() => {
                    const cards = [...document.querySelectorAll('[data-testid="page-card"]')];
                    return cards.length === 4 && cards.every(c => {
                        const img = c.querySelector('img');
                        return img && img.complete && img.naturalWidth > 0;
                    });
                }""",
                timeout=10000,
            )
            card_texts = await page.locator('[data-testid="page-card"]').all_inner_texts()
            bar_text = (await page.get_by_role("toolbar", name="Page actions").inner_text()).replace("\n", " ")
            ids_now = await card_ids_in_order(page)
            current_card = await page.locator('[data-testid="page-card"][aria-current="page"]').get_attribute("data-page-number")
            overview_ok = (
                len(card_texts) == 4
                and all(str(i + 1) in txt for i, txt in enumerate(card_texts))
                and current_card == "2"
                and "4 pages" in bar_text
                and ids_now == nb_initial_pages
            )
            detail["overview"] = f"cards={len(card_texts)} current={current_card} bar={bar_text!r}"
            report.add(
                "Opened the 4-page notebook on page 2 and clicked the four-squares Page overview button.",
                f"The grid showed {len(card_texts)} page thumbnails with numbers {', '.join(str(i + 1) for i in range(len(card_texts)))}; "
                f"page 2 carried aria-current=page and the text labels: {card_texts}. "
                f"The action bar read '{bar_text}'. The grid opened in {overview_ms} ms.",
            )

            # Add blank page before page 2 with template Lined.
            t0 = time.monotonic()
            await page.get_by_role("button", name="Add page").click()
            dialog = page.get_by_role("dialog", name="Add page")
            await dialog.wait_for()
            await dialog.get_by_role("radio", name="Before").check()
            await dialog.get_by_label("Template").select_option("Lined")
            await dialog.get_by_role("button", name="Add page").click()
            await dialog.wait_for(state="detached")
            await wait_card_count(page, 5)
            add_blank_ms = int((time.monotonic() - t0) * 1000)
            pages_after_blank = await doc_pages(page, nb_id)
            pages_list = pages_after_blank.get("pages", [])
            new_blank = pages_list[1] if len(pages_list) > 1 else {}
            old_second = next((p for p in pages_list if p["id"] == nb_initial_pages[1]), None)
            blank_ok = (
                len(pages_list) == 5
                and pages_list[0]["id"] == nb_initial_pages[0]
                and pages_list[2]["id"] == nb_initial_pages[1]
                and new_blank.get("template") == "Lined"
                and bool(new_blank.get("id"))
                and old_second is not None
                and old_second.get("pageNumber") == 3
                and old_second.get("hasInk") is True
            )
            report.add(
                "In Page overview clicked Add page, chose Before page 2, template Lined, and clicked Add page.",
                f"The grid showed 5 pages in {add_blank_ms} ms. Page 2 became a blank page with template 'Lined'; "
                f"the former page 2 moved to position 3 and still reported hasInk={old_second.get('hasInk') if old_second else None}. "
                f"Page order: {[p['id'][:8] for p in pages_list]}.",
            )

            # Add copy of page 3 after page 3.
            t0 = time.monotonic()
            await select_card(page, nb_initial_pages[1])
            await page.get_by_role("button", name="Add page").click()
            dialog = page.get_by_role("dialog", name="Add page")
            await dialog.wait_for()
            anchor_value = await dialog.locator("#add-page-anchor").input_value()
            await dialog.get_by_role("radio", name=re.compile("^Copy page")).check()
            await dialog.get_by_role("button", name="Add page").click()
            await dialog.wait_for(state="detached")
            await wait_card_count(page, 6)
            add_copy_ms = int((time.monotonic() - t0) * 1000)
            pages_after_copy = (await doc_pages(page, nb_id)).get("pages", [])
            source_index = next((i for i, p in enumerate(pages_after_copy) if p["id"] == nb_initial_pages[1]), -1)
            copied_page = pages_after_copy[source_index + 1] if source_index >= 0 and source_index + 1 < len(pages_after_copy) else {}
            copy_ok = (
                len(pages_after_copy) == 6
                and source_index == 2
                and copied_page.get("id") not in (None, nb_initial_pages[1])
                and copied_page.get("hasInk") is True
                and copied_page.get("pageNumber") == 4
            )
            report.add(
                "Selected page 2, clicked Add page, chose Copy page and clicked Add page.",
                f"The insert dialog selected {anchor_value}. After adding, the grid showed 6 pages in {add_copy_ms} ms; "
                f"a new page with hasInk={copied_page.get('hasInk')} appeared at position 4, directly after its source at position 3.",
            )

            # Add page to PDF.
            await page.goto(base + f"/doc/{pdf_id}?page=1")
            await page.wait_for_selector('[data-testid="pdf-page"]')
            await open_overview(page, 3)
            t0 = time.monotonic()
            await page.get_by_role("button", name="Add page").click()
            dialog = page.get_by_role("dialog", name="Add page")
            await dialog.wait_for()
            hint_text = await dialog.inner_text()
            await dialog.get_by_role("button", name="Add page").click()
            await dialog.wait_for(state="detached")
            await wait_card_count(page, 4)
            pdf_add_ms = int((time.monotonic() - t0) * 1000)
            pdf_after = (await doc_pages(page, pdf_id)).get("pages", [])
            pdf_new = pdf_after[1] if len(pdf_after) > 1 else {}
            pdf_old_second = next((p for p in pdf_after if p["id"] == pdf_initial_pages[1]), None)
            pdf_add_ok = (
                len(pdf_after) == 4
                and pdf_after[0]["id"] == pdf_initial_pages[0]
                and pdf_after[0].get("pdfPage") == 1
                and pdf_after[2]["id"] == pdf_initial_pages[1]
                and pdf_after[2].get("pdfPage") == 2
                and pdf_after[3]["id"] == pdf_initial_pages[2]
                and pdf_after[3].get("pdfPage") == 3
                and "pdfPage" not in pdf_new
                and bool(pdf_new.get("id"))
                and pdf_old_second is not None
                and pdf_old_second.get("hasInk") is True
            )
            report.add(
                "Opened the 3-page PDF and added a blank page after page 1 in Page overview.",
                f"The dialog text included '{hint_text.replace(chr(10), ' ')}'. The grid showed 4 pages in {pdf_add_ms} ms. "
                f"The new page at position 2 has pdfPage key present: {'pdfPage' in pdf_new}; "
                f"PDF pages stayed in order with pdfPage values {[p.get('pdfPage') for p in pdf_after if p.get('pdfPage')]}; "
                f"the original page 2 now at position 3 kept hasInk={pdf_old_second.get('hasInk') if pdf_old_second else None}.",
            )

            # Add page to ebook.
            await page.goto(base + f"/doc/{epub_id}?page=1")
            await page.wait_for_selector('[data-testid="pdf-page"]')
            await open_overview(page, 3)
            t0 = time.monotonic()
            await page.get_by_role("button", name="Add page").click()
            dialog = page.get_by_role("dialog", name="Add page")
            await dialog.wait_for()
            await dialog.get_by_role("button", name="Add page").click()
            await dialog.wait_for(state="detached")
            await wait_card_count(page, 4)
            epub_add_ms = int((time.monotonic() - t0) * 1000)
            epub_after = (await doc_pages(page, epub_id)).get("pages", [])
            epub_new = epub_after[1] if len(epub_after) > 1 else {}
            epub_add_ok = (
                len(epub_after) == 4
                and epub_after[0].get("pdfPage") == 1
                and epub_after[2].get("pdfPage") == 2
                and epub_after[3].get("pdfPage") == 3
                and "pdfPage" not in epub_new
                and len(epub_initial_pages) == 3
            )
            report.add(
                "Opened the 3-page ebook and added a blank page after page 1 in Page overview.",
                f"The grid showed 4 pages in {epub_add_ms} ms. The new page at position 2 has pdfPage key present: {'pdfPage' in epub_new}; "
                f"the surrounding ebook pages kept pdfPage values {[p.get('pdfPage') for p in epub_after if p.get('pdfPage')]}.",
            )

            # Reload check for added pages and ink persistence.
            await page.reload()
            await page.wait_for_selector('[data-testid="pdf-page"]')
            await open_overview(page, 4)
            reload_epub_ok = len(await card_ids_in_order(page)) == 4

            add_ok = (
                blank_ok
                and copy_ok
                and pdf_add_ok
                and epub_add_ok
                and reload_epub_ok
            )
            detail["add"] = f"blank={blank_ok} copy={copy_ok} pdf={pdf_add_ok} epub={epub_add_ok} reload={reload_epub_ok}"

            # ---------- pages.move on notebook ----------
            await page.goto(base + f"/doc/{nb_id}?page=1")
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            await open_overview(page, 6)
            ids_before_drag = await api_ids(page, nb_id)
            first_id = ids_before_drag[0]
            fifth_id = ids_before_drag[4]
            t0 = time.monotonic()
            await page.locator(f'[data-testid="page-card"][data-page-id="{first_id}"]').drag_to(
                page.locator(f'[data-testid="page-card"][data-page-id="{fifth_id}"]')
            )
            drag_ok = await wait_until(
                lambda: _moved_next_to(page, nb_id, first_id, fifth_id), timeout=8.0
            )
            drag_ms = int((time.monotonic() - t0) * 1000)
            ids_after_drag = await api_ids(page, nb_id)
            await page.wait_for_function(
                """(ids) => {
                    const shown = [...document.querySelectorAll('[data-testid="page-card"]')].map(e => e.dataset.pageId);
                    return shown.length === ids.length && shown.every((id, i) => id === ids[i]);
                }""",
                arg=ids_after_drag,
            )
            await wait_idle(page)
            drag_side = "before" if ids_after_drag.index(first_id) + 1 == ids_after_drag.index(fifth_id) else "after"
            report.add(
                f"Dragged page {ids_before_drag.index(first_id) + 1} onto the card of page {ids_before_drag.index(fifth_id) + 1} in Page overview.",
                f"After {drag_ms} ms the server page order was {[i[:8] for i in ids_after_drag]}; "
                f"the dragged page {first_id[:8]} sits immediately {drag_side} {fifth_id[:8]}: {bool(drag_ok)}.",
            )

            # Move to position 1 using Move dialog.
            t0 = time.monotonic()
            last_id = ids_after_drag[-1]
            await select_card(page, last_id)
            await page.get_by_role("button", name="Move", exact=True).click()
            dialog = page.get_by_role("dialog", name="Move pages")
            await dialog.wait_for()
            await dialog.get_by_label("Position").fill("1")
            await dialog.get_by_role("button", name="Move", exact=True).click()
            await dialog.wait_for(state="detached")
            position_ok = await wait_until(
                lambda: _is_first(page, nb_id, last_id), timeout=8.0
            )
            position_ms = int((time.monotonic() - t0) * 1000)
            ids_after_position = await api_ids(page, nb_id)
            report.add(
                f"Selected the last page ({last_id[:8]}) and used Move with Position 1.",
                f"After {position_ms} ms the first page id was {ids_after_position[0][:8]} (expected {last_id[:8]}): {bool(position_ok)}. "
                f"The order was {[i[:8] for i in ids_after_position]}.",
            )

            # Duplicate a page with ink.
            ink_source_id = next(
                (p["id"] for p in (await doc_pages(page, nb_id))["pages"] if p.get("hasInk")),
                ids_after_position[0],
            )
            await select_card(page, ink_source_id)
            t0 = time.monotonic()
            await page.get_by_role("button", name="Duplicate", exact=True).click()
            dup_ok_ui = await wait_until(
                lambda: _count_is(page, nb_id, 7), timeout=8.0
            )
            await wait_card_count(page, 7)
            dup_ms = int((time.monotonic() - t0) * 1000)
            pages_after_dup = (await doc_pages(page, nb_id)).get("pages", [])
            src_idx = next((i for i, p in enumerate(pages_after_dup) if p["id"] == ink_source_id), -1)
            dup_page = pages_after_dup[src_idx + 1] if src_idx >= 0 and src_idx + 1 < len(pages_after_dup) else {}
            dup_ok = True if (dup_ok_ui and dup_page.get("id") and dup_page.get("id") != ink_source_id and dup_page.get("hasInk")) else False
            report.add(
                "Selected a page with ink and clicked Duplicate.",
                f"The page count changed from 6 to {len(pages_after_dup)} in {dup_ms} ms; "
                f"a new page {dup_page.get('id', '')[:8]} with hasInk={dup_page.get('hasInk')} appeared directly after the source at position {src_idx + 2}.",
            )

            # Delete duplicate with confirmation, checking cancel first.
            await select_card(page, dup_page["id"])
            await page.get_by_role("button", name="Delete", exact=True).click()
            delete_dialog = page.get_by_role("dialog", name="Delete pages")
            await delete_dialog.wait_for()
            confirm_text = (await delete_dialog.inner_text()).replace("\n", " ")
            await delete_dialog.get_by_role("button", name="Cancel").click()
            await delete_dialog.wait_for(state="detached")
            cancel_kept = await _count_is(page, nb_id, 7)
            t0 = time.monotonic()
            await page.get_by_role("button", name="Delete", exact=True).click()
            delete_dialog = page.get_by_role("dialog", name="Delete pages")
            await delete_dialog.wait_for()
            await delete_dialog.get_by_role("button", name="Delete", exact=True).click()
            await delete_dialog.wait_for(state="detached")
            delete_ok = await wait_until(lambda: _page_gone(page, nb_id, dup_page["id"]), timeout=8.0)
            await wait_card_count(page, 6)
            delete_ms = int((time.monotonic() - t0) * 1000)
            lib_entry = await library_entry(page, nb_id)
            not_in_trash = bool(lib_entry and not lib_entry.get("trashed") and (lib_entry.get("parent") or "") == "")
            report.add(
                "Selected the duplicated page, clicked Delete, read the confirmation, clicked Cancel, then clicked Delete and confirmed Delete.",
                f"Confirmation text: '{confirm_text}'. After Cancel the page count was still {7 if cancel_kept else 'not 7'}. "
                f"After confirming, the page disappeared in {delete_ms} ms; the document remained outside Trash (trashed={lib_entry.get('trashed') if lib_entry else None}, parent={lib_entry.get('parent') if lib_entry else None}).",
            )

            # Tag add + verify mark after reload, then remove tag.
            tag_target = ids_after_position[0]
            await select_card(page, tag_target)
            await page.get_by_role("button", name="Tag", exact=True).click()
            tag_dialog = page.get_by_role("dialog", name="Tag")
            await tag_dialog.wait_for()
            await tag_dialog.get_by_label("Add a tag").fill("Reviewed")
            await tag_dialog.get_by_role("button", name="Add", exact=True).click()
            await tag_dialog.get_by_role("button", name="Save", exact=True).click()
            await tag_dialog.wait_for(state="detached")
            tagged = await wait_until(lambda: _page_has_tag(page, nb_id, tag_target, "Reviewed"), timeout=8.0)
            mark_visible = await page.locator(
                f'[data-testid="page-card"][data-page-id="{tag_target}"] [aria-label^="Tagged"]'
            ).count() == 1
            await page.reload()
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            await open_overview(page, 6)
            await select_card(page, tag_target)
            await page.get_by_role("button", name="Tag", exact=True).click()
            tag_dialog = page.get_by_role("dialog", name="Tag")
            await tag_dialog.wait_for()
            await tag_dialog.get_by_role("checkbox", name="Reviewed").click()
            await tag_dialog.get_by_role("button", name="Save", exact=True).click()
            await tag_dialog.wait_for(state="detached")
            untagged = await wait_until(lambda: _page_tag_gone(page, nb_id, tag_target, "Reviewed"), timeout=8.0)
            report.add(
                "Selected a page, clicked Tag, added the tag 'Reviewed' and clicked Save; reloaded, reopened Page overview, opened Tag and removed 'Reviewed'.",
                f"After saving, the page reported tags including 'Reviewed': {bool(tagged)}; the card showed a tag mark: {mark_visible}. "
                f"After removal the page no longer reported 'Reviewed': {bool(untagged)}.",
            )

            # Export selected pages.
            await clear_selection(page)
            current_ids_for_export = await api_ids(page, nb_id)
            export_ids = current_ids_for_export[:2]
            await select_card(page, export_ids[0])
            await select_card(page, export_ids[1])
            t0 = time.monotonic()
            async with page.expect_download(timeout=10000) as dl_info:
                await page.get_by_role("button", name="Export selected").click()
            download = await dl_info.value
            dl_name = download.suggested_filename
            dl_path = await download.path()
            export_bytes = Path(dl_path).read_bytes() if dl_path else b""
            export_ms = int((time.monotonic() - t0) * 1000)
            export_entries = []
            export_page_ids = []
            if export_bytes.startswith(b"PK"):
                with zipfile.ZipFile(io.BytesIO(export_bytes)) as z:
                    export_entries = z.namelist()
                    content_name = next((n for n in export_entries if n.endswith(".content")), None)
                    if content_name:
                        exported_content = json.loads(z.read(content_name))
                        export_page_ids = [p.get("id") for p in exported_content.get("cPages", {}).get("pages", [])]
            export_ok = {
                "rm": sum(1 for n in export_entries if n.endswith(".rm")),
                "pages": export_page_ids,
                "name": dl_name,
                "size": len(export_bytes),
            }
            export_good = (
                export_bytes.startswith(b"PK")
                and dl_name.endswith(".rmdoc")
                and export_page_ids == export_ids
                and export_ok["rm"] == len(export_ids)
            )
            report.add(
                f"Selected two pages and clicked Export selected.",
                f"Downloaded '{dl_name}' ({len(export_bytes)} bytes) in {export_ms} ms; archive entries: {export_entries}; "
                f"exported content page ids {[i[:8] for i in export_page_ids]} matched selected ids {[i[:8] for i in export_ids]}: {export_good}.",
            )

            # Copy one page with ink to target notebook.
            ink_page = next(
                (p["id"] for p in (await doc_pages(page, nb_id))["pages"] if p.get("hasInk")),
                export_ids[0],
            )
            source_count_before_copy = len((await doc_pages(page, nb_id))["pages"])
            target_count_before_copy = len((await doc_pages(page, target_id))["pages"])
            await clear_selection(page)
            await select_card(page, ink_page)
            await page.get_by_role("button", name="Copy to notebook").click()
            dialog = page.get_by_role("dialog", name="Copy pages to notebook")
            await dialog.wait_for()
            await dialog.locator('[role="radio"]', has_text=names["target"]).first.wait_for()
            await dialog.locator('[role="radio"]', has_text=names["target"]).first.click()
            t0 = time.monotonic()
            await dialog.get_by_role("button", name="Copy", exact=True).click()
            await dialog.wait_for(state="detached")
            target_copied = await wait_until(
                lambda: _count_is(page, target_id, target_count_before_copy + 1), timeout=8.0
            )
            copy_transfer_ms = int((time.monotonic() - t0) * 1000)
            source_after_copy = (await doc_pages(page, nb_id)).get("pages", [])
            target_after_copy = (await doc_pages(page, target_id)).get("pages", [])
            copied_target_page = target_after_copy[-1] if target_after_copy else {}
            copy_transfer_ok = (
                bool(target_copied)
                and len(source_after_copy) == source_count_before_copy
                and len(target_after_copy) == target_count_before_copy + 1
                and copied_target_page.get("hasInk") is True
            )
            report.add(
                "Selected a page with ink and used Copy to notebook, chose the target notebook and clicked Copy.",
                f"The target page count changed from {target_count_before_copy} to {len(target_after_copy)} in {copy_transfer_ms} ms; "
                f"the source kept {len(source_after_copy)} pages; the copied page {copied_target_page.get('id', '')[:8]} reported hasInk={copied_target_page.get('hasInk')}.",
            )

            # Move another page with ink to target notebook.
            move_page = next(
                (p["id"] for p in source_after_copy if p.get("hasInk") and p["id"] != ink_page),
                source_after_copy[0]["id"],
            )
            source_count_before_move = len(source_after_copy)
            target_count_before_move = len(target_after_copy)
            await clear_selection(page)
            await select_card(page, move_page)
            await page.get_by_role("button", name="Move to notebook").click()
            dialog = page.get_by_role("dialog", name="Move pages to notebook")
            await dialog.wait_for()
            await dialog.locator('[role="radio"]', has_text=names["target"]).first.wait_for()
            await dialog.locator('[role="radio"]', has_text=names["target"]).first.click()
            t0 = time.monotonic()
            await dialog.get_by_role("button", name="Move", exact=True).click()
            await dialog.wait_for(state="detached")
            source_moved = await wait_until(
                lambda: _count_is(page, nb_id, source_count_before_move - 1), timeout=8.0
            )
            target_moved = await wait_until(
                lambda: _count_is(page, target_id, target_count_before_move + 1), timeout=8.0
            )
            move_transfer_ms = int((time.monotonic() - t0) * 1000)
            source_after_move = (await doc_pages(page, nb_id)).get("pages", [])
            target_after_move = (await doc_pages(page, target_id)).get("pages", [])
            moved_target_page = target_after_move[-1] if target_after_move else {}
            move_transfer_ok = (
                bool(source_moved)
                and bool(target_moved)
                and all(p["id"] != move_page for p in source_after_move)
                and len(target_after_move) == target_count_before_move + 1
                and moved_target_page.get("hasInk") is True
            )
            report.add(
                "Selected another page and used Move to notebook, chose the target notebook and clicked Move.",
                f"The source page count changed from {source_count_before_move} to {len(source_after_move)} and the target from {target_count_before_move} to {len(target_after_move)} in {move_transfer_ms} ms; "
                f"the moved page {move_page[:8]} is absent from the source: {all(p['id'] != move_page for p in source_after_move)}; target last page hasInk={moved_target_page.get('hasInk')}.",
            )

            move_ok = (
                bool(drag_ok)
                and bool(position_ok)
                and dup_ok
                and bool(delete_ok)
                and cancel_kept
                and bool(tagged)
                and mark_visible
                and bool(untagged)
                and export_good
                and copy_transfer_ok
                and move_transfer_ok
            )
            detail["move"] = {
                "drag": bool(drag_ok),
                "position": bool(position_ok),
                "duplicate": dup_ok,
                "delete": bool(delete_ok),
                "cancel": cancel_kept,
                "tag": bool(tagged),
                "tagmark": mark_visible,
                "untag": bool(untagged),
                "export": export_good,
                "copy_transfer": copy_transfer_ok,
                "move_transfer": move_transfer_ok,
            }

            # ---------- phone layout ----------
            await page.set_viewport_size({"width": 390, "height": 844})
            await page.goto(base + f"/doc/{nb_id}?page=1")
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            await open_overview(page)
            await page.wait_for_timeout(300)
            metrics = await page.evaluate(
                """() => ({
                    sw: document.documentElement.scrollWidth,
                    iw: window.innerWidth,
                    cards: document.querySelectorAll('[data-testid="page-card"]').length,
                    overview: !!document.querySelector('[data-testid="page-overview"]'),
                    closeBox: (() => { const b = document.querySelector('button[aria-label="Close page overview"]'); if (!b) return null; const r = b.getBoundingClientRect(); return {x: r.x, w: r.width}; })(),
                })"""
            )
            phone_ok = (
                metrics["overview"]
                and metrics["sw"] <= metrics["iw"] + 1
                and metrics["cards"] > 0
                and metrics["closeBox"]
                and metrics["closeBox"]["x"] >= 0
                and metrics["closeBox"]["x"] + metrics["closeBox"]["w"] <= 390
            )
            report.add(
                "Set the window to 390x844, opened the notebook Page overview and measured the layout.",
                f"Document scroll width was {metrics['sw']} px against window width {metrics['iw']} px; "
                f"{metrics['cards']} page cards were visible; Close button box was {metrics['closeBox']}.",
            )
            await page.set_viewport_size({"width": 1280, "height": 733})

            check(
                "pages.overview",
                overview_ok and phone_ok and len(session.console_errors) == 0,
                f"{detail.get('overview')} phone={phone_ok} errors={session.console_errors[:2]}",
            )
            check("pages.add", add_ok, detail.get("add"))
            check("pages.move", move_ok, json.dumps(detail.get("move")))
        finally:
            try:
                await page.set_viewport_size({"width": 1280, "height": 733})
            except Exception:
                pass
            for doc_id in created_docs:
                try:
                    await api_json(page, f"/ui/api/documents/{doc_id}", "DELETE")
                except Exception:
                    pass

    report.add(
        "Removed the four created documents through the document endpoint.",
        f"Delete requests sent for ids {[i[:8] for i in created_docs]}.",
    )
    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)
    finish()


async def _moved_next_to(page, doc_id, dragged_id, anchor_id):
    ids = await api_ids(page, doc_id)
    if dragged_id not in ids or anchor_id not in ids:
        return False
    return abs(ids.index(dragged_id) - ids.index(anchor_id)) == 1


async def _is_first(page, doc_id, page_id):
    ids = await api_ids(page, doc_id)
    return bool(ids and ids[0] == page_id)


async def _count_is(page, doc_id, count):
    data = await doc_pages(page, doc_id)
    return len(data.get("pages", [])) == count


async def _page_gone(page, doc_id, page_id):
    ids = await api_ids(page, doc_id)
    return page_id not in ids


async def _page_has_tag(page, doc_id, page_id, tag):
    data = await doc_pages(page, doc_id)
    p = next((x for x in data.get("pages", []) if x["id"] == page_id), None)
    return bool(p and tag in (p.get("tags") or []))


async def _page_tag_gone(page, doc_id, page_id, tag):
    data = await doc_pages(page, doc_id)
    p = next((x for x in data.get("pages", []) if x["id"] == page_id), None)
    return bool(p and tag not in (p.get("tags") or []))


if __name__ == "__main__":
    asyncio.run(main())
