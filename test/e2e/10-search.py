#!/usr/bin/env python3
"""End-to-end checks for piece 10-search."""
import asyncio
import os
import sys

from lib import check, failures, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else os.environ.get("BASE_URL", "http://127.0.0.1:4110")


async def library_entries(page):
    return await page.evaluate(
        "async () => (await (await fetch('/ui/api/library')).json()).entries || []"
    )


async def wait_for_search_results(page, query):
    await page.wait_for_function(
        """(q) => {
          const input = document.querySelector('header input[type=search]');
          return input && input.value === q && document.querySelector('[data-testid="search-page"]');
        }""",
        arg=query,
    )
    await page.wait_for_timeout(250)
    await page.wait_for_function(
        """() => ![...document.querySelectorAll('[role=status]')].some(e => /Searching/i.test(e.textContent || ''))""",
        timeout=15000,
    )


async def main(base_url=BASE):
    async with logged_in(base_url) as session:
        page = session.page
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        entries = await library_entries(page)
        by_name = {e["name"]: e for e in entries if not e.get("trashed")}

        # --- search.name: the search icon opens the field over the top bar ---
        await page.get_by_role("button", name="Search").click()
        await page.wait_for_url("**/search")
        search_input = page.get_by_label("Search", exact=True)
        await search_input.wait_for()
        await search_input.fill("Meeting")
        await wait_for_search_results(page, "Meeting")
        name_cards = page.locator('[data-testid="search-grid"] [data-result-kind="name"]')
        folder_cards = page.locator('[data-testid="search-folders"] [data-type="folder"]')
        await name_cards.first.wait_for()
        grid_names = await name_cards.evaluate_all("els => els.map(e => e.dataset.name)")
        folder_names = await folder_cards.evaluate_all("els => els.map(e => e.dataset.name)")
        heading = await page.get_by_role("heading", level=1).inner_text()
        name_ok = (
            heading == "Search results"
            and "Meeting notes" in grid_names
            and "Meeting notes" in folder_names
        )
        # Accents/case do not matter: an upper-case, differently-cased query
        # still finds the same titled results.
        await search_input.fill("mEeTiNg")
        await wait_for_search_results(page, "mEeTiNg")
        await page.locator('[data-testid="search-grid"] [data-result-kind="name"]').first.wait_for()
        case_names = await page.locator(
            '[data-testid="search-grid"] [data-result-kind="name"]'
        ).evaluate_all("els => els.map(e => e.dataset.name)")
        name_ok = name_ok and "Meeting notes" in case_names
        # Clicking a name result opens the document; a reload keeps it there.
        target = await page.locator('[data-testid="search-grid"] [data-result-kind="name"]').first.get_attribute("data-id")
        await page.locator('[data-testid="search-grid"] [data-result-kind="name"]').first.click()
        await page.wait_for_url(f"**/doc/{target}*")
        await page.get_by_role("heading", level=1, name="Meeting notes").wait_for()
        await page.reload()
        await page.get_by_role("heading", level=1, name="Meeting notes").wait_for()
        check("search.name", name_ok, f"grid={grid_names} folders={folder_names} heading={heading!r}")

        # "/" also opens the search field over the top bar.
        await session.goto("/")
        await page.locator('[data-testid="doc-grid"]').wait_for()
        await page.get_by_role("heading", level=1, name="My files").click()
        await page.keyboard.press("/")
        await page.wait_for_url("**/search")
        await page.wait_for_function(
            "() => document.activeElement && document.activeElement.matches('header input[type=search]')"
        )
        shortcut_focused = True
        await page.keyboard.type("Design process")
        await wait_for_search_results(page, "Design process")
        design_found = await page.locator(
            '[data-testid="search-grid"] [data-result-kind="name"][data-name="Design process"]'
        ).is_visible()
        check("search.name.shortcut", shortcut_focused and design_found, f"focus={shortcut_focused} design={design_found}")

        # --- search.content: typed text, PDFs, ebooks, tags, snippets, page ---
        await search_input.fill("Next meeting")
        await page.wait_for_function(
            """() => document.querySelector('header input[type=search]')?.value === 'Next meeting'"""
        )
        await page.wait_for_timeout(250)
        await page.locator('[data-testid="search-content"] a').first.wait_for(timeout=15000)
        typed_rows = page.locator('[data-testid="search-content"] a')
        typed_texts = await typed_rows.all_inner_texts()
        typed_mark = await typed_rows.first.locator("mark").first.inner_text()
        typed_ok = any("Action items" in t and "Page 2" in t for t in typed_texts) and typed_mark.lower() == "next meeting"

        # PDF and ebook text: mixed-case query, snippet with marked match.
        await search_input.fill("MARKER coverage")
        await page.wait_for_function(
            """() => document.querySelector('header input[type=search]')?.value === 'MARKER coverage'"""
        )
        await page.wait_for_timeout(300)
        await page.wait_for_function(
            """() => document.querySelectorAll('[data-testid="search-content"] a').length > 0""",
            timeout=15000,
        )
        content_rows = page.locator('[data-testid="search-content"] a')
        row_data = await content_rows.evaluate_all(
            """els => els.map(e => ({
              id: e.dataset.id, page: Number(e.dataset.page || 0),
              text: e.innerText, mark: (e.querySelector('mark') || {}).textContent || '',
              href: e.getAttribute('href') || ''
            }))"""
        )
        snippet_rows = [r for r in row_data if "marker" in r["mark"].lower() and r["page"] >= 1]
        pdf_ok = any("page" in r["text"].lower() for r in snippet_rows)
        # Pick a row that belongs to a PDF/ebook document.
        doc_types = {e["id"]: e["type"] for e in entries}
        media_row = next((r for r in snippet_rows if doc_types.get(r["id"]) in ("pdf", "epub")), None)
        click_ok = False
        if media_row:
            link = page.locator(f'[data-testid="search-content"] a[data-id="{media_row["id"]}"][data-page="{media_row["page"]}"]').first
            await link.click()
            await page.wait_for_url(f"**/doc/{media_row['id']}?page={media_row['page']}")
            await page.wait_for_selector(f'.pageview[data-page="{media_row["page"]}"]')
            await page.reload()
            await page.wait_for_selector(f'.pageview[data-page="{media_row["page"]}"]')
            click_ok = f"/doc/{media_row['id']}" in page.url and f"page={media_row['page']}" in page.url

        # Tags match and appear as a named result.
        await session.goto("/search?q=Project+X")
        await page.locator('[data-testid="search-grid"] [data-result-kind="tag"]').first.wait_for(timeout=15000)
        tag_card = page.locator('[data-testid="search-grid"] [data-result-kind="tag"]').first
        tag_text = await tag_card.inner_text()
        tag_ok = "Tag:" in tag_text and "Project X" in tag_text
        # Reload keeps results for the URL query.
        await page.reload()
        await page.locator('[data-testid="search-grid"] [data-result-kind="tag"]').first.wait_for(timeout=15000)
        check(
            "search.content",
            typed_ok and pdf_ok and media_row is not None and click_ok and tag_ok,
            f"typed={typed_ok} pdf={pdf_ok} media={media_row} click={click_ok} tag={tag_ok}",
        )

        # --- search.indoc: viewer search, next/previous, marks on page ---
        action = by_name.get("Action items")
        await session.goto(f"/doc/{action['id']}?page=1")
        await page.get_by_role("heading", level=1, name="Action items").wait_for()
        await page.wait_for_selector(".pageview-svg svg")
        await page.get_by_role("button", name="Search", exact=True).click()
        doc_input = page.get_by_label("Search in document")
        await doc_input.wait_for()
        opened_in_doc = "/doc/" in page.url and "/search" not in page.url
        await doc_input.fill("meeting")
        await page.wait_for_selector('[data-search-mark="true"]', timeout=15000)
        await page.wait_for_function(
            "() => location.search.includes('page=2')",
            timeout=10000,
        )
        count_text = await page.locator("[class*=searchCount]").inner_text()
        mark_box = await page.locator('[data-search-mark="true"]').first.bounding_box()
        page_box = await page.locator(".pageview").bounding_box()
        mark_inside = bool(
            mark_box
            and page_box
            and mark_box["x"] >= page_box["x"] - 1
            and mark_box["y"] >= page_box["y"] - 1
            and mark_box["x"] + mark_box["width"] <= page_box["x"] + page_box["width"] + 1
            and mark_box["y"] + mark_box["height"] <= page_box["y"] + page_box["height"] + 1
        )
        # Next / previous cycles through multiple matches.
        await doc_input.fill("the")
        await page.wait_for_function(
            """() => {
              const el = document.querySelector('[class*=searchCount]');
              return el && /of \\d+/.test(el.textContent || '') && !/^1 of 1$/.test(el.textContent.trim());
            }""",
            timeout=15000,
        )
        count_before = (await page.locator("[class*=searchCount]").inner_text()).strip()
        await page.get_by_role("button", name="Next match").click()
        await page.wait_for_function(
            """(prev) => document.querySelector('[class*=searchCount]')?.textContent.trim() !== prev""",
            arg=count_before,
            timeout=10000,
        )
        count_next = (await page.locator("[class*=searchCount]").inner_text()).strip()
        await page.get_by_role("button", name="Previous match").click()
        await page.wait_for_function(
            """(want) => document.querySelector('[class*=searchCount]')?.textContent.trim() === want""",
            arg=count_before,
            timeout=10000,
        )
        marks_after = await page.locator('[data-search-mark="true"]').count()
        await page.keyboard.press("Escape")
        await page.wait_for_function(
            "() => !document.querySelector('input[aria-label=\"Search in document\"]')"
        )
        check(
            "search.indoc",
            opened_in_doc
            and "1 of 1" in count_text
            and mark_inside
            and count_before != count_next
            and marks_after > 0,
            f"inDoc={opened_in_doc} count={count_text!r} mark={mark_box} page={page_box} before={count_before!r} next={count_next!r} marks={marks_after}",
        )

        check("search.console", len(session.console_errors) == 0, "; ".join(session.console_errors[:3]))

    if failures():
        print("FAILED:", ", ".join(failures()), flush=True)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        print("usage: 10-search.py BASE_URL", file=sys.stderr)
        sys.exit(2)
    asyncio.run(main(sys.argv[1]))
