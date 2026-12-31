#!/usr/bin/env python3
"""End-to-end checks for piece 07-import (import button, drag and drop, images, progress, rmdoc)."""
import asyncio
import base64
import io
import json
import os
import struct
import sys
import tempfile
import uuid
import zipfile
import zlib
from pathlib import Path

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")
PNG_B64 = "iVBORw0KGgoAAAANSUhEUgAAABAAAAAMCAIAAADkharWAAAAF0lEQVR4nGO8U6HBQApgIkn1qIYRpAEAhJUBlFl0rIkAAAAASUVORK5CYII="
JPEG_B64 = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/2wBDAQkJCQwLDBgNDRgyIRwhMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjL/wAARCAAMABADASIAAhEBAxEB/8QAHwAAAQUBAQEBAQEAAAAAAAAAAAECAwQFBgcICQoL/8QAtRAAAgEDAwIEAwUFBAQAAAF9AQIDAAQRBRIhMUEGE1FhByJxFDKBkaEII0KxwRVS0fAkM2JyggkKFhcYGRolJicoKSo0NTY3ODk6Q0RFRkdISUpTVFVWV1hZWmNkZWZnaGlqc3R1dnd4eXqDhIWGh4iJipKTlJWWl5iZmqKjpKWmp6ipqrKztLW2t7i5usLDxMXGx8jJytLT1NXW19jZ2uHi4+Tl5ufo6erx8vP09fb3+Pn6/8QAHwEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcICQoL/8QAtREAAgECBAQDBAcFBAQAAQJ3AAECAxEEBSExBhJBUQdhcRMiMoEIFEKRobHBCSMzUvAVYnLRChYkNOEl8RcYGRomJygpKjU2Nzg5OkNERUZHSElKU1RVVldYWVpjZGVmZ2hpanN0dXZ3eHl6goOEhYaHiImKkpOUlZaXmJmaoqOkpaanqKmqsrO0tba3uLm6wsPExcbHyMnK0tPU1dbX2Nna4uPk5ebn6Onq8vP09fb3+Pn6/9oADAMBAAIRAxEAPwC7RRRXxh9mf//Z"


