#!/usr/bin/env python3
"""Pages with ink beyond the edges: the viewer shows all of it and typed text stays in place."""
import asyncio
import base64
import io
import json
import sys
import zipfile

from lib import browser_page, check, finish

# The same typed text twice; the second page also has a stroke from (-695, -45) to (1499, 1000).
PLAIN = "cmVNYXJrYWJsZSAubGluZXMgZmlsZSwgdmVyc2lvbj02ICAgICAgICAgIDEAAAAAAQEJAgwTAAAAEAAAAAAAAAAAAAAAAAAAAAEBAAwTAAAAEHJtZmNsb3VkLXdlYi11aTECAAUAAAAAAQEAHwEBIQEZAAAAAAABChQBAAAAJAAAAAA0KgAAAEQCAAAAVAAAAAAQAAAAAAEBAR8ACy8AADEBTAMAAAAfAAEcAAAAAAECAh8AASwKAAAAHwAALAIAAAAAATwFAAAAHwAAIQEjAAAAAAECAh8ACywRAAAAHwAMLAkAAAAHAUxheWVyIDE8BQAAAB8AACEBGgAAAAABAQQfAAEvAA0/AABPAABUAAAAAGwEAAAAAi8AC5MAAAAAAQEHHwAALHEAAAAcSQAAABxEAAAAAQw+AAAALwIBPwAATwAAVAAAAABsKwAAACkBTWVhc3VyZSB0aGUgbGV0dGVycyBoZXJlClNlY29uZCBwYXJhZ3JhcGgsHgAAABwZAAAAAgAAHwIqLAIAAAARAQIZHwIrLAIAAAARATwQAAAAAAAAAABAfcAAAAAAAEBtQEQAAGpE"
GROWN = "cmVNYXJrYWJsZSAubGluZXMgZmlsZSwgdmVyc2lvbj02ICAgICAgICAgIDEAAAAAAQEJAgwTAAAAEAAAAAAAAAAAAAAAAAAAAAEBAAwTAAAAEHJtZmNsb3VkLXdlYi11aTECAAUAAAAAAQEAHwEBIQEZAAAAAAABChQBAAAAJAAAAAA0KgAAAEQCAAAAVAAAAAAQAAAAAAEBAR8ACy8AADEBTAMAAAAfAAEcAAAAAAECAh8AASwKAAAAHwAALAIAAAAAATwFAAAAHwAAIQEjAAAAAAECAh8ACywRAAAAHwAMLAkAAAAHAUxheWVyIDE8BQAAAB8AACEBGgAAAAABAQQfAAEvAA0/AABPAABUAAAAAGwEAAAAAi8AC5MAAAAAAQEHHwAALHEAAAAcSQAAABxEAAAAAQw+AAAALwIBPwAATwAAVAAAAABsKwAAACkBTWVhc3VyZSB0aGUgbGV0dGVycyBoZXJlClNlY29uZCBwYXJhZ3JhcGgsHgAAABwZAAAAAgAAHwIqLAIAAAARAQIZHwIrLAIAAAARATwQAAAAAAAAAABAfcAAAAAAAEBtQEQAAGpEVAAAAAACAgUfAAsvAYQHPwAATwAAVAAAAABsPQAAAAMUEQAAACQAAAAAOAAAAAAAAAAARAAAAABcHAAAAACgrsQAADTCAAAoAAAAAEBHRAAAekQAACgAAABvAAA="
# Text in the lower half of a page that grew 1000 pixels upwards.
TALL = "cmVNYXJrYWJsZSAubGluZXMgZmlsZSwgdmVyc2lvbj02ICAgICAgICAgIDEAAAAAAQEJAgwTAAAAEAAAAAAAAAAAAAAAAAAAAAEBAAwTAAAAEHJtZmNsb3VkLXdlYi11aTECAAUAAAAAAQEAHwEBIQEZAAAAAAABChQBAAAAJAAAAAA0YAAAAEQYAAAAVAAAAAAQAAAAAAEBAR8ACy8AADEBTAMAAAAfAAEcAAAAAAECAh8AASwKAAAAHwAALAIAAAAAATwFAAAAHwAAIQEjAAAAAAECAh8ACywRAAAAHwAMLAkAAAAHAUxheWVyIDE8BQAAAB8AACEBGgAAAAABAQQfAAEvAA0/AABPAABUAAAAAGwEAAAAAi8AC9EBAAAAAQEHHwAALK8BAAAcfwAAABx6AAAAAQx0AAAALwIBPwAATwAAVAAAAABsYQAAAF8BeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgKeHh4Cnh4eAp4eHgsJgEAABwhAQAAGAAAHwJgLAIAAAARAQIEHwJhLAIAAAARAQIIHwJiLAIAAAARAQIMHwJjLAIAAAARAQIQHwJkLAIAAAARAQIUHwJlLAIAAAARAQIYHwJmLAIAAAARAQIcHwJnLAIAAAARAQIgHwJoLAIAAAARAQIkHwJpLAIAAAARAQIoHwJqLAIAAAARAQIsHwJrLAIAAAARAQIwHwJsLAIAAAARAQI0HwJtLAIAAAARAQI4HwJuLAIAAAARAQI8HwJvLAIAAAARAQJAHwJwLAIAAAARAQJEHwJxLAIAAAARAQJIHwJyLAIAAAARAQJMHwJzLAIAAAARAQJQHwJ0LAIAAAARAQJUHwJ1LAIAAAARAQJYHwJ2LAIAAAARAQJcHwJ3LAIAAAARATwQAAAAAAAAAABAfcAAAAAAAEBtQEQAAGpEVAAAAAACAgUfAAsvAYQHPwAATwAAVAAAAABsPQAAAAMUEQAAACQAAAAAOAAAAAAAAAAARAAAAABcHAAAAAAAyMMAwHjEAAAoAAAAAAAAAADAeMQAACgAAABvAAA="
FRAMES = {"plain": (0, 0, 1404, 1872), "grown": (-700, -50, 2204, 1922)}


