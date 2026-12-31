import asyncio
import sys

from lib import check, finish, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:4110"


async def main():
    async with logged_in(BASE) as session:
        page = session.page

        # --- nav.sidebar ---
        await session.goto("/")
        sidebar = page.locator("#app-sidebar")
        labels = ["My files", "Filter by", "Notebooks", "PDFs", "Ebooks", "Favorites", "Tags", "Trash"]
        visible = {}
        for label in labels:
            locator = sidebar.get_by_text(label, exact=True)
            visible[label] = await locator.count() > 0 and await locator.first.is_visible()
        check("nav.sidebar", all(visible.values()), f"missing: {[k for k, v in visible.items() if not v]}")

        # current item highlighted
        await sidebar.get_by_role("link", name="Tags").click()
        await page.wait_for_url("**/tags")
        await page.get_by_role("heading", name="Tags", level=1).wait_for()
        tags_bg = await sidebar.get_by_role("link", name="Tags").evaluate(
            "el => getComputedStyle(el).backgroundColor"
        )
        notebooks_bg = await sidebar.get_by_role("link", name="Notebooks").evaluate(
            "el => getComputedStyle(el).backgroundColor"
        )
        check(
            "nav.sidebar",
            tags_bg != notebooks_bg and tags_bg not in ("rgba(0, 0, 0, 0)", "transparent"),
            f"tags bg={tags_bg} notebooks bg={notebooks_bg}",
        )

        filter_routes = {
            "Notebooks": "/filter/notebooks",
            "PDFs": "/filter/pdfs",
            "Ebooks": "/filter/ebooks",
            "Favorites": "/filter/favorites",
        }
        for label, path in filter_routes.items():
            await sidebar.get_by_role("link", name=label, exact=True).click()
            await page.wait_for_url("**" + path)
            heading = await page.get_by_role("heading", level=1).inner_text()
            check("nav.sidebar", heading == label, f"{path} heading={heading!r}")

        await sidebar.get_by_role("link", name="Trash").click()
        await page.wait_for_url("**/trash")
        check(
            "nav.sidebar",
            await page.get_by_role("heading", name="Trash", level=1).is_visible(),
            "Trash heading missing",
        )

        # --- nav.account ---
        await session.goto("/")
        account_button = page.get_by_role("button", name="Account menu")
        await account_button.click()
        menu = page.get_by_role("menu", name="Account")
        await menu.wait_for()
        expected_items = ["Screen Share", "Connect a device", "Integrations", "Profile", "Log out"]
        menu_texts = await menu.inner_text()
        missing = [item for item in expected_items if item not in menu_texts]
        token = await page.evaluate("localStorage.getItem('authToken')")
        is_admin = False
        if token:
            import base64, json
            payload = token.split(".")[1]
            payload += "=" * (-len(payload) % 4)
            roles = json.loads(base64.urlsafe_b64decode(payload)).get("Roles") or []
            is_admin = "Admin" in roles
        admin_ok = ("Admin" in menu_texts) == is_admin
        check("nav.account", not missing and admin_ok, f"missing={missing} admin_ok={admin_ok} admin={is_admin}")

        # Esc closes the account menu
        await page.keyboard.press("Escape")
        try:
            await menu.wait_for(state="detached", timeout=10000)
            menu_gone = True
        except Exception:
            menu_gone = False
        check("nav.account", menu_gone, "menu did not close on Escape")

        # navigate to an account destination and back
        await account_button.click()
        await menu.get_by_role("menuitem", name="Integrations").click()
        await page.wait_for_url("**/integrations")
        await page.locator("main").get_by_text("Integrations", exact=True).wait_for()
        check(
            "nav.account",
            await page.locator("main").get_by_text("Integrations", exact=True).is_visible(),
            "Integrations page did not open",
        )

        # --- rm.routes: old addresses keep working ---
        old_routes = {
            "/documents": None,
            "/integrations": "Integrations",
            "/connect": None,
            "/screenshare": None,
            "/profile": "Reset password",
        }
        if is_admin:
            old_routes["/admin"] = "Users"
        for path, expected_text in old_routes.items():
            await session.goto(path)
            url_ok = "/login" not in page.url
            if expected_text:
                content_ok = await page.get_by_text(expected_text).first.is_visible()
            else:
                content_ok = await page.locator("main").inner_text() != ""
            no_match = await page.get_by_text("Page Not Found.").count() == 0
            check(
                "rm.routes",
                url_ok and content_ok and no_match,
                f"{path} url={page.url} content_ok={content_ok} no_match={no_match}",
            )

        # new routes and placeholders
        new_routes = {
            "/tags": "Tags",
            "/trash": "Trash",
            "/search": "Search",
            "/filter/notebooks": "Notebooks",
            "/filter/pdfs": "PDFs",
            "/filter/ebooks": "Ebooks",
            "/filter/favorites": "Favorites",
            "/folder/no-such-folder": "Folder",
            "/doc/no-such-doc": "Document",
        }
        for path, title in new_routes.items():
            await session.goto(path)
            visible_title = await page.get_by_role("heading", level=1).inner_text()
            check("rm.routes", visible_title == title, f"{path} title={visible_title!r}")

        # search icon goes to /search
        await session.goto("/")
        await page.get_by_role("button", name="Search").click()
        await page.wait_for_url("**/search")
        check("rm.routes", page.url.endswith("/search"), f"url={page.url}")

        # Phone layout: sidebar is hidden behind the Menu button
        await page.set_viewport_size({"width": 390, "height": 844})
        await session.goto("/")
        menu_button = page.get_by_role("button", name="Menu")
        check("nav.sidebar", await menu_button.is_visible(), "Menu button hidden at 390px")
        sidebar_box = await sidebar.bounding_box()
        hidden = sidebar_box is None or sidebar_box["x"] + sidebar_box["width"] <= 1
        check("nav.sidebar", hidden, f"sidebar visible at 390px: {sidebar_box}")
        await menu_button.click()
        await page.wait_for_timeout(300)
        sidebar_box = await sidebar.bounding_box()
        opened = sidebar_box is not None and sidebar_box["x"] >= -1 and sidebar_box["width"] > 150
        check("nav.sidebar", opened, f"drawer did not open: {sidebar_box}")
        await page.keyboard.press("Escape")
        await page.wait_for_timeout(300)
        sidebar_box = await sidebar.bounding_box()
        check(
            "nav.sidebar",
            sidebar_box is None or sidebar_box["x"] + sidebar_box["width"] <= 1,
            f"drawer did not close on Esc: {sidebar_box}",
        )
        await page.set_viewport_size({"width": 1280, "height": 733})

        # Folder dialog: opens, Esc closes. Import control exists.
        await session.goto("/")
        await page.get_by_role("button", name="Folder", exact=True).click()
        dialog = page.get_by_role("dialog")
        await dialog.wait_for()
        check("nav.account", await dialog.is_visible(), "folder dialog did not open")
        await page.keyboard.press("Escape")
        try:
            await dialog.wait_for(state="detached", timeout=10000)
            folder_closed = True
        except Exception:
            folder_closed = False
        check("nav.account", folder_closed, "folder dialog did not close on Esc")
        check(
            "nav.account",
            await page.locator('input[aria-label="Import files"]').count() == 1,
            "import file input missing",
        )
        check(
            "nav.account",
            len(session.console_errors) == 0,
            f"console errors: {session.console_errors[:3]}",
        )

        # --- rm.logout ---
        await session.goto("/")
        await page.get_by_role("button", name="Account menu").click()
        await page.get_by_role("menuitem", name="Log out").click()
        await page.wait_for_url("**/login")
        stored = await page.evaluate("localStorage.getItem('currentUser')")
        check("rm.logout", "/login" in page.url and stored is None, f"url={page.url} stored={stored}")
        await page.goto(BASE + "/")
        await page.wait_for_url("**/login")
        check("rm.logout", "/login" in page.url, f"protected route did not require login: {page.url}")

    finish()


asyncio.run(main())