def make_pdf():
    objects = [
        "<< /Type /Catalog /Pages 2 0 R >>",
        "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
        "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] >>",
    ]
    buf = io.BytesIO()
    buf.write(b"%PDF-1.4\n")
    offsets = []
    for i, obj in enumerate(objects, start=1):
        offsets.append(buf.tell())
        buf.write(f"{i} 0 obj\n{obj}\nendobj\n".encode())
    xref = buf.tell()
    buf.write(f"xref\n0 {len(objects) + 1}\n0000000000 65535 f \n".encode())
    for off in offsets:
        buf.write(f"{off:010d} 00000 n \n".encode())
    buf.write(f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n".encode())
    return buf.getvalue()


def make_epub(title):
    container = """<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>"""
    opf = f"""<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>{title}</dc:title></metadata>
  <manifest>
    <item id="p1" href="p1.xhtml" media-type="application/xhtml+xml"/>
    <item id="p2" href="p2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine><itemref idref="p1"/><itemref idref="p2"/></spine>
</package>"""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("mimetype", "application/epub+zip")
        z.writestr("META-INF/container.xml", container)
        z.writestr("OEBPS/content.opf", opf)
    return buf.getvalue()


def make_rmdoc(name):
    doc_id = "11111111-2222-4333-8444-555555555555"
    meta = {
        "createdTime": "1700000000000",
        "deleted": False,
        "lastModified": "1700000000000",
        "lastOpened": "1700000000000",
        "lastOpenedPage": 0,
        "metadatamodified": False,
        "modified": False,
        "parent": "",
        "pinned": False,
        "synced": True,
        "type": "DocumentType",
        "version": 1,
        "visibleName": name,
        "futureField": {"kept": True},
    }
    content = {
        "cPages": {
            "lastOpened": {"timestamp": "1:1", "value": doc_id},
            "original": {"timestamp": "0:0", "value": -1},
            "pages": [
                {
                    "id": doc_id,
                    "idx": {"timestamp": "1:2", "value": "baa"},
                    "template": {"timestamp": "1:1", "value": "Blank"},
                }
            ],
        },
        "fileType": "notebook",
        "formatVersion": 2,
        "pageCount": 1,
        "unknownContentField": "kept",
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(doc_id + ".metadata", json.dumps(meta))
        z.writestr(doc_id + ".content", json.dumps(content))
        z.writestr(f"{doc_id}/{doc_id}.rm", b"")
    return buf.getvalue()


def make_huge_png_header():
    def chunk(kind, data):
        raw = kind + data
        return struct.pack(">I", len(data)) + raw + struct.pack(">I", zlib.crc32(raw) & 0xFFFFFFFF)
    ihdr = struct.pack(">IIBBBBB", 10000, 10000, 8, 6, 0, 0, 0)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IEND", b"")


async def api_library(page):
    return await page.evaluate(
        """async () => (await (await fetch('/ui/api/library')).json())"""
    )


async def api_post(page, path, payload):
    return await page.evaluate(
        """async ([path, payload]) => {
            const r = await fetch(path, {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify(payload)});
            return {status: r.status, body: await r.json().catch(() => null)};
        }""",
        [path, payload],
    )


async def api_delete(page, doc_id):
    await page.evaluate(
        """async (id) => fetch('/ui/api/documents/' + encodeURIComponent(id), {method:'DELETE'})""",
        doc_id,
    )


async def wait_done(page, name, timeout=15000, row_index=None):
    await page.wait_for_function(
        """([name, index]) => {
            const rows = Array.from(document.querySelectorAll('[data-import-item]'))
                .filter((el) => el.dataset.name === name);
            const row = index === null ? rows[rows.length - 1] : rows[index];
            return !!row && row.dataset.status === 'done';
        }""",
        arg=[name, row_index],
        timeout=timeout,
    )


async def upload_files(page, paths):
    await page.locator('input[aria-label="Import files"]').set_input_files([str(p) for p in paths])


async def drag_over(page, selector, names):
    await page.eval_on_selector(
        selector,
        """(el, names) => {
            const dt = new DataTransfer();
            for (const name of names) dt.items.add(new File(['x'], name, {type: 'application/pdf'}));
            for (const type of ['dragenter', 'dragover']) {
                el.dispatchEvent(new DragEvent(type, {bubbles: true, cancelable: true, dataTransfer: dt}));
            }
        }""",
        names,
    )


async def drop_files(page, selector, files):
    await page.eval_on_selector(
        selector,
        """(el, files) => {
            const dt = new DataTransfer();
            for (const f of files) {
                const binary = atob(f.b64);
                const bytes = new Uint8Array(binary.length);
                for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
                dt.items.add(new File([bytes], f.name, {type: f.type || 'application/octet-stream'}));
            }
            for (const type of ['dragenter', 'dragover', 'drop']) {
                el.dispatchEvent(new DragEvent(type, {bubbles: true, cancelable: true, dataTransfer: dt}));
            }
        }""",
        files,
    )


async def main():
    tag = "E2E7-" + uuid.uuid4().hex[:6]
    with tempfile.TemporaryDirectory() as tmpdir:
        tmp = Path(tmpdir)
        pdf_path = tmp / f"{tag}-Report.pdf"
        pdf_path.write_bytes(make_pdf())
        epub_path = tmp / f"{tag}-Book.epub"
        epub_path.write_bytes(make_epub(f"{tag}-Book"))
        png_path = tmp / f"{tag}-Photo.png"
        png_path.write_bytes(base64.b64decode(PNG_B64))
        jpg_path = tmp / f"{tag}-Scan.jpg"
        jpg_path.write_bytes(base64.b64decode(JPEG_B64))
        rmdoc_path = tmp / f"{tag}-Notebook.rmdoc"
        rmdoc_path.write_bytes(make_rmdoc(f"{tag}-Notebook"))
        bad_path = tmp / f"{tag}-Bad.txt"
        bad_path.write_text("not a supported document")
        huge_path = tmp / f"{tag}-Huge.png"
        huge_path.write_bytes(make_huge_png_header())
        folder_drop_pdf = tmp / f"{tag}-TileDrop.pdf"
        folder_drop_pdf.write_bytes(make_pdf())
        open_drop_pdf = tmp / f"{tag}-OpenDrop.pdf"
        open_drop_pdf.write_bytes(make_pdf())
        dup_pdf = tmp / f"{tag}-Dup.pdf"
        dup_pdf.write_bytes(make_pdf())
        cancel_pdf = tmp / f"{tag}-Cancel.pdf"
        cancel_pdf.write_bytes(make_pdf())

        async with logged_in(BASE) as session:
            page = session.page
            try:
                await session.goto("/")
                await page.locator('[data-testid="doc-grid"]').wait_for()

                # --- import.button: Import control, several files, PDF and EPUB ---
                input_el = page.locator('input[aria-label="Import files"]')
                multiple = await input_el.get_attribute("multiple")
                accept = await input_el.get_attribute("accept") or ""
                import_button = page.get_by_role("button", name="Import")
                await import_button.wait_for()
                button_ok = (
                    await import_button.is_visible()
                    and multiple is not None
                    and all(ext in accept for ext in [".pdf", ".epub", ".rmdoc", ".jpg", ".png"])
                )
                await upload_files(page, [pdf_path, epub_path])
                await wait_done(page, pdf_path.name, 20000)
                await wait_done(page, epub_path.name, 20000)
                lib = await api_library(page)
                entries = lib["entries"]
                pdf_entry = next((e for e in entries if e["name"] == f"{tag}-Report"), None)
                epub_entry = next((e for e in entries if e["name"] == f"{tag}-Book"), None)
                button_ok = (
                    button_ok
                    and pdf_entry is not None
                    and pdf_entry["type"] == "pdf"
                    and pdf_entry["parent"] == ""
                    and pdf_entry["pageCount"] == 1
                    and epub_entry is not None
                    and epub_entry["type"] == "epub"
                    and epub_entry["parent"] == ""
                    and epub_entry["pageCount"] == 2
                )
                check("import.button", button_ok, f"multiple={multiple} accept={accept} pdf={pdf_entry} epub={epub_entry}")

                # --- import.drop: overlay, Esc cancels, open folder and folder tile targets ---
                await page.locator('[data-testid="doc-grid"]').wait_for()
                await drag_over(page, "body", ["Dragged.pdf"])
                overlay = page.locator('[data-testid="drop-overlay"]')
                await overlay.wait_for()
                overlay_text = await overlay.inner_text()
                header_text = await page.get_by_role("banner").inner_text()
                overlay_ok = (
                    "Drop file to upload to reMarkable" in overlay_text
                    and "PDF" in overlay_text
                    and "Press esc or drag files out of window to cancel" in overlay_text
                    and "Drop file to upload to reMarkable" in header_text
                )
                await page.keyboard.press("Escape")
                esc_ok = await overlay.count() == 0

                created = await api_post(page, "/ui/api/folders", {"name": f"{tag}-Folder", "parentId": ""})
                folder_id = (created.get("body") or {}).get("ID") or (created.get("body") or {}).get("id")
                folder_ok = created["status"] == 200 and bool(folder_id)
                await page.reload()
                await page.locator(f'[data-drop-folder="{folder_id}"]').wait_for()

                # Drop onto the folder tile under the pointer.
                tile_files = [{
                    "name": folder_drop_pdf.name,
                    "b64": base64.b64encode(folder_drop_pdf.read_bytes()).decode(),
                    "type": "application/pdf",
                }]
                await drop_files(page, f'[data-drop-folder="{folder_id}"]', tile_files)
                await wait_done(page, folder_drop_pdf.name, 20000)

                # Drop into the currently open folder.
                await session.goto(f"/folder/{folder_id}")
                await page.get_by_role("heading", level=1, name=f"{tag}-Folder").wait_for()
                open_files = [{
                    "name": open_drop_pdf.name,
                    "b64": base64.b64encode(open_drop_pdf.read_bytes()).decode(),
                    "type": "application/pdf",
                }]
                await drop_files(page, "body", open_files)
                await wait_done(page, open_drop_pdf.name, 20000)

                lib = await api_library(page)
                tile_entry = next((e for e in lib["entries"] if e["name"] == f"{tag}-TileDrop"), None)
                open_entry = next((e for e in lib["entries"] if e["name"] == f"{tag}-OpenDrop"), None)
                drop_ok = (
                    overlay_ok
                    and esc_ok
                    and folder_ok
                    and tile_entry is not None
                    and tile_entry["parent"] == folder_id
                    and open_entry is not None
                    and open_entry["parent"] == folder_id
                )
                check(
                    "import.drop",
                    drop_ok,
                    f"overlay={overlay_ok} esc={esc_ok} folder={folder_ok} tile={tile_entry} open={open_entry}",
                )

                # --- import.image: JPG and PNG become one-page PDFs ---
                await session.goto("/")
                await upload_files(page, [png_path, jpg_path])
                await wait_done(page, png_path.name, 20000)
                await wait_done(page, jpg_path.name, 20000)
                lib = await api_library(page)
                img_results = []
                for name in [f"{tag}-Photo", f"{tag}-Scan"]:
                    entry = next((e for e in lib["entries"] if e["name"] == name), None)
                    if entry is None:
                        img_results.append((name, None))
                        continue
                    payload = await page.evaluate(
                        """async (id) => {
                            const r = await fetch('/ui/api/documents/' + encodeURIComponent(id) + '/payload');
                            const b = new Uint8Array(await r.arrayBuffer());
                            return {status: r.status, head: String.fromCharCode(...b.slice(0, 5))};
                        }""",
                        entry["id"],
                    )
                    img_results.append((entry, payload))
                image_ok = (
                    len(img_results) == 2
                    and all(
                        isinstance(item, tuple)
                        and isinstance(item[0], dict)
                        and item[0]["type"] == "pdf"
                        and item[0]["pageCount"] == 1
                        and item[1]["status"] == 200
                        and item[1]["head"] == "%PDF-"
                        for item in img_results
                    )
                )
                check("import.image", image_ok, f"images={img_results}")

                # --- rm.upload_rmdoc: rmdoc import with pages and unknown fields kept ---
                await upload_files(page, [rmdoc_path])
                await wait_done(page, rmdoc_path.name, 20000)
                lib = await api_library(page)
                rm_entry = next((e for e in lib["entries"] if e["name"] == f"{tag}-Notebook"), None)
                rm_pages = None
                if rm_entry:
                    rm_pages = await page.evaluate(
                        """async (id) => {
                            const r = await fetch('/ui/api/documents/' + encodeURIComponent(id) + '/pages');
                            return r.ok ? await r.json() : null;
                        }""",
                        rm_entry["id"],
                    )
                rmdoc_ok = (
                    rm_entry is not None
                    and rm_entry["type"] == "notebook"
                    and rm_entry["pageCount"] == 1
                    and rm_pages is not None
                    and rm_pages.get("fileType") == "notebook"
                    and len(rm_pages.get("pages") or []) == 1
                )
                check("rm.upload_rmdoc", rmdoc_ok, f"entry={rm_entry} pages={rm_pages}")

                # --- import.progress: unsupported, too large, duplicate, cancel and retry ---
                await upload_files(page, [bad_path, huge_path])
                bad_row = page.locator(
                    f'[data-import-item][data-name="{bad_path.name}"][data-status="error"]'
                )
                await bad_row.wait_for(timeout=10000)
                await page.locator(
                    f'[data-import-item][data-name="{huge_path.name}"][data-status="error"]'
                ).wait_for(timeout=10000)
                bad_text = await bad_row.inner_text()
                huge_text = await page.locator(
                    f'[data-import-item][data-name="{huge_path.name}"]'
                ).inner_text()
                lib = await api_library(page)
                no_bad = not any(e["name"] in (f"{tag}-Bad", f"{tag}-Huge") for e in lib["entries"])
                unsupported_ok = "Unsupported file type" in bad_text and no_bad
                too_large_ok = "File is too large" in huge_text and "too_large" not in bad_text

                # Duplicate: keep both then replace.
                await upload_files(page, [dup_pdf])
                await wait_done(page, dup_pdf.name, 20000)
                lib = await api_library(page)
                original = next(e for e in lib["entries"] if e["name"] == f"{tag}-Dup")
                await upload_files(page, [dup_pdf])
                dup_row = page.locator(f'[data-import-item][data-name="{dup_pdf.name}"]').last
                await dup_row.locator('button', has_text="Keep both").wait_for(timeout=10000)
                conflict_text = await dup_row.inner_text()
                dup_rows = await page.locator(f'[data-import-item][data-name="{dup_pdf.name}"]').count()
                await dup_row.get_by_role("button", name="Keep both").click()
                await wait_done(page, dup_pdf.name, 15000, dup_rows - 1)
                lib = await api_library(page)
                kept = [e for e in lib["entries"] if e["name"] in (f"{tag}-Dup", f"{tag}-Dup (1)")]
                keep_ok = (
                    "Already exists" in conflict_text
                    and len(kept) == 2
                    and any(e["name"] == f"{tag}-Dup (1)" for e in kept)
                )
                await upload_files(page, [dup_pdf])
                dup_row2 = page.locator(f'[data-import-item][data-name="{dup_pdf.name}"]').last
                await dup_row2.locator('button', has_text="Replace").wait_for(timeout=10000)
                dup_rows2 = await page.locator(f'[data-import-item][data-name="{dup_pdf.name}"]').count()
                await dup_row2.get_by_role("button", name="Replace").click()
                await wait_done(page, dup_pdf.name, 15000, dup_rows2 - 1)
                lib = await api_library(page)
                replaced = [e for e in lib["entries"] if e["name"] in (f"{tag}-Dup", f"{tag}-Dup (1)")]
                replace_ok = (
                    len(replaced) == 2
                    and all(e["id"] != original["id"] for e in replaced if e["name"] == f"{tag}-Dup")
                    and any(e["name"] == f"{tag}-Dup (1)" for e in replaced)
                )

                # Cancel and retry a held upload while the progress row is visible.
                release = asyncio.Event()
                hold = {"on": True}

                async def hold_upload(route):
                    held = hold["on"]
                    try:
                        if held:
                            await release.wait()
                            await route.abort()
                        else:
                            await route.continue_()
                    except Exception:
                        pass

                await page.route("**/ui/api/documents/upload", hold_upload)
                await upload_files(page, [cancel_pdf])
                cancel_row = page.locator(f'[data-import-item][data-name="{cancel_pdf.name}"]')
                await cancel_row.wait_for(timeout=15000)
                await cancel_row.locator('[role="progressbar"]').wait_for(timeout=5000)
                await cancel_row.get_by_role("button", name="Cancel").click()
                await page.locator(
                    f'[data-import-item][data-name="{cancel_pdf.name}"][data-status="cancelled"]'
                ).wait_for(timeout=10000)
                cancelled_text = await cancel_row.inner_text()
                hold["on"] = False
                release.set()
                await asyncio.sleep(0.25)
                await cancel_row.get_by_role("button", name="Retry").click()
                await wait_done(page, cancel_pdf.name, 20000)
                await page.unroute("**/ui/api/documents/upload")
                lib = await api_library(page)
                cancel_entry = next((e for e in lib["entries"] if e["name"] == f"{tag}-Cancel"), None)
                cancel_ok = (
                    "Cancelled" in cancelled_text
                    and cancel_entry is not None
                    and cancel_entry["type"] == "pdf"
                )

                check(
                    "import.progress",
                    unsupported_ok and too_large_ok and keep_ok and replace_ok and cancel_ok,
                    f"unsupported={unsupported_ok} large={too_large_ok} keep={keep_ok} replace={replace_ok} cancel={cancel_ok} bad={bad_text!r} huge={huge_text!r}",
                )

                # Phone layout and no horizontal overflow while overlay/panel are visible.
                await page.set_viewport_size({"width": 390, "height": 844})
                await session.goto("/")
                await drag_over(page, "body", ["Phone.pdf"])
                await overlay.wait_for()
                width_ok = await page.evaluate("document.documentElement.scrollWidth <= window.innerWidth + 1")
                overlay_box = await overlay.bounding_box()
                overlay_fit = overlay_box is not None and overlay_box["width"] <= 390
                await page.keyboard.press("Escape")
                phone_ok = width_ok and overlay_fit
                await page.set_viewport_size({"width": 1280, "height": 733})

                unexpected_errors = [
                    e for e in session.console_errors if "Failed to load resource" not in e
                ]
                check(
                    "import.progress",
                    phone_ok and len(unexpected_errors) == 0,
                    f"phone={phone_ok} errors={unexpected_errors[:3]}",
                )
            finally:
                # Clean up everything created by this test.
                try:
                    lib = await api_library(page)
                    entries = lib.get("entries", [])
                    for entry in entries:
                        if entry["name"].startswith(tag):
                            await api_delete(page, entry["id"])
                except Exception:
                    pass

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
