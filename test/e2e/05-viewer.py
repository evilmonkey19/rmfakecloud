#!/usr/bin/env python3
"""End-to-end checks for piece 05-viewer (document viewer)."""
import asyncio
import base64
import io
import json
import os
import struct
import sys
import time
import uuid
import zipfile

import fitz

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")


class Report:
    def __init__(self):
        self.steps = []

    def add(self, action, observation):
        self.steps.append((action, observation))

    def write(self, path):
        if not path:
            return
        directory = os.path.dirname(os.path.abspath(path))
        if directory:
            os.makedirs(directory, exist_ok=True)
        lines = ["# Document viewer session", ""]
        for index, (action, observation) in enumerate(self.steps, 1):
            lines.append(f"{index}. **{action}**")
            lines.append("")
            lines.append(f"   {observation}")
            lines.append("")
        with open(path, "w", encoding="utf-8") as handle:
            handle.write("\n".join(lines).rstrip() + "\n")


def ms_since(start):
    return round((time.perf_counter() - start) * 1000)


async def open_quick_browse_drag(page):
    box = await page.locator('[data-testid="quick-trigger"]').bounding_box()
    x = box["x"] + box["width"] / 2
    y = box["y"] + box["height"] - 3
    started = time.perf_counter()
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x, y - 40, steps=5)
    await page.mouse.up()
    await page.wait_for_selector('[data-testid="quick-browse"]')
    return ms_since(started)


def legacy_rm(version=5):
    header = f"reMarkable .lines file, version={version}          ".encode()
    def u32(v):
        return struct.pack("<I", v)
    def f32(v):
        return struct.pack("<f", v)
    data = bytearray(header)
    data += u32(1)  # layers
    data += u32(1)  # lines
    data += u32(4)  # fineliner
    data += u32(0)  # black
    data += u32(0)
    data += f32(2.0)
    if version == 5:
        data += f32(0.0)
    data += u32(3)
    for x, y in ((180.0, 320.0), (520.0, 430.0), (820.0, 380.0)):
        data += f32(x) + f32(y) + f32(0) + f32(0) + f32(8) + f32(0.5)
    return bytes(data)


