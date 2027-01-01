#!/usr/bin/env python3
"""End-to-end checks for piece 02-pages (page renderer and thumbnails)."""
import asyncio
import base64
import io
import json
import struct
import sys
import zipfile

from lib import browser_page, check, failures


def legacy_rm(version):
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
    data += u32(0)  # padding
    data += f32(2.0)
    if version == 5:
        data += f32(0.0)
    data += u32(2)
    for x, y in ((200.0, 300.0), (600.0, 400.0)):
        data += f32(x) + f32(y) + f32(0) + f32(0) + f32(8) + f32(0.5)
    return bytes(data)


def make_rmdoc(name, pages):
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
    }
    page_ids = [f"00000000-0000-4000-8000-00000000000{i}" for i in range(len(pages))]
    cpages = {
        "lastOpened": {"timestamp": "1:1", "value": page_ids[0]},
        "original": {"timestamp": "0:0", "value": -1},
        "pages": [
            {
                "id": pid,
                "idx": {"timestamp": "1:2", "value": "ba" + chr(ord("a") + i)},
                "template": {"timestamp": "1:1", "value": "Blank"},
            }
            for i, pid in enumerate(page_ids)
        ],
        "uuids": [{"first": "00000000-0000-4000-8000-000000000000", "second": 1}],
    }
    content = {
        "cPages": cpages,
        "coverPageNumber": -1,
        "documentMetadata": {},
        "extraMetadata": {},
        "fileType": "notebook",
        "fontName": "",
        "formatVersion": 2,
        "lineHeight": -1,
        "margins": 125,
        "orientation": "portrait",
        "pageCount": len(pages),
        "pageTags": [],
        "sizeInBytes": "1000",
        "tags": [],
        "textAlignment": "justify",
        "textScale": 1,
        "zoomMode": "bestFit",
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr(doc_id + ".metadata", json.dumps(meta))
        z.writestr(doc_id + ".content", json.dumps(content))
        for pid, data in zip(page_ids, pages):
            z.writestr(f"{doc_id}/{pid}.rm", data)
    return doc_id, buf.getvalue()


async def find_doc(page, name):
    tree = await page.evaluate(
        """async () => (await (await fetch('/ui/api/documents')).json())"""
    )
    def walk(entries):
        for e in entries or []:
            if e.get("name") == name and not e.get("isFolder"):
                return e
            if e.get("children"):
                found = walk(e["children"])
                if found:
                    return found
        return None
    return walk(tree.get("Entries"))


async def api_json(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = {method, headers: {'Content-Type': 'application/json'}};
            if (data !== null) opts.body = JSON.stringify(data);
            const r = await fetch(url, opts);
            let body = null;
            const ct = r.headers.get('content-type') || '';
            if (ct.includes('application/json')) body = await r.json();
            return {status: r.status, body, headers: Object.fromEntries(r.headers.entries())};
        }""",
        [url, method, data],
    )


async def api_text(page, url, headers=None):
    return await page.evaluate(
        """async ([url, headers]) => {
            const r = await fetch(url, {headers: headers || {}});
            return {status: r.status, text: await r.text(), headers: Object.fromEntries(r.headers.entries())};
        }""",
        [url, headers or {}],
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
            return {status: r.status, body: await r.json()};
        }""",
        [filename, b64],
    )


