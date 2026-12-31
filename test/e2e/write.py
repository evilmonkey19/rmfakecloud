#!/usr/bin/env python3
"""End-to-end checks for piece 12-write (typed text editing)."""
import asyncio
import base64
import io
import json
import os
import sys
import zipfile

from lib import browser_page, check, failures

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4220")


async def api_json(page, url, method="GET", data=None):
    return await page.evaluate(
        """async ([url, method, data]) => {
            const opts = {method, headers: {'Content-Type': 'application/json'}};
            if (data !== null) opts.body = JSON.stringify(data);
            const r = await fetch(url, opts);
            let body = null;
            const ct = r.headers.get('content-type') || '';
            if (ct.includes('application/json')) body = await r.json().catch(() => null);
            else body = await r.text();
            return {status: r.status, body};
        }""",
        [url, method, data],
    )


async def find_doc(page, name):
    data = await api_json(page, "/ui/api/library")
    entries = (data.get("body") or {}).get("entries") or []

    def walk(items):
        for e in items:
            if e.get("name") == name and e.get("type") != "folder":
                return e
            if e.get("children"):
                found = walk(e["children"])
                if found:
                    return found
        return None

    return walk(entries)


async def wait_saved(page):
    await page.wait_for_function(
        """() => {
            const s = document.querySelector('[role=status]');
            return s && /Saved/.test(s.innerText);
        }""",
        timeout=15000,
    )


async def wait_text(page, paragraph_index, substring, present=True, timeout=12000):
    await page.wait_for_function(
        """([idx, sub, present]) => {
            const el = document.querySelector(`[data-testid=text-editor] [data-para="${idx}"]`);
            if (!el) return false;
            const has = (el.innerText || '').includes(sub);
            return present ? has : !has;
        }""",
        arg=[paragraph_index, substring, present],
        timeout=timeout,
    )