def make_rmdoc(doc_id, name, pages):
    meta = {"visibleName": name, "type": "DocumentType", "parent": "", "version": 1, "deleted": False,
            "lastModified": "1700000000000", "createdTime": "1700000000000", "lastOpened": "0", "lastOpenedPage": 0,
            "pinned": False, "synced": True, "modified": False, "metadatamodified": False}
    ids = [f"{doc_id[:-4]}a{i:03d}" for i in range(len(pages))]
    cpages = {"lastOpened": {"timestamp": "1:1", "value": ids[0]}, "original": {"timestamp": "0:0", "value": -1},
              "pages": [{"id": p, "idx": {"timestamp": "1:2", "value": "ba" + chr(97 + i)},
                         "template": {"timestamp": "1:1", "value": "Blank"}} for i, p in enumerate(ids)]}
    content = {"fileType": "notebook", "formatVersion": 2, "orientation": "portrait", "pageCount": len(pages), "cPages": cpages}
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w") as z:
        z.writestr(doc_id + ".metadata", json.dumps(meta))
        z.writestr(doc_id + ".content", json.dumps(content))
        for page_id, data in zip(ids, pages):
            z.writestr(f"{doc_id}/{page_id}.rm", base64.b64decode(data))
    return out.getvalue()


async def upload(page, name, data):
    status = await page.evaluate(
        """async ([name, b64]) => {
            const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
            const form = new FormData();
            form.append('parent', 'root');
            form.append('file', new File([bytes], name + '.rmdoc', {type: 'application/zip'}));
            return (await fetch('/ui/api/documents/upload', {method: 'POST', body: form})).status;
        }""", [name, base64.b64encode(data).decode()])
    assert status == 200, f"upload answered {status}"


async def remove(page, doc_id):
    await page.evaluate("(id) => fetch('/ui/api/documents/' + id, {method: 'DELETE'})", doc_id)


async def open_page(page, base, doc_id, number):
    await page.goto(f"{base}/doc/{doc_id}?page={number}")
    await page.wait_for_selector('[data-testid=text-editor] [data-para="1"]')
    await page.wait_for_selector("[data-testid=notebook-page] svg")
    await page.evaluate("() => document.fonts.ready")
    await page.wait_for_timeout(400)


# Where the editor draws letter LETTER of the first paragraph, in page pixels from the top left corner of the page.
LETTER = """([frame, letter]) => {
    const sheet = document.querySelector('[data-testid=notebook-page] svg').getBoundingClientRect();
    const para = document.querySelector('[data-testid=text-editor] [data-para="0"]');
    const text = document.createTreeWalker(para, NodeFilter.SHOW_TEXT).nextNode();
    const range = document.createRange();
    range.setStart(text, letter); range.setEnd(text, letter + 1);
    const box = range.getBoundingClientRect(), scale = sheet.width / frame[2];
    return {x: (box.left - sheet.left) / scale + frame[0], y: (box.top - sheet.top) / scale + frame[1],
            size: box.height / scale, ratio: sheet.width / sheet.height};
}"""

CARET = """([frame, x, y]) => {
    const sheet = document.querySelector('[data-testid=notebook-page] svg').getBoundingClientRect();
    const scale = sheet.width / frame[2];
    return {x: sheet.left + (x - frame[0]) * scale, y: sheet.top + (y - frame[1]) * scale};
}"""


async def main(base):
    doc_id = "f0a3e000-0000-4000-8000-000000000001"
    async with browser_page(base) as page:
        await upload(page, "E2E frame", make_rmdoc(doc_id, "E2E frame", [PLAIN, GROWN, TALL]))
        try:
            at, clicked = {}, {}
            for number, kind in enumerate(FRAMES, 1):
                await open_page(page, base, doc_id, number)
                frame = list(FRAMES[kind])
                view_box = await page.evaluate(
                    "() => document.querySelector('[data-testid=notebook-page] svg').getAttribute('viewBox')")
                check(f"frame.viewer.{kind}", view_box == " ".join(map(str, frame)), view_box)
                at[kind] = await page.evaluate(LETTER, [frame, 12])
                check(f"frame.ratio.{kind}", abs(at[kind]["ratio"] - frame[2] / frame[3]) < 0.01, at[kind])
                target = at["plain"]
                spot = await page.evaluate(CARET, [frame, target["x"] + 1, target["y"] + target["size"] / 2])
                await page.mouse.click(spot["x"], spot["y"])
                await page.wait_for_timeout(200)
                clicked[kind] = await page.evaluate(
                    "() => { const s = getSelection(); return [s.anchorNode && s.anchorNode.textContent, s.anchorOffset]; }")
            moved = max(abs(at["plain"][k] - at["grown"][k]) for k in ("x", "y", "size"))
            check("frame.text", moved < 1.5, f"text moved {moved:.2f} page pixels: {at}")
            check("frame.click", clicked["plain"] == clicked["grown"] and clicked["plain"][1] == 12, clicked)

            await open_page(page, base, doc_id, 3)
            await page.locator('[data-testid=text-editor] [data-para="15"]').click()
            button = page.get_by_role("button", name="Text style")
            await button.click()
            menu = await page.get_by_role("menu", name="Text style").bounding_box()
            gap = abs(menu["y"] - (await button.bounding_box())["y"])
            check("frame.menu", gap < 20, f"the style menu opens {gap:.0f} pixels from its button")
        finally:
            await remove(page, doc_id)
    finish()


asyncio.run(main(sys.argv[1].rstrip("/")))