def make_pdf_doc(doc_id, name):
    pdf = fitz.open()
    for i in range(3):
        page = pdf.new_page(width=445, height=594)
        page.insert_textbox(
            (50, 60, 395, 560),
            f"Viewer copy text page {i + 1}\n\n"
            "Selectable sentence alpha beta gamma. "
            "The quick brown fox jumps over the lazy dog. " * 8,
            fontsize=11,
        )
    p2 = pdf[1]
    p2.insert_link(
        {
            "kind": fitz.LINK_URI,
            "from": fitz.Rect(50, 300, 220, 330),
            "uri": "https://example.com/viewer-link",
        }
    )
    p2.insert_link(
        {
            "kind": fitz.LINK_GOTO,
            "from": fitz.Rect(50, 350, 220, 380),
            "page": 2,
        }
    )
    pdf.set_toc([[1, "Introduction", 1], [1, "Details", 3]])
    pdf_bytes = pdf.tobytes(deflate=True)
    pdf.close()

    pages = [str(uuid.uuid4()) for _ in range(3)]
    meta = {
        "createdTime": "1798000000000",
        "deleted": False,
        "lastModified": "1798000000000",
        "lastOpened": "1798000000000",
        "lastOpenedPage": 0,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
    }
    content = {
        "fileType": "pdf",
        "formatVersion": 1,
        "pages": pages,
        "redirectionPageMap": [0, 1, 2],
        "pageCount": 3,
        "tags": [],
        "pageTags": [],
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        z.writestr(f"{doc_id}.pdf", pdf_bytes)
        # Handwriting on page 2, used for view.annot.
        z.writestr(f"{doc_id}/{pages[1]}.rm", legacy_rm(5))
    return buf.getvalue()


def make_large_pdf_doc(doc_id, name, count=12):
    pdf = fitz.open()
    for i in range(count):
        page = pdf.new_page(width=445, height=594)
        page.insert_text((50, 80), f"Large PDF page {i + 1}", fontsize=14)
        page.insert_text(
            (50, 110),
            "Lazy rendering sample text for the document viewer.",
            fontsize=11,
        )
    pdf_bytes = pdf.tobytes(deflate=True)
    pdf.close()
    pages = [str(uuid.uuid4()) for _ in range(count)]
    meta = {
        "createdTime": "1798000000000",
        "deleted": False,
        "lastModified": "1798000000000",
        "lastOpened": "1798000000000",
        "lastOpenedPage": 0,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
    }
    content = {
        "fileType": "pdf",
        "formatVersion": 1,
        "pages": pages,
        "redirectionPageMap": list(range(count)),
        "pageCount": count,
        "tags": [],
        "pageTags": [],
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        z.writestr(f"{doc_id}.pdf", pdf_bytes)
    return buf.getvalue()


def make_notebook_doc(doc_id, name):
    pages = [str(uuid.uuid4()) for _ in range(4)]
    meta = {
        "createdTime": "1798000000000",
        "deleted": False,
        "lastModified": "1798000000000",
        "lastOpened": "1798000000000",
        "lastOpenedPage": 0,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
    }
    content = {
        "fileType": "notebook",
        "formatVersion": 1,
        "pages": pages,
        "pageCount": 4,
        "tags": [],
        "pageTags": [],
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        for i, pid in enumerate(pages):
            z.writestr(f"{doc_id}/{pid}.rm", legacy_rm(5) if i == 0 else b"")
    return buf.getvalue()


def make_epub_doc(doc_id, name):
    meta = {
        "createdTime": "1798000000000",
        "deleted": False,
        "lastModified": "1798000000000",
        "lastOpened": "1798000000000",
        "lastOpenedPage": 0,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
    }
    content = {
        "fileType": "epub",
        "formatVersion": 1,
        "pages": [],
        "pageCount": 0,
        "tags": [],
        "pageTags": [],
    }
    epub = io.BytesIO()
    with zipfile.ZipFile(epub, "w") as z:
        z.writestr("mimetype", "application/epub+zip")
        z.writestr("META-INF/container.xml", "<container/>")
        z.writestr("OEBPS/book.xhtml", "<html><body><h1>Book</h1></body></html>")
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        z.writestr(f"{doc_id}.epub", epub.getvalue())
    return buf.getvalue()


async def api_json(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = {method, headers: {'Content-Type': 'application/json'}};
            if (data !== null) opts.body = JSON.stringify(data);
            const r = await fetch(url, opts);
            let body = null;
            const ct = r.headers.get('content-type') || '';
            if (ct.includes('application/json')) body = await r.json();
            else body = await r.text();
            return {status: r.status, body};
        }""",
        [url, method, data],
    )


async def upload_rmdoc(page, filename, data, parent="root"):
    b64 = base64.b64encode(data).decode()
    return await page.evaluate(
        """async ([filename, b64, parent]) => {
            const bin = atob(b64);
            const bytes = new Uint8Array(bin.length);
            for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
            const fd = new FormData();
            fd.append('parent', parent);
            fd.append('file', new File([bytes], filename, {type: 'application/zip'}));
            const r = await fetch('/ui/api/documents/upload', {method: 'POST', body: fd});
            return {status: r.status, body: await r.json().catch(() => null)};
        }""",
        [filename, b64, parent],
    )


async def counter_text(page):
    return (await page.locator('[data-testid="pager"]').inner_text()).strip()


async def sheet_width(page):
    box = await page.locator('[data-testid="page-sheet"]').bounding_box()
    return box["width"] if box else 0


async def wait_counter(page, expected):
    await page.wait_for_function(
        """(expected) => {
            const pager = document.querySelector('[data-testid="pager"]');
            return pager && pager.innerText.replace(/\\s+/g, ' ').trim() === expected;
        }""",
        arg=expected,
        timeout=8000,
    )


async def main():
    token = uuid.uuid4().hex[:8]
    nb_id = str(uuid.uuid4())
    pdf_id = str(uuid.uuid4())
    large_id = str(uuid.uuid4())
    epub_id = str(uuid.uuid4())
    folder_id = None
    created_docs = [nb_id, pdf_id, large_id, epub_id]
    report = Report()

    async with logged_in(BASE) as session:
        page = session.page
        open_ok = False
        epub_ok = False
        mobile_ok = False
        open_detail = ""
        try:
            await session.goto("/")

            # Temporary folder + notebook to test Back returning to the same place.
            folder_name = f"Viewer folder {token}"
            folder_res = await api_json(
                page,
                "/ui/api/folders",
                "POST",
                {"name": folder_name, "parentId": ""},
            )
            body = folder_res.get("body") or {}
            folder_id = body.get("ID") or body.get("id") if isinstance(body, dict) else None
            if not folder_id:
                folder_id = await page.evaluate(
                    """async (name) => {
                        const d = await (await fetch('/ui/api/library')).json();
                        const f = (d.entries || []).find(e => e.name === name && e.type === 'folder');
                        return f ? f.id : null;
                    }""",
                    folder_name,
                )

            nb_name = f"Viewer notebook {token}"
            pdf_name = f"Viewer pdf {token}"
            large_name = f"Viewer large pdf {token}"
            epub_name = f"Viewer epub {token}"

            nb_bytes = make_notebook_doc(nb_id, nb_name)
            pdf_bytes = make_pdf_doc(pdf_id, pdf_name)
            large_bytes = make_large_pdf_doc(large_id, large_name)
            epub_bytes = make_epub_doc(epub_id, epub_name)
            up_nb = await upload_rmdoc(page, f"{nb_name}.rmdoc", nb_bytes)
            if folder_id:
                await api_json(
                    page,
                    "/ui/api/documents",
                    "PUT",
                    {"documentId": nb_id, "parentId": folder_id, "name": nb_name},
                )
            up_pdf = await upload_rmdoc(page, f"{pdf_name}.rmdoc", pdf_bytes)
            up_large = await upload_rmdoc(page, f"{large_name}.rmdoc", large_bytes)
            up_epub = await upload_rmdoc(page, f"{epub_name}.rmdoc", epub_bytes)
            report.add(
                "Create a folder and add four documents to the library.",
                f"Folder \"{folder_name}\"; document \"{nb_name}\" "
                f"({len(nb_bytes)} bytes, 4 pages), document \"{pdf_name}\" "
                f"({len(pdf_bytes)} bytes, 3 pages), document \"{large_name}\" "
                f"({len(large_bytes)} bytes, 12 pages), and document \"{epub_name}\" "
                f"({len(epub_bytes)} bytes, 0 synced pages)."
            )

            # --- view.open: open from folder, Back returns to folder ---
            if folder_id:
                await session.goto(f"/folder/{folder_id}")
                open_started = time.perf_counter()
                await page.locator(f'[data-name="{nb_name}"]').first.click()
                await page.wait_for_selector('[data-viewer-kind="notebook"]')
                await page.wait_for_selector('[data-testid="notebook-page"] svg')
                await wait_counter(page, "Page 1 of 4")
                open_ms = ms_since(open_started)
                open_ok = up_nb["status"] == 200
                viewer_kind = await page.locator("[data-viewer-kind]").get_attribute("data-viewer-kind")
                page_svg_box = await page.locator('[data-testid="notebook-page"] svg').bounding_box()
                sheet_box = await page.locator('[data-testid="page-sheet"]').bounding_box()
                tool_states = await page.locator(
                    '[role="toolbar"][aria-label="Document tools"] button'
                ).evaluate_all(
                    "els => els.map(e => ({label: e.getAttribute('aria-label'), disabled: e.disabled, pressed: e.getAttribute('aria-pressed')}))"
                )
                tools_text = "; ".join(
                    f"{t['label']} disabled={t['disabled']} pressed={t['pressed']}"
                    for t in tool_states
                )
                await page.get_by_role("button", name="Back").click()
                await page.wait_for_url(lambda u: f"/folder/{folder_id}" in u)
                await page.get_by_text(folder_name, exact=True).first.wait_for()
                heading_ok = await page.get_by_role("heading", name=folder_name).is_visible()
                open_ok = open_ok and heading_ok
                report.add(
                    "Open the folder and click its notebook, then click Back.",
                    f"The viewer opened in {open_ms} ms with kind \"{viewer_kind}\", "
                    f"caption \"Page 1 of 4\", and a rendered page SVG "
                    f"{round(page_svg_box['width'])}x{round(page_svg_box['height'])} px. "
                    f"The page sheet was {round(sheet_box['width'], 1)}x"
                    f"{round(sheet_box['height'], 1)} px at x={round(sheet_box['x'], 1)}, "
                    f"y={round(sheet_box['y'], 1)} px. The toolbar controls were: "
                    f"{tools_text}. Back returned to the URL path /folder/{folder_id}; "
                    f"the folder heading \"{folder_name}\" was visible: {heading_ok}."
                )
                if not heading_ok:
                    open_detail = "Back did not return to the folder"
            else:
                open_detail = "folder creation failed"

            # --- view.pages: buttons, keys, jump, wheel at edges, remembered page ---
            await session.goto(f"/doc/{nb_id}")
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            await wait_counter(page, "Page 1 of 4")

            await page.get_by_role("button", name="Next page").click()
            await wait_counter(page, "Page 2 of 4")
            next_button_counter = await counter_text(page)
            await page.get_by_role("button", name="Previous page").click()
            await wait_counter(page, "Page 1 of 4")
            prev_button_counter = await counter_text(page)

            await page.keyboard.press("ArrowRight")
            await wait_counter(page, "Page 2 of 4")
            arrow_counter = await counter_text(page)
            await page.keyboard.press("PageDown")
            await wait_counter(page, "Page 3 of 4")
            pagedown_counter = await counter_text(page)
            await page.keyboard.press("ArrowLeft")
            await wait_counter(page, "Page 2 of 4")
            await page.keyboard.press("PageUp")
            await wait_counter(page, "Page 1 of 4")
            pageup_counter = await counter_text(page)
            report.add(
                "Use the page buttons and keyboard page keys.",
                f"Next button: \"{next_button_counter}\"; Previous button: "
                f"\"{prev_button_counter}\"; ArrowRight: \"{arrow_counter}\"; "
                f"PageDown: \"{pagedown_counter}\"; ArrowLeft then PageUp: "
                f"\"{pageup_counter}\"."
            )

            # Jump by clicking the counter.
            await page.get_by_role("button", name="Page 1 of 4").click()
            await page.get_by_role("dialog", name="Go to page").wait_for()
            dialog_label = await page.locator("#viewer-jump-page").evaluate("e => e.labels[0]?.textContent || ''")
            await page.locator("#viewer-jump-page").fill("4")
            await page.keyboard.press("Enter")
            await wait_counter(page, "Page 4 of 4")
            jump_counter = await counter_text(page)
            next_disabled = await page.get_by_role("button", name="Next page").is_disabled()
            report.add(
                "Click the page caption, type 4 and confirm.",
                f"The dialog label was \"{dialog_label}\"; after Enter the caption "
                f"read \"{jump_counter}\" and the Next page button was disabled: {next_disabled}."
            )

            # Wheel down at the bottom advances; wheel up at the top goes back.
            await page.locator('button[title="Go to page"]').click()
            await page.locator("#viewer-jump-page").fill("1")
            await page.keyboard.press("Enter")
            await wait_counter(page, "Page 1 of 4")
            await page.evaluate(
                "() => { const s = document.querySelector('[data-testid=viewer-scroller]'); s.scrollTop = s.scrollHeight; }"
            )
            await page.mouse.move(640, 400)
            await page.mouse.wheel(0, 500)
            await wait_counter(page, "Page 2 of 4")
            wheel_down_counter = await counter_text(page)
            await page.wait_for_timeout(380)
            await page.evaluate(
                "() => { const s = document.querySelector('[data-testid=viewer-scroller]'); s.scrollTop = 0; }"
            )
            await page.mouse.move(640, 400)
            await page.mouse.wheel(0, -500)
            await wait_counter(page, "Page 1 of 4")
            wheel_up_counter = await counter_text(page)
            report.add(
                "Scroll the wheel down at the bottom edge of the page and up at the top edge.",
                f"Wheel down at the bottom changed the caption to \"{wheel_down_counter}\"; "
                f"after a 380 ms pause, wheel up at the top changed it to \"{wheel_up_counter}\"."
            )

            # Remember the last page across reloads without ?page.
            await page.locator('button[title="Go to page"]').click()
            await page.locator("#viewer-jump-page").fill("3")
            await page.keyboard.press("Enter")
            await wait_counter(page, "Page 3 of 4")
            persisted = False
            persist_started = time.perf_counter()
            stored_entry = None
            for _ in range(20):
                lib = await api_json(page, "/ui/api/library")
                entry = next(
                    (e for e in (lib.get("body") or {}).get("entries", []) if e["id"] == nb_id),
                    None,
                )
                if entry and entry.get("lastOpenedPage") == 2:
                    persisted = True
                    stored_entry = entry
                    break
                await page.wait_for_timeout(150)
            persist_ms = ms_since(persist_started)
            await page.goto(f"{BASE.rstrip('/')}/doc/{nb_id}")
            await page.wait_for_selector('[data-testid="notebook-page"] svg')
            await wait_counter(page, "Page 3 of 4")
            reopened_counter = await counter_text(page)
            report.add(
                "Go to page 3, wait for it to be saved, then reopen the document without a page parameter.",
                f"The library entry showed lastOpenedPage="
                f"{stored_entry.get('lastOpenedPage') if stored_entry else None} and "
                f"opened={stored_entry.get('opened') if stored_entry else None} after "
                f"{persist_ms} ms. Reopening the document displayed \"{reopened_counter}\"."
            )
            pages_ok = next_disabled and persisted
            pages_detail = f"next_disabled={next_disabled} persisted={persisted}"

            # --- view.zoom: keys, Ctrl+wheel, pan, reset ---
            base_w = await sheet_width(page)
            await page.keyboard.press("Control+=")
            await page.wait_for_timeout(250)
            zoomed_w = await sheet_width(page)
            await page.keyboard.press("Control+-")
            await page.wait_for_timeout(250)
            back_w = await sheet_width(page)
            await page.keyboard.press("Control+=")
            await page.keyboard.press("Control+=")
            await page.keyboard.press("Control+=")
            await page.wait_for_timeout(300)
            big_w = await sheet_width(page)
            # Pan with Space+drag when zoomed.
            await page.keyboard.down("Space")
            await page.mouse.move(820, 420)
            await page.mouse.down()
            await page.mouse.move(520, 420, steps=6)
            await page.mouse.up()
            await page.keyboard.up("Space")
            scroll_left = await page.evaluate(
                "() => document.querySelector('[data-testid=viewer-scroller]').scrollLeft"
            )
            await page.keyboard.press("Control+0")
            await page.wait_for_timeout(250)
            fit_w = await sheet_width(page)
            # Ctrl+wheel zoom.
            await page.mouse.move(640, 400)
            await page.keyboard.down("Control")
            await page.mouse.wheel(0, -300)
            await page.keyboard.up("Control")
            await page.wait_for_timeout(250)
            wheel_w = await sheet_width(page)
            await page.keyboard.press("Control+0")
            await page.wait_for_timeout(250)
            reset_w = await sheet_width(page)

            # Zoom indicator appears at the top and resets the view when clicked.
            await page.keyboard.press("Control+=")
            badge = page.locator('[data-testid="zoom-badge"]')
            await badge.wait_for(state="visible")
            badge_text = (await badge.inner_text()).strip()
            badge_box = await badge.bounding_box()
            await badge.click()
            await badge.wait_for(state="detached")
            badge_reset_w = await sheet_width(page)
            zoom_badge_ok = (
                badge_text == "125%"
                and badge_box is not None
                and badge_box["y"] < 80
                and abs(badge_reset_w - base_w) < 3
            )

            # Pinch with two touch points zooms; two-finger pan moves the page.
            await page.evaluate(
                """() => {
                    const el = document.querySelector('[data-testid="viewer-scroller"]');
                    const makeTouch = (id, x, y) => new Touch({
                        identifier: id, target: el, clientX: x, clientY: y,
                        pageX: x, pageY: y, screenX: x, screenY: y
                    });
                    window.__viewerTouches = (a, b) => [
                        makeTouch(1, a, 400), makeTouch(2, b, 400)
                    ];
                    const t0 = window.__viewerTouches(400, 500);
                    el.dispatchEvent(new TouchEvent('touchstart', {
                        bubbles: true, cancelable: true,
                        touches: t0, targetTouches: t0, changedTouches: t0
                    }));
                    const t1 = window.__viewerTouches(360, 560);
                    el.dispatchEvent(new TouchEvent('touchmove', {
                        bubbles: true, cancelable: true,
                        touches: t1, targetTouches: t1, changedTouches: t1
                    }));
                }"""
            )
            await page.locator('[data-testid="zoom-badge"]').wait_for(state="visible")
            await page.wait_for_function(
                "(base) => document.querySelector('[data-testid=page-sheet]').getBoundingClientRect().width > base * 1.5",
                arg=base_w,
                timeout=5000,
            )
            pinch_badge = (await page.locator('[data-testid="zoom-badge"]').inner_text()).strip()
            pinch_w = await sheet_width(page)
            await page.evaluate(
                """() => {
                    const el = document.querySelector('[data-testid="viewer-scroller"]');
                    const t2 = window.__viewerTouches(300, 500);
                    el.dispatchEvent(new TouchEvent('touchmove', {
                        bubbles: true, cancelable: true,
                        touches: t2, targetTouches: t2, changedTouches: t2
                    }));
                    el.dispatchEvent(new TouchEvent('touchend', {
                        bubbles: true, cancelable: true,
                        touches: [], targetTouches: [], changedTouches: t2
                    }));
                }"""
            )
            pinch_scroll = await page.evaluate(
                "() => document.querySelector('[data-testid=viewer-scroller]').scrollLeft"
            )
            await page.locator('[data-testid="zoom-badge"]').click()
            await page.locator('[data-testid="zoom-badge"]').wait_for(state="detached")
            pinch_reset_w = await sheet_width(page)
            pinch_ok = (
                pinch_w > base_w * 1.3
                and pinch_badge == "200%"
                and pinch_scroll > 20
                and abs(pinch_reset_w - base_w) < 3
            )
            zoom_ok = (
                zoomed_w > base_w + 30
                and abs(back_w - base_w) < 3
                and big_w > base_w * 1.6
                and scroll_left > 20
                and abs(fit_w - base_w) < 3
                and wheel_w > base_w + 15
                and abs(reset_w - base_w) < 3
                and zoom_badge_ok
                and pinch_ok
            )
            zoom_detail = (
                f"base={base_w} zoom={zoomed_w} back={back_w} big={big_w} "
                f"scroll={scroll_left} wheel={wheel_w} reset={reset_w} "
                f"badge={badge_text} badge_y={badge_box['y'] if badge_box else None} "
                f"badge_reset={badge_reset_w} pinch={pinch_w}/{pinch_badge} "
                f"pinch_reset={pinch_reset_w}, two-finger pan moved horizontal scroll "
                f"to {round(pinch_scroll, 1)} px"
            )
            report.add(
                "Zoom with keyboard, Ctrl+wheel, pinch and pan, then click the zoom indicator.",
                f"Page width changed from {round(base_w, 1)} px to {round(zoomed_w, 1)} px "
                f"on Ctrl+= and back to {round(back_w, 1)} px on Ctrl+-; three further "
                f"Ctrl+= steps gave {round(big_w, 1)} px. Space-drag moved horizontal scroll "
                f"to {round(scroll_left, 1)} px. Ctrl+0 restored {round(fit_w, 1)} px; "
                f"Ctrl+wheel gave {round(wheel_w, 1)} px and Ctrl+0 restored {round(reset_w, 1)} px. "
                f"The indicator read \"{badge_text}\" at y={badge_box['y'] if badge_box else None} px; "
                f"clicking it hid the indicator and returned the width to {round(badge_reset_w, 1)} px. "
                f"A two-finger pinch changed the width to {round(pinch_w, 1)} px with indicator "
                f"\"{pinch_badge}\"; a two-finger pan moved horizontal scroll to "
                f"{round(pinch_scroll, 1)} px, and clicking the indicator restored "
                f"{round(pinch_reset_w, 1)} px."
            )

            # --- Quick browse: swipe up, drag previews, black dot returns ---
            await page.keyboard.press("ArrowLeft")
            await wait_counter(page, "Page 2 of 4")
            quick_open_ms = await open_quick_browse_drag(page)
            await page.wait_for_function(
                "() => document.querySelectorAll('[data-testid=quick-browse] img').length > 0",
                timeout=5000,
            )
            quick_cards = await page.locator('[data-testid="quick-browse"] [aria-label^="Open page"]').count()
            quick_previews = await page.locator('[data-testid="quick-browse"] img').count()
            quick_counter_start = await page.locator('[data-testid="quick-browse"]').inner_text()
            quick_start_value = await page.locator('[data-testid="quick-scrubber"]').get_attribute(
                "aria-valuenow"
            )
            scrub_box = await page.locator('[data-testid="quick-scrubber"]').bounding_box()
            scrub_y = scrub_box["y"] + scrub_box["height"] / 2
            await page.mouse.move(scrub_box["x"] + scrub_box["width"] * 0.2, scrub_y)
            await page.mouse.down()
            await page.mouse.move(scrub_box["x"] + scrub_box["width"] * 0.95, scrub_y, steps=8)
            await page.mouse.up()
            await wait_counter(page, "Page 4 of 4")
            quick_after_release = await counter_text(page)
            quick_selected_value = await page.locator('[data-testid="quick-scrubber"]').get_attribute(
                "aria-valuenow"
            )
            quick_still_open = await page.locator('[data-testid="quick-browse"]').is_visible()
            await page.locator('[data-testid="quick-dot"]').click()
            await wait_counter(page, "Page 2 of 4")
            quick_after_dot = await counter_text(page)
            await page.keyboard.press("Escape")
            quick_closed = await page.locator('[data-testid="quick-browse"]').count() == 0
            quick_ok = (
                quick_cards == 4
                and quick_previews > 0
                and "Page 2 of 4" in quick_counter_start
                and quick_start_value == "2"
                and quick_after_release == "Page 4 of 4"
                and quick_selected_value == "4"
                and quick_still_open
                and quick_after_dot == "Page 2 of 4"
                and quick_closed
            )
            pages_ok = next_disabled and persisted and quick_ok
            pages_detail = (
                f"next_disabled={next_disabled} persisted={persisted} quick={quick_ok} "
                f"cards={quick_cards} previews={quick_previews} release={quick_after_release} "
                f"dot={quick_after_dot}"
            )
            report.add(
                "Drag up from the bottom edge, drag the quick-browse scrubber to the right, then click the black dot and press Escape.",
                f"The quick-browse panel appeared {quick_open_ms} ms after the drag with "
                f"{quick_cards} page cards and {quick_previews} loaded preview images; the panel "
                f"text included \"Page 2 of 4\" and the scrubber value was {quick_start_value}. "
                f"Dragging the scrubber to the right and releasing opened \"{quick_after_release}\" "
                f"with the scrubber value {quick_selected_value}; the panel stayed visible: {quick_still_open}. "
                f"Clicking the black dot opened \"{quick_after_dot}\". Escape closed the panel: {quick_closed}."
            )

            # --- PDF: annot, copytext, links, toc, fit, quick previews ---
            pdf_open_started = time.perf_counter()
            await session.goto(f"/doc/{pdf_id}?page=2")
            await page.wait_for_selector(".textLayer span", timeout=15000)
            await page.wait_for_selector('[data-testid="ink-overlay"] svg', timeout=8000)
            pdf_open_ms = ms_since(pdf_open_started)
            pdf_counter = await counter_text(page)
            preload_pages = await page.locator("[data-preload-page]").evaluate_all(
                "els => els.map(e => e.getAttribute('data-preload-page'))"
            )
            text_span_count = await page.locator(".textLayer span").count()
            ink_box = await page.locator('[data-testid="ink-overlay"]').bounding_box()
            sheet_box = await page.locator('[data-testid="page-sheet"]').bounding_box()
            ink_style = await page.locator('[data-testid="ink-overlay"]').evaluate(
                "e => ({pointer: getComputedStyle(e).pointerEvents, path: e.querySelectorAll('path').length, z: getComputedStyle(e).zIndex})"
            )
            annot_ok = (
                ink_box is not None
                and sheet_box is not None
                and abs(ink_box["width"] - sheet_box["width"]) < 2
                and abs(ink_box["height"] - sheet_box["height"]) < 2
                and ink_style["path"] > 0
                and ink_style["pointer"] == "none"
            )
            check("view.annot", annot_ok, f"ink={ink_box} sheet={sheet_box} style={ink_style}")
            report.add(
                "Open the 3-page PDF at page 2.",
                f"The viewer showed \"{pdf_counter}\" in {pdf_open_ms} ms with "
                f"{text_span_count} text spans, {ink_style['path']} ink paths in an overlay "
                f"{round(ink_box['width'])}x{round(ink_box['height'])} px over a "
                f"{round(sheet_box['width'])}x{round(sheet_box['height'])} px page; the overlay "
                f"pointer-events value was \"{ink_style['pointer']}\" and z-index "
                f"{ink_style['z']}. Off-screen preload containers were present for PDF pages "
                f"{', '.join(preload_pages) if preload_pages else 'none'}."
            )

            # copytext
            text_info = await page.evaluate(
                """() => {
                    const layer = document.querySelector('.textLayer');
                    if (!layer) return {text: '', select: ''};
                    const spans = [...layer.querySelectorAll('span')];
                    const select = spans.map(s => getComputedStyle(s).userSelect || getComputedStyle(s).webkitUserSelect).join(',');
                    const range = document.createRange();
                    range.selectNodeContents(layer);
                    const sel = window.getSelection();
                    sel.removeAllRanges();
                    sel.addRange(range);
                    return {text: layer.innerText, select, selected: String(sel)};
                }"""
            )
            copy_ok = (
                "Selectable sentence alpha beta gamma" in text_info["text"]
                and "none" not in text_info["select"]
                and "Selectable sentence" in text_info["selected"]
            )
            check(
                "view.copytext",
                copy_ok,
                f"text={text_info['text'][:60]!r} selected={text_info['selected'][:40]!r} select={text_info['select'][:40]}",
            )
            report.add(
                "Select the text layer of the PDF page.",
                f"The layer exposed {len(text_info['text'])} characters beginning "
                f"\"{text_info['text'][:70].replace(chr(10), ' ')}\" and selected text "
                f"beginning \"{text_info['selected'][:70].replace(chr(10), ' ')}\"."
            )

            # links: external opens a new tab with noopener, internal changes page.
            await page.locator('.annotationLayer a[href^="https://example.com"]').wait_for()
            ext_attrs = await page.locator(
                '.annotationLayer a[href^="https://example.com"]'
            ).first.evaluate(
                "e => ({target: e.target, rel: e.rel, href: e.href})"
            )

            async def fulfil_example(route):
                await route.fulfill(
                    status=200,
                    content_type="text/html",
                    body="<html><body>external</body></html>",
                )

            await session.context.route("https://example.com/**", fulfil_example)
            popup = None
            opener_null = False
            popup_url = ""
            try:
                async with page.expect_popup(timeout=5000) as pop_info:
                    await page.locator(
                        '.annotationLayer a[href^="https://example.com"]'
                    ).first.click()
                popup = await pop_info.value
                await popup.wait_for_load_state("domcontentloaded")
                opener_null = await popup.evaluate("window.opener === null")
                popup_url = popup.url
            finally:
                if popup:
                    await popup.close()
                await session.context.unroute("https://example.com/**", fulfil_example)
            await page.locator('.annotationLayer a[href="#"]').first.click()
            await wait_counter(page, "Page 3 of 3")
            links_ok = (
                ext_attrs["target"] == "_blank"
                and "noopener" in ext_attrs["rel"]
                and ext_attrs["href"].startswith("https://example.com/viewer-link")
                and popup_url.startswith("https://example.com/viewer-link")
                and opener_null
            )
            check("view.links", links_ok, f"ext={ext_attrs} popup={popup_url} opener_null={opener_null}")
            report.add(
                "Click the external link on PDF page 2, then click the internal link on that page.",
                f"The external anchor had href \"{ext_attrs['href']}\", target "
                f"\"{ext_attrs['target']}\" and rel \"{ext_attrs['rel']}\". A new tab opened "
                f"at \"{popup_url}\" and its window.opener === null was {opener_null}. "
                f"Clicking the internal link changed the caption to \"{await counter_text(page)}\"."
            )

            # toc
            await page.get_by_role("button", name="Table of contents").click()
            toc = page.get_by_role("complementary", name="Table of contents")
            await toc.wait_for()
            toc_text = await toc.inner_text()
            toc_items = await toc.locator("ul button").all_inner_texts()
            await page.get_by_role("button", name="Details").click()
            await wait_counter(page, "Page 3 of 3")
            toc_page = await counter_text(page)
            await page.keyboard.press("Escape")
            toc_closed = await page.locator('aside[aria-label="Table of contents"]').count() == 0
            toc_ok = (
                "Introduction" in toc_text
                and "Details" in toc_text
                and toc_closed
            )
            check("view.toc", toc_ok, f"toc={toc_text!r} closed={toc_closed}")
            report.add(
                "Open the table-of-contents panel and click its second entry, then press Escape.",
                f"The panel listed {len(toc_items)} entries: {toc_items}. Clicking \"Details\" "
                f"moved the caption to \"{toc_page}\". After Escape the panel was present: "
                f"{not toc_closed}."
            )

            # PDF adjust view: fit to width / fit to height / custom view.
            base_pdf_w = await sheet_width(page)
            viewport_h = await page.evaluate("() => window.innerHeight")
            await page.get_by_role("button", name="Document settings").click()
            settings_dialog = page.get_by_role("dialog", name="Document settings")
            await settings_dialog.wait_for()
            settings_text = await settings_dialog.inner_text()
            fit_started = time.perf_counter()
            await settings_dialog.get_by_role("button", name="Fit to height").click()
            await page.wait_for_function(
                "(base) => document.querySelector('[data-testid=page-sheet]').getBoundingClientRect().width < base * 0.8",
                arg=base_pdf_w,
                timeout=5000,
            )
            fit_height_ms = ms_since(fit_started)
            fit_height_box = await page.locator('[data-testid="page-sheet"]').bounding_box()
            fit_height_badge = (
                (await page.locator('[data-testid="zoom-badge"]').inner_text()).strip()
                if await page.locator('[data-testid="zoom-badge"]').count()
                else ""
            )
            fit_height_pressed = await settings_dialog.get_by_role(
                "button", name="Fit to height"
            ).get_attribute("aria-pressed")
            await settings_dialog.get_by_role("button", name="Fit to width").click()
            await page.wait_for_function(
                "(base) => Math.abs(document.querySelector('[data-testid=page-sheet]').getBoundingClientRect().width - base) < 3",
                arg=base_pdf_w,
                timeout=5000,
            )
            fit_width_box = await page.locator('[data-testid="page-sheet"]').bounding_box()
            await settings_dialog.get_by_role("button", name="Custom view").click()
            custom_closed = await page.locator('[data-testid="document-settings"]').count() == 0
            await page.get_by_role("button", name="Document settings").click()
            await page.locator('[data-testid="document-settings"]').wait_for()
            await page.keyboard.press("Escape")
            settings_esc_closed = await page.locator('[data-testid="document-settings"]').count() == 0
            settings_lower = settings_text.lower()
            fit_ok = (
                "adjust view" in settings_lower
                and "fit to width" in settings_lower
                and "fit to height" in settings_lower
                and "custom view" in settings_lower
                and fit_height_pressed == "true"
                and fit_height_box["height"] <= viewport_h - 100
                and fit_height_box["width"] < base_pdf_w * 0.8
                and fit_height_badge.endswith("%")
                and abs(fit_width_box["width"] - base_pdf_w) < 3
                and custom_closed
                and settings_esc_closed
            )
            zoom_ok = zoom_ok and fit_ok
            zoom_detail += (
                f" fit={fit_ok} pdf_w={base_pdf_w} fit_h={fit_height_box['width']}x"
                f"{fit_height_box['height']} badge={fit_height_badge} viewport_h={viewport_h} "
                f"settings_esc={settings_esc_closed}"
            )
            report.add(
                "Open Document settings on the PDF and choose Fit to height, Fit to width and Custom view; reopen it and press Escape.",
                f"The panel text contained Adjust view, Fit to width, Fit to height and Custom view. "
                f"Fit to height took {fit_height_ms} ms and changed the page from "
                f"{round(base_pdf_w, 1)} px wide to {round(fit_height_box['width'], 1)}x"
                f"{round(fit_height_box['height'], 1)} px in a {viewport_h} px high window; the "
                f"zoom indicator read \"{fit_height_badge}\" and the Fit to height button "
                f"aria-pressed was \"{fit_height_pressed}\". Fit to width restored the width to "
                f"{round(fit_width_box['width'], 1)} px. Custom view closed the panel: {custom_closed}; "
                f"reopening and pressing Escape closed it: {settings_esc_closed}."
            )

            # PDF quick-browse previews are rendered from the PDF pages.
            await open_quick_browse_drag(page)
            await page.wait_for_function(
                "() => document.querySelectorAll('[data-testid=quick-browse] img').length > 0",
                timeout=8000,
            )
            pdf_quick_cards = await page.locator(
                '[data-testid="quick-browse"] [aria-label^="Open page"]'
            ).count()
            pdf_quick_imgs = await page.locator('[data-testid="quick-browse"] img').count()
            await page.keyboard.press("Escape")
            report.add(
                "Open quick browse on the PDF page and close it with Escape.",
                f"The panel showed {pdf_quick_cards} page cards and {pdf_quick_imgs} rendered raster preview images."
            )

            # --- Large PDF: only current and neighbour pages are rendered ---
            large_started = time.perf_counter()
            await session.goto(f"/doc/{large_id}?page=6")
            await page.wait_for_selector(".textLayer span", timeout=15000)
            await wait_counter(page, "Page 6 of 12")
            await page.wait_for_function(
                "() => document.querySelectorAll('[data-preload-page]').length >= 2",
                timeout=8000,
            )
            large_open_ms = ms_since(large_started)
            large_counter = await counter_text(page)
            large_rendered = await page.locator(".react-pdf__Page").count()
            large_preloads = await page.locator("[data-preload-page]").evaluate_all(
                "els => els.map(e => e.getAttribute('data-preload-page'))"
            )
            large_ok = (
                up_large["status"] == 200
                and large_counter == "Page 6 of 12"
                and large_rendered <= 3
                and sorted(large_preloads) == ["5", "7"]
            )
            report.add(
                "Open the 12-page PDF at page 6.",
                f"The caption read \"{large_counter}\" after {large_open_ms} ms. "
                f"The document contained {large_rendered} rendered page elements for the "
                f"12-page file; the off-screen preload containers were for PDF pages "
                f"{', '.join(large_preloads)}."
            )

            # --- EPUB without a synced PDF: message + working download ---
            await session.goto(f"/doc/{epub_id}")
            await page.get_by_text("This EPUB doesn't have a synced PDF yet").wait_for()
            download_link = page.get_by_role("link", name="Download EPUB")
            href = await download_link.get_attribute("href")
            download_attr = await download_link.get_attribute("download")
            async with page.expect_download(timeout=8000) as dl_info:
                await download_link.click()
            download = await dl_info.value
            dl_name = download.suggested_filename
            dl_path = await download.path()
            download_bytes = open(dl_path, "rb").read() if dl_path else b""
            epub_ok = (
                up_epub["status"] == 200
                and f"/ui/api/documents/{epub_id}/payload" in (href or "")
                and bool(download_attr)
                and dl_name.endswith(".epub")
                and download_bytes.startswith(b"PK")
            )
            epub_message = await page.get_by_text("This EPUB doesn't have a synced PDF yet").inner_text()
            report.add(
                "Open the EPUB document and click its download button.",
                f"The page displayed \"{epub_message}\" and a download link labelled "
                f"\"Download EPUB\" with download attribute \"{download_attr}\". "
                f"Clicking it produced file \"{dl_name}\" with {len(download_bytes)} bytes "
                f"starting with {download_bytes[:2]!r}."
            )
            # --- phone layout 390x844 ---
            await page.set_viewport_size({"width": 390, "height": 844})
            await session.goto(f"/doc/{pdf_id}?page=2")
            await page.wait_for_selector(".textLayer span", timeout=15000)
            metrics = await page.evaluate(
                """() => ({
                    sw: document.documentElement.scrollWidth,
                    iw: window.innerWidth,
                    bodySw: document.body.scrollWidth,
                })"""
            )
            phone_sheet = await page.locator('[data-testid="page-sheet"]').bounding_box()
            phone_pager = await page.locator('[data-testid="pager"]').bounding_box()
            phone_tools = await page.locator('button[aria-label="Search"]').bounding_box()
            phone_settings = await page.locator('button[aria-label="Document settings"]').bounding_box()
            mobile_ok = (
                metrics["sw"] <= metrics["iw"]
                and phone_sheet is not None
                and phone_sheet["x"] >= 0
                and phone_sheet["x"] + phone_sheet["width"] <= 390
                and phone_pager is not None
                and phone_pager["x"] >= 0
                and phone_pager["x"] + phone_pager["width"] <= 390
                and phone_tools is not None
                and phone_tools["x"] >= 0
                and phone_tools["x"] + phone_tools["width"] <= 390
                and phone_settings is not None
                and phone_settings["x"] >= 0
                and phone_settings["x"] + phone_settings["width"] <= 390
            )
            report.add(
                "Set the browser viewport to 390x844 and open PDF page 2.",
                f"Document width was {metrics['sw']} px with inner width {metrics['iw']} px; "
                f"the page occupied x={round(phone_sheet['x'], 1)}.."
                f"{round(phone_sheet['x'] + phone_sheet['width'], 1)} px, the pager "
                f"x={round(phone_pager['x'], 1)}..{round(phone_pager['x'] + phone_pager['width'], 1)} px, "
                f"and the Search button x={round(phone_tools['x'], 1)}.."
                f"{round(phone_tools['x'] + phone_tools['width'], 1)} px."
            )
            await page.set_viewport_size({"width": 1280, "height": 733})

            pages_ok = pages_ok and large_ok
            pages_detail += f" large={large_ok}"
            errors = list(session.console_errors)
            check(
                "view.open",
                open_ok and epub_ok and mobile_ok and len(errors) == 0,
                f"open={open_ok} epub={epub_ok} mobile={mobile_ok} detail={open_detail} dl={href} errors={errors[:2]}",
            )
            check("view.pages", pages_ok, pages_detail)
            check("view.zoom", zoom_ok, zoom_detail)
        finally:
            for doc_id in created_docs:
                try:
                    await api_json(page, f"/ui/api/documents/{doc_id}", "DELETE")
                except Exception:
                    pass
            if folder_id:
                try:
                    await api_json(page, f"/ui/api/documents/{folder_id}", "DELETE")
                except Exception:
                    pass
            report.write(os.environ.get("RMF_REPORT"))

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