async def main(base_url):
    async with browser_page(base_url) as page:
        console_errors = []
        page.on("console", lambda m: console_errors.append(m.text) if m.type == "error" else None)
        page.on("pageerror", lambda e: console_errors.append(str(e)))

        source = await find_doc(page, "Action items")
        check("write.setup", bool(source), "Action items document present")
        if not source:
            return
        dup = await api_json(page, "/ui/api/documents/duplicate", "POST", {"documentIds": [source["id"]]})
        created = ((dup.get("body") or {}).get("documentIds") or [])
        check("write.setup.duplicate", dup["status"] == 200 and len(created) == 1, f"dup={dup}")
        doc_id = created[0] if created else None
        try:
            if not doc_id:
                return
            pages_res = await api_json(page, f"/ui/api/documents/{doc_id}/pages")
            pages = (pages_res.get("body") or {}).get("pages") or []
            page2 = pages[1] if len(pages) > 1 else None
            check("write.setup.page", bool(page2), f"pages={len(pages)}")
            if not page2:
                return
            page_id = page2["id"]

            await page.goto(f"{base_url.rstrip('/')}/doc/{doc_id}?page=2")
            await page.wait_for_selector('[data-testid="text-editor"] [data-para="7"]')
            await page.wait_for_function(
                "() => !document.querySelector('[data-testid=notebook-page] svg text')",
                timeout=8000,
            )

            # --- write.type: click and type, autosave, survive reload, valid v6 ---
            await page.locator('[data-testid=text-editor] [data-para="7"]').click()
            await page.keyboard.press("End")
            await page.keyboard.type(" Typed")
            await wait_text(page, 7, "Typed")
            await wait_saved(page)
            api_after = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            body = api_after.get("body") or {}
            last_text = "".join(r.get("text", "") for r in (body.get("paragraphs") or [{}])[-1].get("runs", []))
            hash_after = body.get("hash", "")
            check(
                "write.type",
                api_after["status"] == 200 and "Typed" in last_text and bool(hash_after),
                f"text={last_text[-40:]!r} status={api_after['status']}",
            )
            await page.reload()
            await page.wait_for_selector('[data-testid="text-editor"] [data-para="7"]')
            await wait_text(page, 7, "Typed")

            # Verify the saved document is still a valid v6 file with a root text block
            # by exporting the rmdoc through the API and reading the .rm with rmscene.
            export = await page.evaluate(
                """async (id) => {
                    const r = await fetch(`/ui/api/documents/${encodeURIComponent(id)}?type=rmdoc`);
                    const buf = new Uint8Array(await r.arrayBuffer());
                    let bin = '';
                    for (let i = 0; i < buf.length; i++) bin += String.fromCharCode(buf[i]);
                    return {status: r.status, b64: btoa(bin)};
                }""",
                doc_id,
            )
            v6_ok = export["status"] == 200
            rmscene_ok = False
            if v6_ok:
                raw = base64.b64decode(export["b64"])
                with zipfile.ZipFile(io.BytesIO(raw)) as z:
                    name = next((n for n in z.namelist() if n.endswith("/" + page_id + ".rm")), None)
                    if name:
                        rm_bytes = z.read(name)
                        v6_ok = rm_bytes.startswith(b"reMarkable .lines file, version=6")
                        try:
                            from rmscene import read_tree
                            from rmscene.text import TextDocument

                            tree = read_tree(io.BytesIO(rm_bytes))
                            doc = TextDocument.from_scene_item(tree.root_text)
                            joined = "\n".join(str(p) for p in doc.contents)
                            rmscene_ok = "Typed" in joined
                        except Exception as exc:  # noqa: BLE001
                            rmscene_ok = False
                            v6_ok = False
                            export["error"] = str(exc)
            check("write.type.v6", v6_ok and rmscene_ok, f"export={export.get('status')} err={export.get('error')}")

            # --- write.styles: paragraph style menu, lists, Tab levels, Enter ---
            await page.locator('[data-testid=text-editor] [data-para="7"]').click()
            style_button = page.locator('[aria-label="Text style"]')
            await style_button.wait_for()
            await style_button.click()
            menu = page.get_by_role("menu", name="Text style")
            await menu.wait_for()
            labels = await page.locator('[role=menuitemradio]').all_inner_texts()
            required = {"Title", "Subheading", "Body", "Bulleted list", "Check list"}
            menu_ok = required.issubset({l.strip() for l in labels})

            # Apply each style to the paragraph and verify it reaches the API.
            style_results = []
            for label, code in [
                ("Title", 2),
                ("Subheading", 3),
                ("Body", 1),
                ("Bulleted list", 4),
                ("Check list", 6),
            ]:
                if not await page.locator('[role=menu]').count():
                    await style_button.click()
                    await page.get_by_role("menu", name="Text style").wait_for()
                await page.get_by_role("menuitemradio", name=label).click()
                await page.wait_for_function(
                    """(code) => {
                        const p = document.querySelector('[data-testid=text-editor] [data-para="7"]');
                        return p && p.dataset.style === String(code);
                    }""",
                    arg=code,
                    timeout=5000,
                )
                await wait_saved(page)
                info = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
                paras = (info.get("body") or {}).get("paragraphs") or []
                got = paras[7]["style"] if len(paras) > 7 else None
                style_results.append(got == code)
            # Enter continues a checklist as a new checklist paragraph; Tab on bullets nests.
            await page.locator('[data-testid=text-editor] [data-para="7"]').click()
            await page.keyboard.press("End")
            await page.keyboard.press("Enter")
            await page.keyboard.type("Check me")
            await wait_saved(page)
            info = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            paras = (info.get("body") or {}).get("paragraphs") or []
            enter_ok = len(paras) == 9 and paras[8]["style"] == 6 and "Check me" in "".join(r.get("text", "") for r in paras[8]["runs"])
            # Bullet + Enter + Tab nesting
            await page.locator('[data-testid=text-editor] [data-para="7"]').click()
            await style_button.click()
            await page.get_by_role("menuitemradio", name="Bulleted list").click()
            await wait_saved(page)
            await page.locator('[data-testid=text-editor] [data-para="7"]').click()
            await page.keyboard.press("End")
            await page.keyboard.press("Enter")
            await page.keyboard.type("Nested")
            await page.keyboard.press("Tab")
            await wait_saved(page)
            info = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            paras = (info.get("body") or {}).get("paragraphs") or []
            nested_ok = (
                len(paras) == 10
                and paras[8]["style"] == 5
                and "Nested" in "".join(r.get("text", "") for r in paras[8]["runs"])
            )
            check("write.styles", menu_ok and all(style_results) and enter_ok and nested_ok,
                  f"menu={menu_ok} styles={style_results} enter={enter_ok} nested={nested_ok}")

            # Reload and confirm styles survive.
            await page.reload()
            await page.wait_for_selector('[data-testid="text-editor"] [data-para="8"]')
            persisted_style = await page.locator('[data-testid=text-editor] [data-para="8"]').get_attribute("data-style")
            check("write.styles.reload", persisted_style == "5", f"style={persisted_style}")

            # --- write.bolditalic: Ctrl+B / Ctrl+I on selected text ---
            await page.locator('[data-testid=text-editor] [data-para="8"]').click()
            await page.keyboard.press("Home")
            await page.keyboard.press("Shift+End")
            await page.keyboard.press("Control+b")
            await page.wait_for_timeout(120)
            await page.keyboard.press("Control+i")
            await page.wait_for_timeout(120)
            await wait_saved(page)
            info = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            paras = (info.get("body") or {}).get("paragraphs") or []
            runs = paras[8]["runs"] if len(paras) > 8 else []
            bi_api = any(r.get("bold") and r.get("italic") for r in runs)
            # Reload and check it is rendered with bold+italic styling.
            await page.reload()
            await page.wait_for_selector('[data-testid="text-editor"] [data-para="8"]')
            rendered = await page.locator('[data-testid=text-editor] [data-para="8"]').evaluate(
                """(el) => {
                    return [...el.querySelectorAll('span')].some(s => {
                        const st = getComputedStyle(s);
                        return (Number(st.fontWeight) >= 600 || st.fontWeight === 'bold') && st.fontStyle === 'italic';
                    });
                }"""
            )
            check("write.bolditalic", bi_api and rendered, f"api={bi_api} rendered={rendered} runs={runs}")

            # --- write.styles: check list toggle by clicking the box margin ---
            box = await page.locator('[data-testid=text-editor] [data-para="9"]').bounding_box()
            if box:
                await page.locator('[data-testid=text-editor] [data-para="9"]').click(position={"x": 8, "y": 10})
                await page.wait_for_function(
                    "() => document.querySelector('[data-testid=text-editor] [data-para=\"9\"]')?.dataset.style === '7'",
                    timeout=5000,
                )
                await wait_saved(page)
                chk = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
                paras = (chk.get("body") or {}).get("paragraphs") or []
                check("write.styles.check", len(paras) > 9 and paras[9]["style"] == 7, f"paras={len(paras)}")

            # --- paste as plain text (multi-line) ---
            await page.locator('[data-testid=text-editor] [data-para="9"]').click()
            await page.keyboard.press("End")
            await page.evaluate(
                r"""() => {
                    const dt = new DataTransfer();
                    dt.setData('text/plain', ' pasted\nSecond line');
                    const target = document.activeElement || document;
                    target.dispatchEvent(new ClipboardEvent('paste', {clipboardData: dt, bubbles: true, cancelable: true}));
                }"""
            )
            await wait_text(page, 9, "pasted")
            await wait_text(page, 10, "Second line")
            await wait_saved(page)
            pinfo = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            pparas = (pinfo.get("body") or {}).get("paragraphs") or []
            paste_ok = (
                len(pparas) > 10
                and all(not r.get("bold") and not r.get("italic") for r in pparas[9].get("runs", []))
                and "Second line" in "".join(r.get("text", "") for r in pparas[10].get("runs", []))
            )
            check("write.paste", paste_ok, f"paras={len(pparas)}")

            # --- write.undo: undo and redo typing ---
            await page.locator('[data-testid=text-editor] [data-para="8"]').click()
            await page.keyboard.press("End")
            before_undo = await page.locator('[data-testid=text-editor] [data-para="8"]').inner_text()
            await page.keyboard.type(" XYZ")
            await wait_text(page, 8, "XYZ")
            await page.keyboard.press("Control+z")
            await wait_text(page, 8, "XYZ", present=False, timeout=5000)
            after_undo = await page.locator('[data-testid=text-editor] [data-para="8"]').inner_text()
            await page.keyboard.press("Control+Shift+z")
            await wait_text(page, 8, "XYZ", timeout=5000)
            after_redo = await page.locator('[data-testid=text-editor] [data-para="8"]').inner_text()
            await wait_saved(page)
            info = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            paras = (info.get("body") or {}).get("paragraphs") or []
            api_text = "".join(r.get("text", "") for r in paras[8]["runs"]) if len(paras) > 8 else ""
            undo_ok = (
                "XYZ" not in after_undo
                and after_undo.strip() == before_undo.strip()
                and "XYZ" in after_redo
                and "XYZ" in api_text
            )
            check("write.undo", undo_ok, f"before={before_undo!r} undo={after_undo!r} redo={after_redo!r} api={api_text!r}")

            # --- conflict: server changes the page under the editor; refuse and reload ---
            current = await api_json(page, f"/ui/api/documents/{doc_id}/pages/{page_id}/text")
            cur_body = current.get("body") or {}
            cur_paras = cur_body.get("paragraphs") or []
            changed_paras = json.loads(json.dumps(cur_paras))
            changed_paras[0]["runs"] = [{"text": "Server change"}]
            srv = await api_json(
                page,
                f"/ui/api/documents/{doc_id}/pages/{page_id}/text",
                "PUT",
                {"expectedHash": cur_body.get("hash", ""), "paragraphs": changed_paras},
            )
            check("write.conflict.setup", srv["status"] == 200, f"srv={srv}")
            await page.locator('[data-testid=text-editor] [data-para="0"]').click()
            await page.keyboard.press("End")
            await page.keyboard.type(" local")
            await page.wait_for_selector('[role=alertdialog]', timeout=10000)
            dialog_text = await page.locator('[role=alertdialog]').inner_text()
            conflict_ok = "changed" in dialog_text.lower() and "Reload" in dialog_text
            await page.get_by_role("button", name="Reload").click()
            await wait_text(page, 0, "Server change")
            reload_ok = "local" not in await page.locator('[data-testid=text-editor] [data-para="0"]').inner_text()
            check("write.conflict", conflict_ok and reload_ok, f"dialog={dialog_text!r} reload={reload_ok}")

            # --- phone viewport: editor and style button stay usable ---
            await page.set_viewport_size({"width": 390, "height": 844})
            await page.reload()
            await page.wait_for_selector('[data-testid="text-editor"] [data-para="0"]')
            await page.locator('[data-testid=text-editor] [data-para="0"]').click()
            await page.locator('[aria-label="Text style"]').wait_for()
            metrics = await page.evaluate(
                """() => ({sw: document.documentElement.scrollWidth, iw: window.innerWidth})"""
            )
            check("write.phone", metrics["sw"] <= metrics["iw"], f"metrics={metrics}")
            await page.set_viewport_size({"width": 1280, "height": 733})

            # The deliberate 409 conflict response is reported by the browser as
            # a network console error; everything else must be clean.
            errors = [e for e in console_errors if "409" not in e and "Conflict" not in e]
            check("write.console", len(errors) == 0, "; ".join(errors[:2]))
        finally:
            if doc_id:
                try:
                    await api_json(page, f"/ui/api/documents/{doc_id}", "DELETE")
                except Exception:
                    pass

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)
        sys.exit(1)


if __name__ == "__main__":
    asyncio.run(main(BASE))