async def main(base_url):
    async with browser_page(base_url) as page:
        console_errors = []
        page.on("console", lambda m: console_errors.append(m.text) if m.type == "error" else None)
        page.on("pageerror", lambda e: console_errors.append(str(e)))

        action = await find_doc(page, "Action items")
        design = await find_doc(page, "Design process")
        coverage = await find_doc(page, "Coverage report")
        check("page.render.setup", bool(action and design and coverage), "demo documents present")

        # --- page.render: v6 typed page and v6 ink page ---
        pages_res = await api_json(page, f"/ui/api/documents/{action['id']}/pages")
        pages = pages_res["body"]["pages"]
        check(
            "page.render.pages",
            pages_res["status"] == 200
            and len(pages) == 10
            and pages[1]["pageNumber"] == 2
            and pages[1]["hasInk"] is True,
            f"pages={len(pages)}",
        )
        typed = await api_text(page, pages[1]["svgUrl"])
        check(
            "page.render.v6.text",
            typed["status"] == 200
            and "image/svg+xml" in typed["headers"].get("content-type", "")
            and "Action Items" in typed["text"]
            and "Next meeting" in typed["text"]
            and "font-style=\"italic\"" in typed["text"]
            and "RM Serif" in typed["text"]
            and "RM Sans" in typed["text"]
            and 'width="1404"' in typed["text"]
            and 'height="1872"' in typed["text"],
            f"status={typed['status']}",
        )
        ink_pages = await api_json(page, f"/ui/api/documents/{design['id']}/pages")
        ink_svg = await api_text(page, ink_pages["body"]["pages"][0]["svgUrl"])
        check(
            "page.render.v6.ink",
            ink_svg["status"] == 200
            and "<path" in ink_svg["text"]
            and "stroke=" in ink_svg["text"],
            f"status={ink_svg['status']}",
        )

        # UI route /dev/page/:docid/:n draws the typed page alone, full width.
        await page.set_viewport_size({"width": 837, "height": 733})
        await page.goto(f"{base_url.rstrip('/')}/dev/page/{action['id']}/2")
        await page.wait_for_selector(".pageview-svg svg text")
        body_text = await page.locator(".pageview-svg svg").text_content()
        box = await page.locator(".pageview-svg svg").bounding_box()
        check(
            "page.render.ui",
            "Action Items" in body_text and box and abs(box["width"] - 837) < 2,
            f"text={body_text[:40]!r} box={box}",
        )
        await page.reload()
        await page.wait_for_selector(".pageview-svg svg text")
        body_text2 = await page.locator(".pageview-svg svg").text_content()
        check("page.render.reload", "Action Items" in body_text2, "still renders after reload")

        # Phone viewport.
        await page.set_viewport_size({"width": 390, "height": 844})
        await page.reload()
        await page.wait_for_selector(".pageview-svg svg text")
        mbox = await page.locator(".pageview-svg svg").bounding_box()
        check("page.render.phone", mbox and abs(mbox["width"] - 390) < 2, f"box={mbox}")
        await page.set_viewport_size({"width": 1280, "height": 733})

        # v3/v5 legacy renderer, through a temporary uploaded document.
        temp_doc_id = None
        try:
            expected_id, rmdoc = make_rmdoc(
                "E2E legacy pages",
                [legacy_rm(3), legacy_rm(5)],
            )
            up = await upload_rmdoc(page, "E2E legacy pages.rmdoc", rmdoc)
            check("page.render.legacy.upload", up["status"] == 200, f"status={up['status']}")
            temp_doc_id = expected_id
            legacy_pages = await api_json(page, f"/ui/api/documents/{expected_id}/pages")
            lp = legacy_pages["body"]["pages"]
            svg3 = await api_text(page, lp[0]["svgUrl"])
            svg5 = await api_text(page, lp[1]["svgUrl"])
            check(
                "page.render.v3v5",
                len(lp) == 2
                and svg3["status"] == 200
                and "<path" in svg3["text"]
                and svg5["status"] == 200
                and "<path" in svg5["text"],
                f"pages={len(lp)}",
            )
            await page.goto(f"{base_url.rstrip('/')}/dev/page/{expected_id}/2")
            await page.wait_for_selector(".pageview-svg svg path")
            check("page.render.legacy.ui", True, "v5 page shown through PageView")
        finally:
            if temp_doc_id:
                await api_json(page, f"/ui/api/documents/{temp_doc_id}", method="DELETE")

        # --- page.thumb ---
        action_pages = await api_json(page, f"/ui/api/documents/{action['id']}/pages")
        thumb_url = action_pages["body"]["pages"][1]["thumbnailUrl"]
        thumb = await api_text(page, thumb_url)
        thumb2 = await api_text(
            page,
            thumb_url,
            headers={"If-None-Match": thumb["headers"].get("etag", "")},
        )
        check(
            "page.thumb.notebook",
            thumb["status"] == 200
            and "image/svg+xml" in thumb["headers"].get("content-type", "")
            and "Action Items" in thumb["text"]
            and "immutable" in thumb["headers"].get("cache-control", "")
            and bool(thumb["headers"].get("etag"))
            and thumb2["status"] == 304,
            f"status={thumb['status']} etag={thumb['headers'].get('etag')} revalidate={thumb2['status']}",
        )
        first_thumb = await api_text(page, f"/ui/api/documents/{action['id']}/thumbnail?page=1")
        check(
            "page.thumb.right_page",
            "Agenda" in first_thumb["text"] and "Action Items" not in first_thumb["text"],
            "page 1 thumbnail differs from page 2",
        )

        pdf_thumb = await api_json(page, f"/ui/api/documents/{coverage['id']}/thumbnail?page=2")
        body = pdf_thumb["body"] or {}
        check(
            "page.thumb.pdf",
            pdf_thumb["status"] == 200
            and body.get("kind") == "pdf"
            and body.get("pdfPage") == 2
            and bool(body.get("payloadUrl"))
            and bool(body.get("inkUrl"))
            and body.get("page", {}).get("pageNumber") == 2,
            f"status={pdf_thumb['status']} body={body}",
        )
        payload = await page.evaluate(
            """async (url) => {
                const r = await fetch(url);
                const buf = new Uint8Array(await r.arrayBuffer());
                return {status: r.status, ct: r.headers.get('content-type'), head: String.fromCharCode(...buf.slice(0, 5))};
            }""",
            body.get("payloadUrl", "/ui/api/documents/nope/payload"),
        )
        check(
            "page.thumb.pdf_payload",
            payload["status"] == 200
            and payload["ct"] == "application/pdf"
            and payload["head"] == "%PDF-",
            f"payload={payload}",
        )

        check("page.render.console", len(console_errors) == 0, "; ".join(console_errors[:2]))

        # Never trust ids.
        bad1 = await api_text(page, "/ui/api/documents/not-a-real-doc/pages")
        bad2 = await api_text(
            page, f"/ui/api/documents/{coverage['id']}/pages/not-a-page.svg"
        )
        check(
            "page.render.validate",
            bad1["status"] == 404 and bad2["status"] == 404,
            f"{bad1['status']} {bad2['status']}",
        )

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print("usage: 02-pages.py BASE_URL", file=sys.stderr)
        sys.exit(2)
    asyncio.run(main(sys.argv[1]))
