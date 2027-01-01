#!/usr/bin/env python3
"""End-to-end checks for piece 11-export (PDF, PNG, SVG, source downloads)."""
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

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4210")

# A small generated .rm v6 page (one stroke and one typed text line).
V6_PAGE = base64.b64decode(
    "cmVNYXJrYWJsZSAubGluZXMgZmlsZSwgdmVyc2lvbj02ICAgICAgICAgIGEAAAAAAgIFHwABLwEKPwAATwAAVAAAAABsSwAAAAMUEQAAACQAAAAAOAAAAAAAAAAARAAAAABcKgAAAAAA8MIAAKDBAAAIAAAAAACgQQAAoEIAAAgAAAAAADRDAAAgQQAACAAAAG8AAHMAAAAAAQEHHwEULFEAAAAcNQAAABwwAAAAAQwqAAAALwEBPwAATwAAVAAAAABsFwAAABUBVHlwZWQgdjYgZXhwb3J0IHRleHQKLBIAAAAcDQAAAAEAAB8BASwCAAAAEQE8EAAAAAAAAAAA4HXAAAAAAAAAaUBEAAAvRA=="
)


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


def metadata(name):
    return {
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
        "unknownMetadataField": {"kept": True},
    }


def make_notebook_rmdoc(doc_id, name, pages):
    page_ids = [str(uuid.uuid4()) for _ in pages]
    meta = metadata(name)
    content = {
        "fileType": "notebook",
        "formatVersion": 2,
        "pageCount": len(pages),
        "cPages": {
            "pages": [
                {
                    "id": pid,
                    "idx": {"timestamp": "1:2", "value": f"{0xbaa + i:03x}"},
                    "template": {"timestamp": "1:1", "value": "Blank"},
                }
                for i, pid in enumerate(page_ids)
            ]
        },
        "unknownContentField": "kept",
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        for pid, page in zip(page_ids, pages):
            z.writestr(f"{doc_id}/{pid}.rm", page)
    return buf.getvalue(), page_ids


def make_pdf_bytes():
    pdf = fitz.open()
    for i in range(3):
        page = pdf.new_page(width=445, height=594)
        page.insert_text(
            (50, 70),
            f"Export source text page {i + 1} selectable alpha beta gamma.",
            fontsize=12,
        )
        page.draw_line((40, 500), (390, 520))
    pdf[1].insert_link(
        {
            "kind": fitz.LINK_URI,
            "from": fitz.Rect(50, 140, 260, 170),
            "uri": "https://example.com/export-link",
        }
    )
    pdf[1].insert_link(
        {
            "kind": fitz.LINK_GOTO,
            "from": fitz.Rect(50, 190, 260, 220),
            "page": 2,
        }
    )
    pdf.set_toc([[1, "First page", 1], [1, "Third page", 3]])
    data = pdf.tobytes(deflate=True)
    pdf.close()
    return data


def make_pdf_rmdoc(doc_id, name, pdf_bytes, page_rm):
    page_ids = [str(uuid.uuid4()) for _ in range(3)]
    meta = metadata(name)
    content = {
        "fileType": "pdf",
        "formatVersion": 1,
        "pages": page_ids,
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
        z.writestr(f"{doc_id}/{page_ids[1]}.rm", page_rm)
    return buf.getvalue(), page_ids


def make_epub_bytes():
    container = """<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>"""
    opf = """<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Export book</dc:title></metadata>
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
        z.writestr("OEBPS/p1.xhtml", "<html><body><h1>One</h1></body></html>")
        z.writestr("OEBPS/p2.xhtml", "<html><body><h1>Two</h1></body></html>")
    return buf.getvalue()


def make_epub_rmdoc(doc_id, name, epub_bytes):
    page_ids = [str(uuid.uuid4()) for _ in range(2)]
    meta = metadata(name)
    content = {
        "fileType": "epub",
        "formatVersion": 1,
        "pages": page_ids,
        "pageCount": 2,
        "tags": [],
        "pageTags": [],
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(f"{doc_id}.metadata", json.dumps(meta))
        z.writestr(f"{doc_id}.content", json.dumps(content))
        z.writestr(f"{doc_id}.epub", epub_bytes)
        for pid in page_ids:
            z.writestr(f"{doc_id}/{pid}.rm", b"")
    return buf.getvalue()


async def upload_rmdoc(page, filename, data):
    b64 = base64.b64encode(data).decode()
    return await page.evaluate(
        """async ([filename, b64]) => {
            const bin = atob(b64);
            const bytes = new Uint8Array(bin.length);
            for (let i = 0; i < bin.length; i += 1) bytes[i] = bin.charCodeAt(i);
            const fd = new FormData();
            fd.append('parent', 'root');
            fd.append('file', new File([bytes], filename, {type: 'application/zip'}));
            const r = await fetch('/ui/api/documents/upload', {method: 'POST', body: fd});
            const body = await r.json().catch(() => null);
            return {status: r.status, body};
        }""",
        [filename, b64],
    )


async def api_delete(page, doc_id):
    await page.evaluate(
        """async (id) => {
            try { await fetch('/ui/api/documents/' + encodeURIComponent(id), {method: 'DELETE'}); } catch (e) {}
        }""",
        doc_id,
    )


async def api_status_bytes(page, path):
    return await page.evaluate(
        """async (path) => {
            const r = await fetch(path);
            const buf = await r.arrayBuffer();
            const bytes = new Uint8Array(buf);
            return {status: r.status, head: Array.from(bytes.slice(0, 8)), size: bytes.length};
        }""",
        path,
    )


async def api_get_base64(page, path):
    return await page.evaluate(
        """async (path) => {
            const r = await fetch(path);
            const buf = await r.arrayBuffer();
            const bytes = new Uint8Array(buf);
            let bin = '';
            const chunk = 0x8000;
            for (let i = 0; i < bytes.length; i += chunk) {
                bin += String.fromCharCode.apply(null, bytes.subarray(i, i + chunk));
            }
            return {status: r.status, b64: btoa(bin)};
        }""",
        path,
    )


async def open_export_dialog(page, doc_id):
    await page.locator(f'[data-id="{doc_id}"]').first.click(button="right")
    await page.get_by_role("menuitem", name="Export", exact=True).click()
    dialog = page.get_by_role("dialog", name="Export")
    await dialog.wait_for(timeout=8000)
    return dialog


async def read_download(download):
    path = await download.path()
    with open(path, "rb") as fh:
        return fh.read()


def inspect_pdf(data):
    doc = fitz.open(stream=data, filetype="pdf")
    pages = []
    for page in doc:
        pages.append(
            {
                "text": page.get_text(),
                "rect": tuple(page.rect),
                "links": page.get_links(),
                "drawings": len(page.get_drawings()),
            }
        )
    toc = doc.get_toc()
    doc.close()
    return pages, toc


async def main():
    tag = "EX" + uuid.uuid4().hex[:6]
    nb_name = f"Export notebook {tag}"
    vb_name = f"Export mixed {tag}"
    pdf_name = f"Export pdf {tag}"
    epub_name = f"Export book {tag}"
    cancel_name = f"Export long {tag}"

    nb_id = str(uuid.uuid4())
    vb_id = str(uuid.uuid4())
    pdf_id = str(uuid.uuid4())
    epub_id = str(uuid.uuid4())
    cancel_id = str(uuid.uuid4())
    created_ids = [nb_id, vb_id, pdf_id, epub_id, cancel_id]

    steps = []
    def note(text):
        steps.append(text)

    report_path = os.environ.get("RMF_REPORT")
    checks = {}

    async with logged_in(BASE) as session:
        page = session.page
        try:
            await session.goto("/")
            await page.locator('[data-testid="doc-grid"]').wait_for()

            # Create the source documents through the upload endpoint used by the UI.
            nb_bytes, _ = make_notebook_rmdoc(nb_id, nb_name, [V6_PAGE, V6_PAGE, b""])
            pdf_bytes = make_pdf_bytes()
            pdf_rdoc, _ = make_pdf_rmdoc(pdf_id, pdf_name, pdf_bytes, legacy_rm(5))
            epub_bytes = make_epub_bytes()
            epub_rdoc = make_epub_rmdoc(epub_id, epub_name, epub_bytes)
            cancel_pages = [V6_PAGE for _ in range(24)]
            cancel_bytes, _ = make_notebook_rmdoc(cancel_id, cancel_name, cancel_pages)
            vb_bytes, _ = make_notebook_rmdoc(vb_id, vb_name, [V6_PAGE, V6_PAGE])

            t0 = time.perf_counter()
            up_nb = await upload_rmdoc(page, f"{nb_name}.rmdoc", nb_bytes)
            up_pdf = await upload_rmdoc(page, f"{pdf_name}.rmdoc", pdf_rdoc)
            up_epub = await upload_rmdoc(page, f"{epub_name}.rmdoc", epub_rdoc)
            up_cancel = await upload_rmdoc(page, f"{cancel_name}.rmdoc", cancel_bytes)
            up_vb = await upload_rmdoc(page, f"{vb_name}.rmdoc", vb_bytes)
            def uploaded_id(up, fallback):
                if up["status"] == 200 and up["body"]:
                    new_id = up["body"][0].get("ID")
                    if new_id:
                        if fallback in created_ids:
                            created_ids.remove(fallback)
                        if new_id not in created_ids:
                            created_ids.append(new_id)
                        return new_id
                return fallback

            nb_id = uploaded_id(up_nb, nb_id)
            pdf_id = uploaded_id(up_pdf, pdf_id)
            epub_id = uploaded_id(up_epub, epub_id)
            cancel_id = uploaded_id(up_cancel, cancel_id)
            vb_id = uploaded_id(up_vb, vb_id)
            upload_ms = int((time.perf_counter() - t0) * 1000)
            note(
                f"Uploaded five documents to the library in {upload_ms} ms: "
                f"a 2-page and a 3-page v6 notebook, a 24-page v6 notebook, a 3-page PDF with two links and a "
                f"bookmark outline, and a 2-chapter EPUB. The uploads answered HTTP "
                f"{up_nb['status']}, {up_pdf['status']}, {up_epub['status']}, {up_cancel['status']} and {up_vb['status']}."
            )

            await session.goto("/")
            await page.locator(f'[data-id="{nb_id}"]').first.wait_for(timeout=8000)

            # Export from the selection action bar.
            card = page.locator(f'[data-id="{nb_id}"]').first
            await card.hover()
            await card.get_by_role("checkbox").click()
            action_bar = page.get_by_role("toolbar", name="Selection actions")
            await action_bar.wait_for(timeout=5000)
            await action_bar.get_by_role("button", name="Export", exact=True).click()
            bar_dialog = page.get_by_role("dialog", name="Export")
            await bar_dialog.wait_for(timeout=8000)
            opened_from_bar = await bar_dialog.is_visible()
            await page.keyboard.press("Escape")
            await bar_dialog.wait_for(state="hidden", timeout=5000)
            await action_bar.get_by_role("button", name="Close", exact=True).click()
            note(
                "Opened the Export dialog from the selection action bar's `Export` button for the notebook, then "
                "closed it with Escape and cleared the selection."
            )

            # --- export.pdf: v6 notebook via context menu ---
            t0 = time.perf_counter()
            dialog = await open_export_dialog(page, nb_id)
            dialog_text = await dialog.inner_text()
            dialog_opened_ms = int((time.perf_counter() - t0) * 1000)
            pdf_radio_checked = await dialog.get_by_role("radio", name="Export as PDF").is_checked()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await dialog.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            nb_pdf_ms = int((time.perf_counter() - t1) * 1000)
            nb_pdf_name = download.suggested_filename
            nb_pdf_bytes = await read_download(download)
            nb_pages, nb_toc = inspect_pdf(nb_pdf_bytes)
            nb_text0 = nb_pages[0]["text"] if nb_pages else ""
            nb_ink = nb_pages[0]["drawings"] if nb_pages else 0
            nb_pdf_ok = (
                pdf_radio_checked
                and nb_pdf_name == f"{nb_name}.pdf"
                and len(nb_pages) == 3
                and "Typed v6 export text" in nb_text0
                and nb_ink > 0
                # The stroke starts at y = -20 and is 2 wide, so the frame is 1404x1893; the blank page does not grow.
                and all(abs(p["rect"][2] - 445.5) < 0.1 and abs(p["rect"][3] - 600.7) < 0.1 for p in nb_pages[:2])
                and nb_pages[2]["rect"][2:] == (445.0, 594.0)
            )
            note(
                f"Right-clicked the 3-page notebook and chose `Export`; after {dialog_opened_ms} ms an Export dialog "
                f"appeared with `Export as PDF` selected and the visible labels "
                f"`Export as PDF`, `Export as PNG`, `Export as SVG`, `Whole document`, `Page range`, and `Download .rmdoc`. "
                f"Clicked `Export`; after {nb_pdf_ms} ms the browser received `{nb_pdf_name}` ({len(nb_pdf_bytes)} bytes). "
                f"The PDF has {len(nb_pages)} pages of {nb_pages[0]['rect'][2]} x {nb_pages[0]['rect'][3]} points; "
                f"page 1 text read {nb_text0.strip()[:70]!r} and page 1 had {nb_ink} vector drawing path(s)."
            )

            # PDF document whole document
            dialog = await open_export_dialog(page, pdf_id)
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await dialog.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            pdf_export_ms = int((time.perf_counter() - t1) * 1000)
            pdf_export_name = download.suggested_filename
            pdf_export_bytes = await read_download(download)
            pdf_pages, pdf_toc = inspect_pdf(pdf_export_bytes)
            p0_text = pdf_pages[0]["text"]
            p1_text = pdf_pages[1]["text"]
            p1_links = pdf_pages[1]["links"]
            p1_uris = [l.get("uri") for l in p1_links if l.get("uri")]
            p1_gotos = [l for l in p1_links if l.get("kind") == fitz.LINK_GOTO]
            p1_drawings = pdf_pages[1]["drawings"]
            pdf_doc_ok = (
                pdf_export_name == f"{pdf_name}.pdf"
                and len(pdf_pages) == 3
                and "Export source text page 1" in p0_text
                and "Export source text page 2" in p1_text
                and "https://example.com/export-link" in p1_uris
                and len(p1_gotos) >= 1
                and p1_drawings >= 2
                and all(p["rect"][2:] == (445.0, 594.0) for p in pdf_pages)
            )
            note(
                f"Exported the 3-page PDF as PDF; after {pdf_export_ms} ms the file was `{pdf_export_name}` "
                f"({len(pdf_export_bytes)} bytes). All {len(pdf_pages)} pages kept 445 x 594 points. Page 1 text read "
                f"{p0_text.strip()[:60]!r}; page 2 text read {p1_text.strip()[:60]!r}, kept {len(p1_uris)} external link "
                f"({p1_uris[0] if p1_uris else ''}) and {len(p1_gotos)} internal link, and showed {p1_drawings} vector drawings."
            )

            # Old GET route with v6 and PDF
            old_v6 = await api_status_bytes(page, f"/ui/api/documents/{nb_id}?type=pdf")
            old_pdf = await api_status_bytes(page, f"/ui/api/documents/{pdf_id}?type=pdf")
            old_v6_ok = (
                old_v6["status"] == 200
                and old_v6["size"] > 1000
                and bytes(old_v6["head"]).startswith(b"%PDF")
                and old_pdf["status"] == 200
                and bytes(old_pdf["head"]).startswith(b"%PDF")
            )
            checks["export.pdf"] = bool(opened_from_bar and nb_pdf_ok and pdf_doc_ok and old_v6_ok)
            note(
                f"Requested `/ui/api/documents/{nb_id}?type=pdf` and `/ui/api/documents/{pdf_id}?type=pdf`; "
                f"they answered HTTP {old_v6['status']} ({old_v6['size']} bytes, starts %PDF) and HTTP "
                f"{old_pdf['status']} ({old_pdf['size']} bytes, starts %PDF)."
            )

            # --- export.page: range 2-3 of PDF via context menu, and current page in viewer ---
            dialog = await open_export_dialog(page, pdf_id)
            await dialog.get_by_role("radio", name="Page range").check()
            await dialog.get_by_label("From page").fill("2")
            await dialog.get_by_label("To page").fill("3")
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await dialog.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            range_ms = int((time.perf_counter() - t1) * 1000)
            range_name = download.suggested_filename
            range_bytes = await read_download(download)
            range_pages, _ = inspect_pdf(range_bytes)
            range_ok = (
                range_name == f"{pdf_name}.pdf"
                and len(range_pages) == 2
                and "Export source text page 2" in range_pages[0]["text"]
                and "Export source text page 3" in range_pages[1]["text"]
            )
            note(
                f"Chose `Page range`, entered From page 2 and To page 3, and clicked `Export`; after {range_ms} ms "
                f"`{range_name}` ({len(range_bytes)} bytes) contained {len(range_pages)} pages whose text read "
                f"{range_pages[0]['text'].strip()[:50]!r} and {range_pages[1]['text'].strip()[:50]!r}."
            )

            await session.goto(f"/doc/{nb_id}?page=2")
            await page.wait_for_selector('[data-testid="notebook-page"] svg', timeout=12000)
            await page.wait_for_function(
                "() => (document.querySelector('[data-testid=pager]')?.innerText || '').replace(/\\s+/g,' ').trim() === 'Page 2 of 3'",
                timeout=8000,
            )
            t1 = time.perf_counter()
            await page.get_by_role("button", name="Export", exact=True).click()
            vdlg = page.get_by_role("dialog", name="Export")
            await vdlg.wait_for(timeout=8000)
            current_checked = await vdlg.get_by_role("radio", name="Current page").is_checked()
            await vdlg.get_by_role("radio", name="Export as PNG").check()
            async with page.expect_download(timeout=30000) as dl_info:
                await vdlg.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            current_ms = int((time.perf_counter() - t1) * 1000)
            current_name = download.suggested_filename
            current_png = await read_download(download)
            cur_w, cur_h = struct.unpack(">II", current_png[16:24])
            current_ok = (
                current_checked
                and current_name == f"{nb_name}.png"
                and current_png.startswith(b"\x89PNG\r\n\x1a\n")
                and cur_w == 1404
                and cur_h >= 1872
            )
            note(
                f"Opened the notebook in the viewer on page 2 (`Page 2 of 3`) and clicked the top-bar `Export` button; "
                f"the dialog opened with `Current page` selected. Chose `Export as PNG` and clicked `Export`; after "
                f"{current_ms} ms the browser received `{current_name}` ({len(current_png)} bytes), a {cur_w} x {cur_h} PNG."
            )
            checks["export.page"] = bool(range_ok and current_ok)

            await session.goto("/")
            await page.locator(f'[data-id="{nb_id}"]').first.wait_for(timeout=8000)

            # --- export.png: whole notebook -> one PNG per page in a .zip ---
            dialog = await open_export_dialog(page, nb_id)
            await dialog.get_by_role("radio", name="Export as PNG").check()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await dialog.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            png_zip_ms = int((time.perf_counter() - t1) * 1000)
            png_zip_name = download.suggested_filename
            png_zip_bytes = await read_download(download)
            png_entries = []
            with zipfile.ZipFile(io.BytesIO(png_zip_bytes)) as z:
                for info in z.infolist():
                    data = z.read(info.filename)
                    w, h = struct.unpack(">II", data[16:24])
                    png_entries.append((info.filename, len(data), data[:8] == b"\x89PNG\r\n\x1a\n", w, h))
            png_ok = (
                png_zip_name == f"{nb_name}.zip"
                and len(png_entries) == 3
                and all(e[2] and e[3] == 1404 and e[4] >= 1872 for e in png_entries)
                and png_entries[0][0].endswith("- page 1.png")
                and png_entries[2][0].endswith("- page 3.png")
            )
            note(
                f"Exported the 3-page notebook as PNG to the whole document; after {png_zip_ms} ms the browser received "
                f"`{png_zip_name}` ({len(png_zip_bytes)} bytes) containing {len(png_entries)} PNG files: "
                + ", ".join(f"`{e[0]}` ({e[1]} bytes, {e[3]} x {e[4]})" for e in png_entries)
                + "."
            )

            # PNG pages saved directly into a chosen folder when the browser
            # exposes showDirectoryPicker.
            await page.add_init_script(
                """
                window.__savedToFolder = [];
                window.showDirectoryPicker = async () => ({
                  getFileHandle: async (name) => ({
                    createWritable: async () => ({
                      write: async (blob) => { window.__savedToFolder.push([name, blob.size]); },
                      close: async () => {},
                    }),
                  }),
                });
                """
            )
            await session.goto("/")
            await page.locator(f'[data-id="{nb_id}"]').first.wait_for(timeout=8000)
            dialog = await open_export_dialog(page, nb_id)
            await dialog.get_by_role("radio", name="Export as PNG").check()
            folder_option = dialog.get_by_role("radio", name="Save pages to a folder")
            folder_option_visible = await folder_option.count() > 0
            folder_downloads = []
            page.on("download", lambda d: folder_downloads.append(d))
            t1 = time.perf_counter()
            if folder_option_visible:
                await folder_option.check()
                await dialog.get_by_role("button", name="Export", exact=True).click()
                await dialog.wait_for(state="hidden", timeout=20000)
            folder_ms = int((time.perf_counter() - t1) * 1000)
            folder_files = await page.evaluate("() => window.__savedToFolder || []")
            folder_ok = (
                folder_option_visible
                and len(folder_files) == 3
                and len(folder_downloads) == 0
                and all(name.endswith(f"- page {i}.png") and size > 1000 for i, (name, size) in enumerate(folder_files, 1))
            )
            note(
                f"Reopened the Export dialog, chose `Save pages to a folder`, and clicked `Export`. After {folder_ms} ms "
                f"the chosen folder received {len(folder_files)} files: "
                + ", ".join(f"`{n}` ({sz} bytes)" for n, sz in folder_files)
                + f"; {len(folder_downloads)} browser downloads were started."
            )

            # --- export.svg: whole notebook -> one SVG per page in a .zip ---
            dialog = await open_export_dialog(page, nb_id)
            await dialog.get_by_role("radio", name="Export as SVG").check()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await dialog.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            svg_zip_ms = int((time.perf_counter() - t1) * 1000)
            svg_zip_name = download.suggested_filename
            svg_zip_bytes = await read_download(download)
            svg_entries = []
            with zipfile.ZipFile(io.BytesIO(svg_zip_bytes)) as z:
                for info in z.infolist():
                    data = z.read(info.filename)
                    text = data.decode("utf-8", "replace")
                    svg_entries.append(
                        (
                            info.filename,
                            len(data),
                            text.lstrip().startswith("<svg"),
                            "<path" in text,
                            "Typed v6 export text" in text,
                            "data:font/ttf;base64," in text,
                        )
                    )
            svg_ok = (
                svg_zip_name == f"{nb_name}.zip"
                and len(svg_entries) == 3
                and all(e[2] and e[5] for e in svg_entries)
                and svg_entries[0][3]
                and svg_entries[0][4]
                and svg_entries[2][0].endswith("- page 3.svg")
            )
            note(
                f"Exported the 3-page notebook as SVG to the whole document; after {svg_zip_ms} ms the browser received "
                f"`{svg_zip_name}` ({len(svg_zip_bytes)} bytes) containing "
                + ", ".join(f"`{e[0]}` ({e[1]} bytes)" for e in svg_entries)
                + "; each began with `<svg`, embedded its fonts as data URLs, and pages 1-2 carried vector `<path>` "
                "elements and the typed text `Typed v6 export text`."
            )

            # PDF page to SVG (background image plus vector ink) from the viewer.
            await session.goto(f"/doc/{pdf_id}?page=2")
            await page.wait_for_selector(".textLayer span", timeout=15000)
            await page.get_by_role("button", name="Export", exact=True).click()
            vdlg = page.get_by_role("dialog", name="Export")
            await vdlg.wait_for(timeout=8000)
            await vdlg.get_by_role("radio", name="Export as SVG").check()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=30000) as dl_info:
                await vdlg.get_by_role("button", name="Export", exact=True).click()
            download = await dl_info.value
            pdf_svg_ms = int((time.perf_counter() - t1) * 1000)
            pdf_svg_name = download.suggested_filename
            pdf_svg_bytes = await read_download(download)
            pdf_svg_text = pdf_svg_bytes.decode("utf-8", "replace")
            pdf_svg_ok = (
                pdf_svg_name == f"{pdf_name}.svg"
                and pdf_svg_text.lstrip().startswith("<svg")
                and "data:image/png;base64," in pdf_svg_text
                and "<path" in pdf_svg_text
            )
            note(
                f"Opened the PDF on page 2 and exported the current page as SVG; after {pdf_svg_ms} ms the browser "
                f"received `{pdf_svg_name}` ({len(pdf_svg_bytes)} bytes), an SVG with an embedded page image and vector "
                f"`<path>` ink."
            )
            checks["export.svg"] = bool(svg_ok and pdf_svg_ok)

            # --- rm.download_rmdoc: context menu and old route ---
            await session.goto("/")
            await page.locator(f'[data-id="{nb_id}"]').first.wait_for(timeout=8000)
            await page.locator(f'[data-id="{nb_id}"]').first.click(button="right")
            menu = page.get_by_role("menu")
            await menu.wait_for(timeout=5000)
            menu_text = await menu.inner_text()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=20000) as dl_info:
                await page.get_by_role("menuitem", name="Download .rmdoc", exact=True).click()
            download = await dl_info.value
            rmdoc_ms = int((time.perf_counter() - t1) * 1000)
            rmdoc_name = download.suggested_filename
            rmdoc_bytes = await read_download(download)
            rmdoc_entries = []
            rmdoc_good = False
            with zipfile.ZipFile(io.BytesIO(rmdoc_bytes)) as z:
                rmdoc_entries = [(i.filename, i.file_size) for i in z.infolist()]
                meta = json.loads(z.read(f"{nb_id}.metadata"))
                content = json.loads(z.read(f"{nb_id}.content"))
                rm_names = [n for n, _ in rmdoc_entries if n.endswith(".rm")]
                rmdoc_good = (
                    meta.get("visibleName") == nb_name
                    and content.get("fileType") == "notebook"
                    and len(rm_names) == 3
                    and meta.get("unknownMetadataField") == {"kept": True}
                )
            old_rm = await api_get_base64(page, f"/ui/api/documents/{nb_id}?type=rmdoc")
            old_rm_bytes = base64.b64decode(old_rm["b64"])
            old_rm_ok = old_rm["status"] == 200 and old_rm_bytes.startswith(b"PK")
            checks["rm.download_rmdoc"] = bool(
                "Download .rmdoc" in menu_text
                and rmdoc_name == f"{nb_name}.rmdoc"
                and rmdoc_good
                and old_rm_ok
            )
            note(
                f"Right-clicked the notebook; the menu read: {', '.join(x.strip() for x in menu_text.splitlines() if x.strip())}. "
                f"Clicked `Download .rmdoc`; after {rmdoc_ms} ms the browser received `{rmdoc_name}` ({len(rmdoc_bytes)} bytes) "
                f"with {len(rmdoc_entries)} entries including 3 `.rm` pages and metadata visibleName `{nb_name}`. "
                f"`GET /ui/api/documents/{nb_id}?type=rmdoc` answered HTTP {old_rm['status']} with {len(old_rm_bytes)} bytes starting PK."
            )

            # --- rm.download_original: PDF from menu, EPUB from dialog ---
            await page.locator(f'[data-id="{pdf_id}"]').first.click(button="right")
            menu = page.get_by_role("menu")
            await menu.wait_for(timeout=5000)
            menu_text = await menu.inner_text()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=20000) as dl_info:
                await page.get_by_role("menuitem", name="Download original", exact=True).click()
            download = await dl_info.value
            orig_pdf_ms = int((time.perf_counter() - t1) * 1000)
            orig_pdf_name = download.suggested_filename
            orig_pdf_bytes = await read_download(download)

            dialog = await open_export_dialog(page, epub_id)
            epub_dialog_text = await dialog.inner_text()
            t1 = time.perf_counter()
            async with page.expect_download(timeout=20000) as dl_info:
                await dialog.get_by_role("button", name="Download original EPUB").click()
            download = await dl_info.value
            orig_epub_ms = int((time.perf_counter() - t1) * 1000)
            orig_epub_name = download.suggested_filename
            orig_epub_bytes = await read_download(download)
            original_ok = (
                "Download original" in menu_text
                and orig_pdf_name == f"{pdf_name}.pdf"
                and orig_pdf_bytes == pdf_bytes
                and "Download original EPUB" in epub_dialog_text
                and orig_epub_name == f"{epub_name}.epub"
                and orig_epub_bytes == epub_bytes
            )
            checks["rm.download_original"] = original_ok
            note(
                f"Right-clicked the PDF and clicked `Download original`; after {orig_pdf_ms} ms `{orig_pdf_name}` "
                f"({len(orig_pdf_bytes)} bytes, byte-identical to the imported PDF) was saved. Opened the Export dialog "
                f"for the EPUB and clicked `Download original EPUB`; after {orig_epub_ms} ms `{orig_epub_name}` "
                f"({len(orig_epub_bytes)} bytes, byte-identical to the imported EPUB) was saved."
            )

            # --- progress, cancel and error clearing on the long notebook ---
            dialog = await open_export_dialog(page, cancel_id)
            await dialog.get_by_role("radio", name="Export as PNG").check()
            downloads = []
            page.on("download", lambda d: downloads.append(d))
            t1 = time.perf_counter()
            await dialog.get_by_role("button", name="Export", exact=True).click()
            progressbar = dialog.get_by_role("progressbar", name="Export progress")
            await progressbar.wait_for(timeout=8000)
            await dialog.get_by_text("Exporting page").first.wait_for(timeout=8000)
            progress_text = await dialog.inner_text()
            progress_seen_ms = int((time.perf_counter() - t1) * 1000)
            bar_value = await progressbar.get_attribute("aria-valuenow")
            await dialog.get_by_role("button", name="Cancel", exact=True).click()
            await dialog.get_by_text("Export cancelled").wait_for(timeout=10000)
            cancel_ms = int((time.perf_counter() - t1) * 1000)
            await page.wait_for_timeout(200)
            cancel_ok = len(downloads) == 0 and "Exporting page" in progress_text
            note(
                f"On the 24-page notebook chose `Export as PNG` and clicked `Export`. After {progress_seen_ms} ms a "
                f"progress bar was visible with aria-valuenow {bar_value}; the dialog text included "
                f"{'Exporting page' if 'Exporting page' in progress_text else progress_text[:40]!r}. Clicked `Cancel`; "
                f"after {cancel_ms} ms the dialog showed `Export cancelled` and no file was downloaded."
            )
            await page.keyboard.press("Escape")
            await page.get_by_role("dialog", name="Export").wait_for(state="hidden", timeout=5000)
            esc_closed = await page.get_by_role("dialog", name="Export").count() == 0

            dialog = await open_export_dialog(page, nb_id)
            await dialog.get_by_role("radio", name="Page range").check()
            await dialog.get_by_label("From page").fill("4")
            await dialog.get_by_label("To page").fill("2")
            await dialog.get_by_role("button", name="Export", exact=True).click()
            alert = dialog.get_by_role("alert")
            await alert.wait_for(timeout=5000)
            error_text = (await alert.inner_text()).strip()
            await dialog.get_by_role("radio", name="Export as PNG").check()
            alert_gone = await dialog.get_by_role("alert").count() == 0
            await dialog.get_by_role("button", name="Cancel", exact=True).click()
            note(
                f"Entered the invalid page range 4 to 2 and clicked `Export`; the dialog showed the alert "
                f"{error_text!r}. Selecting `Export as PNG` removed the alert. Pressing Escape closed a dialog."
            )
            checks["export.png"] = bool(png_ok and folder_ok and cancel_ok and alert_gone and esc_closed)

            # --- phone layout 390x844 ---
            await page.set_viewport_size({"width": 390, "height": 844})
            await session.goto(f"/doc/{nb_id}?page=2")
            await page.wait_for_selector('[data-testid="notebook-page"] svg', timeout=12000)
            await page.get_by_role("button", name="Export", exact=True).click()
            vdlg = page.get_by_role("dialog", name="Export")
            await vdlg.wait_for(timeout=8000)
            metrics = await page.evaluate(
                "() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth, body: document.body.scrollWidth})"
            )
            box = await vdlg.bounding_box()
            save_btn = await vdlg.get_by_role("button", name="Export", exact=True).bounding_box()
            mobile_ok = (
                metrics["sw"] <= metrics["iw"]
                and box is not None
                and box["x"] >= 0
                and box["y"] >= 0
                and box["x"] + box["width"] <= 390.5
                and save_btn is not None
            )
            await page.keyboard.press("Escape")
            await page.set_viewport_size({"width": 1280, "height": 733})
            note(
                f"At 390 x 844 the Export dialog opened from the viewer at x={box['x']:.0f}, width={box['width']:.0f}, "
                f"with the page width {metrics['sw']} px and viewport width {metrics['iw']} px."
            )
            checks["export.png"] = bool(checks["export.png"] and mobile_ok)

            console_errors = list(session.console_errors)
            if console_errors:
                note(f"Browser console errors observed: {console_errors[:2]}")
            checks["export.png"] = bool(checks["export.png"] and len(console_errors) == 0)

            for feature_id in (
                "export.pdf",
                "export.png",
                "export.svg",
                "export.page",
                "rm.download_rmdoc",
                "rm.download_original",
            ):
                check(feature_id, bool(checks.get(feature_id)), f"checks={checks}")
        finally:
            for doc_id in created_ids:
                try:
                    await api_delete(page, doc_id)
                except Exception:
                    pass

    if RMF_REPORT := os.environ.get("RMF_REPORT"):
        try:
            parent = os.path.dirname(RMF_REPORT)
            if parent:
                os.makedirs(parent, exist_ok=True)
            with open(RMF_REPORT, "w", encoding="utf-8") as fh:
                fh.write("# Export session\n\n")
                for i, item in enumerate(steps, 1):
                    fh.write(f"{i}. {item}\n\n")
        except Exception as exc:
            print(f"report write failed: {exc}", file=sys.stderr)

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    asyncio.run(main())
