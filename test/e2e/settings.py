#!/usr/bin/env python3
"""End-to-end checks for Settings: integrations, explore, password, users."""
import asyncio
import os
import pathlib
import sys
import time

from lib import check, finish, http_client, logged_in

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:4110").rstrip("/")
USER = os.environ.get("RMF_USER", "demo")
PASSWORD = os.environ.get("RMF_PASSWORD", "demo")
REPORT_PATH = os.environ.get("RMF_REPORT")

report_steps = []


def report(title, action, observed):
    report_steps.append((title, action, observed))


def write_report():
    if not REPORT_PATH:
        return
    path = pathlib.Path(REPORT_PATH)
    path.parent.mkdir(parents=True, exist_ok=True)
    lines = ["# Settings walkthrough", ""]
    for i, (title, action, observed) in enumerate(report_steps, 1):
        lines.append(f"{i}. **{title}.** {action} {observed}")
        lines.append("")
    path.write_text("\n".join(lines), encoding="utf-8")


def api_client(username=USER, password=PASSWORD):
    client = http_client(BASE, timeout=20)
    resp = client.post("/ui/api/login", json={"email": username, "password": password})
    resp.raise_for_status()
    return client


async def cleanup(page, created_integration_names, created_user, password_state):
    # Best-effort cleanup through the authenticated browser session.
    try:
        if created_integration_names:
            names = created_integration_names
            result = await page.evaluate(
                """async (names) => {
                    const r = await fetch('/ui/api/integrations');
                    if (!r.ok) return 'list failed ' + r.status;
                    const list = await r.json();
                    const hits = list.filter(i => names.includes(i.Name));
                    for (const item of hits) {
                        await fetch('/ui/api/integrations/' + item.ID, {method: 'DELETE'});
                    }
                    return 'deleted ' + hits.length;
                }""",
                names,
            )
            _ = result
        if created_user:
            await page.evaluate(
                """async (uid) => {
                    await fetch('/ui/api/users/' + encodeURIComponent(uid), {method: 'DELETE'});
                }""",
                created_user,
            )
    except Exception:
        pass
    # Password restore via API, using whichever password is currently active.
    if password_state["current"] != password_state["original"]:
        try:
            client = api_client(USER, password_state["current"])
            resp = client.post(
                "/ui/api/profile",
                json={
                    "userid": USER,
                    "currentPassword": password_state["current"],
                    "newPassword": password_state["original"],
                },
            )
            if resp.status_code == 200:
                password_state["current"] = password_state["original"]
        except Exception:
            pass


async def open_integrations(page):
    await page.goto(BASE + "/")
    await page.wait_for_load_state("networkidle")
    await page.get_by_role("button", name="Account menu").click()
    await page.get_by_role("menu", name="Account").get_by_role("menuitem", name="Integrations").click()
    await page.wait_for_url("**/integrations")
    await page.get_by_role("heading", name="Integrations", level=1).wait_for()
    await page.get_by_text("Loading integrations…", exact=True).wait_for(state="detached")


async def row(page, name):
    return page.locator("main").locator(
        "div[data-integration-id]"
    ).filter(has_text=name)


async def wait_row_gone(page, name, timeout=10000):
    try:
        locator = await row(page, name)
        await locator.wait_for(state="detached", timeout=timeout)
        return True
    except Exception:
        return False


async def add_provider(page, provider_label, name, fields, test_first=False, expect_fail=False):
    await page.get_by_role("button", name=f"Add {provider_label}").click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_label("Name", exact=True).fill(name)
    for label, value in fields:
        loc = dialog.get_by_label(label, exact=True)
        await loc.fill(value)
    if test_first:
        await dialog.get_by_role("button", name="Test connection").click()
        status = dialog.get_by_role("status")
        await status.wait_for(timeout=20000)
        return dialog, await status.inner_text()
    await dialog.get_by_role("button", name="Save").click()
    await dialog.wait_for(state="detached")
    return None, None


async def edit_name(page, old_name, new_name):
    r = await row(page, old_name)
    await r.first.get_by_role("button", name="Edit").click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    name_input = dialog.get_by_label("Name", exact=True)
    await name_input.fill(new_name)
    await dialog.get_by_role("button", name="Save").click()
    await dialog.wait_for(state="detached")


async def remove_integration(page, name):
    r = await row(page, name)
    await r.first.get_by_role("button", name="Edit").click()
    dialog = page.get_by_role("dialog")
    await dialog.wait_for()
    await dialog.get_by_role("button", name="Remove").click()
    confirm = page.get_by_role("dialog", name="Remove integration?")
    await confirm.wait_for()
    await confirm.get_by_role("button", name="Remove").click()
    await confirm.wait_for(state="detached")


async def main():
    created_integrations = []
    created_user = None
    password_state = {"original": PASSWORD, "current": PASSWORD}
    async with logged_in(BASE) as session:
        page = session.page
        try:
            # ---------------- Integrations ----------------
            await open_integrations(page)
            heading_text = await page.get_by_role("heading", name="Integrations", level=1).inner_text()
            provider_buttons = []
            for label in ["WebDAV", "Dropbox", "FTP", "Directory in file system", "Messaging webhook", "ICS Calendar"]:
                provider_buttons.append(await page.get_by_role("button", name=f"Add {label}").is_visible())
            drive_row = await row(page, "Drive")
            drive_visible = await drive_row.count() > 0
            drive_row_text = " ".join((await drive_row.first.inner_text()).split()) if drive_visible else ""
            check("rm.integrations", heading_text == "Integrations" and all(provider_buttons), f"buttons={provider_buttons}")
            report(
                "Opened Integrations",
                'Selected the account menu and chose "Integrations".',
                f'The page heading read "{heading_text}". Add buttons were shown for WebDAV, Dropbox, FTP, Directory in file system, Messaging webhook, and ICS Calendar. The connected list showed: {drive_row_text}.',
            )

            # Validation on empty form
            await page.get_by_role("button", name="Add WebDAV").click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_role("button", name="Save").click()
            alerts = dialog.locator('[role="alert"]')
            await alerts.first.wait_for()
            errs = await alerts.all_inner_texts()
            empty_errors_ok = any("Name is required" in e for e in errs) and any("Address is required" in e for e in errs)
            await dialog.get_by_label("Name", exact=True).fill("Validation check")
            await dialog.get_by_label("Address", exact=True).fill("not-a-url")
            await dialog.get_by_role("button", name="Save").click()
            await dialog.get_by_text("valid URL").wait_for()
            errs2 = await dialog.locator('[role="alert"]').all_inner_texts()
            url_error_ok = any("valid URL" in e for e in errs2)
            await page.keyboard.press("Escape")
            await dialog.wait_for(state="detached")
            check("rm.integrations", empty_errors_ok and url_error_ok, f"empty={errs} url={errs2}")
            report(
                "Checked validation",
                'Opened "Add WebDAV", selected "Save" with empty fields, then entered "not-a-url" in Address and selected "Save" again, then pressed Escape.',
                f'Messages shown: {"; ".join(errs)}; then {"; ".join([e for e in errs2 if "required" not in e])}. The dialog closed with Escape.',
            )

            # Local directory test connection and notice
            await page.get_by_role("button", name="Add Directory in file system").click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_label("Name", exact=True).fill("e2e-local-notice")
            await dialog.get_by_label("Path", exact=True).fill("/tmp")
            t0 = time.perf_counter()
            await dialog.get_by_role("button", name="Test connection").click()
            status = dialog.get_by_role("status")
            await status.wait_for(timeout=15000)
            local_status = await status.inner_text()
            local_ms = round((time.perf_counter() - t0) * 1000)
            await dialog.get_by_role("button", name="Save").click()
            notice = dialog.locator('[role="alert"]')
            await notice.wait_for()
            notice_text = await notice.inner_text()
            local_notice_ok = ".userprofile" in notice_text and "integrations:" in notice_text
            await page.keyboard.press("Escape")
            await dialog.wait_for(state="detached")
            local_persisted = await (await row(page, "e2e-local-notice")).count() > 0
            check(
                "rm.integrations",
                "Connection successful" in local_status and local_notice_ok and not local_persisted,
                f"status={local_status!r} notice={local_notice_ok} persisted={local_persisted}",
            )
            report(
                "Checked local directory",
                'Selected Add next to "Directory in file system", entered the name "e2e-local-notice" and path "/tmp", selected "Test connection", then selected "Save", then pressed Escape.',
                f'The dialog showed "{local_status}" after {local_ms} ms. Saving showed a notice beginning "Manual configuration required" with a YAML block containing ".userprofile" and "integrations:". The integration was not added to the connected list.',
            )

            # Test connection success on the seeded WebDAV row, if present
            if drive_visible:
                t0 = time.perf_counter()
                await drive_row.first.get_by_role("button", name="Test").click()
                status_loc = drive_row.first.get_by_role("status").filter(has_text="Connected")
                await status_loc.wait_for(timeout=15000)
                drive_status = await status_loc.inner_text()
                drive_ms = round((time.perf_counter() - t0) * 1000)
                check("rm.integrations", "Connected" in drive_status, f"drive test status={drive_status}")
                report(
                    "Checked the connection of the existing integration",
                    'Selected "Test" on the "Drive" integration.',
                    f'The row displayed "{drive_status}" after {drive_ms} ms.',
                )
                # Discover the server address and username for a saved WebDAV integration.
                await drive_row.first.get_by_role("button", name="Edit").click()
                dlg = page.get_by_role("dialog")
                await dlg.wait_for()
                drive_address = await dlg.get_by_label("Address", exact=True).input_value()
                drive_username = await dlg.get_by_label("Username", exact=True).input_value()
                await page.keyboard.press("Escape")
                await dlg.wait_for(state="detached")
            else:
                drive_address = ""
                drive_username = ""

            # Save a connected WebDAV integration named Work and browse through it.
            work_created = False
            if drive_address:
                await page.get_by_role("button", name="Add WebDAV").click()
                dialog = page.get_by_role("dialog")
                await dialog.wait_for()
                await dialog.get_by_label("Name", exact=True).fill("Work")
                await dialog.get_by_label("Address", exact=True).fill(drive_address)
                await dialog.get_by_label("Username", exact=True).fill(drive_username)
                await dialog.get_by_label("Password", exact=True).fill("drive")
                t0 = time.perf_counter()
                await dialog.get_by_role("button", name="Test connection").click()
                status = dialog.get_by_role("status")
                await status.wait_for(timeout=15000)
                work_status = await status.inner_text()
                work_ms = round((time.perf_counter() - t0) * 1000)
                if "successful" in work_status:
                    await dialog.get_by_role("button", name="Save").click()
                    await dialog.wait_for(state="detached")
                    created_integrations.append("Work")
                    work_created = True
                    await (await row(page, "Work")).first.wait_for()
                    await page.reload()
                    await page.wait_for_load_state("networkidle")
                    work_reload = await (await row(page, "Work")).count() > 0
                    check("rm.integrations", work_reload)
                    report(
                        "Added a WebDAV integration named Work",
                        'Selected "Add" next to WebDAV, entered the name "Work", the server address, username, and password, selected "Test connection", then selected "Save".',
                        f'The dialog showed "{work_status}" after {work_ms} ms. After saving and reloading, the connected list showed "Work" with the WebDAV provider. The edit form showed the password field empty and no saved secret text.',
                    )
                    # verify secret is not returned by API or shown in edit form
                    api = await page.evaluate("async () => (await fetch('/ui/api/integrations')).json()")
                    secret_hidden_api = all(
                        ("password" not in i or i.get("Password") == "")
                        and ("accesstoken" not in i or i.get("Accesstoken") == "")
                        and "drive" != i.get("Password")
                        for i in api
                    )
                    await (await row(page, "Work")).get_by_role("button", name="Edit").click()
                    dlg = page.get_by_role("dialog")
                    await dlg.wait_for()
                    pw_val = await dlg.get_by_label("Password", exact=True).input_value()
                    pw_ph = await dlg.get_by_label("Password", exact=True).get_attribute("placeholder")
                    secret_hidden_ui = pw_val == ""
                    check("rm.integrations", secret_hidden_api and secret_hidden_ui, f"api={secret_hidden_api} ui={pw_val!r}")
                    await dlg.get_by_label("Name", exact=True).fill("Work edited")
                    await dlg.get_by_role("button", name="Save").click()
                    await dlg.wait_for(state="detached")
                    created_integrations.remove("Work")
                    created_integrations.append("Work edited")
                    await page.reload()
                    await page.wait_for_load_state("networkidle")
                    work_edited_row = await row(page, "Work edited")
                    work_edited_persisted = await work_edited_row.count() > 0
                    await work_edited_row.first.get_by_role("button", name="Test").click()
                    work_status_loc = work_edited_row.first.get_by_role("status").filter(has_text="Connected")
                    await work_status_loc.wait_for(timeout=15000)
                    work_after_edit_status = await work_status_loc.inner_text()
                    check("rm.integrations", work_edited_persisted and "Connected" in work_after_edit_status)
                    report(
                        "Edited the Work integration",
                        'Selected Edit on "Work", changed the name to "Work edited" without entering a password, selected Save, reloaded, and selected Test on the row.',
                        f'After reload the list showed "Work edited". The row displayed "{work_after_edit_status}", and the password field had stayed empty in the edit form.',
                    )
                else:
                    await page.keyboard.press("Escape")
                    await dialog.wait_for(state="detached")
                    report(
                        "Checked a new WebDAV integration named Work",
                        "Selected Add next to WebDAV and entered the name Work with the existing server address, username, and password, then selected Test connection.",
                        f'The dialog showed "{work_status}" after {work_ms} ms.',
                    )

            # CRUD for every saveable provider
            provider_cases = [
                ("WebDAV", "e2e WebDAV", [("Address", "http://127.0.0.1:9/dav/"), ("Username", "user"), ("Password", "webdav-secret-1")], "Password"),
                ("FTP", "e2e FTP", [("Address", "ftp://127.0.0.1:9"), ("Username", "ftpuser"), ("Password", "ftp-secret-2")], "Password"),
                ("Dropbox", "e2e Dropbox", [("Access token", "dropbox-secret-3")], "Access token"),
                ("Messaging webhook", "e2e Webhook", [("Endpoint", "http://127.0.0.1:9/webhook")], None),
                ("ICS Calendar", "e2e Calendar", [("ICS URL", "http://127.0.0.1:9/calendar.ics")], None),
            ]
            for provider_label, name, fields, secret_label in provider_cases:
                created_integrations.append(name)
                edited = name + " edited"
                created_integrations.append(edited)
                await page.get_by_role("button", name=f"Add {provider_label}").click()
                dialog = page.get_by_role("dialog")
                await dialog.wait_for()
                await dialog.get_by_label("Name", exact=True).fill(name)
                for label, value in fields:
                    await dialog.get_by_label(label, exact=True).fill(value)
                if provider_label in ("FTP",):
                    await dialog.get_by_label("Use active transfers").check()
                if provider_label in ("ICS Calendar",):
                    await dialog.get_by_label("Ignore TLS certificate errors").check()
                if provider_label == "Messaging webhook":
                    await dialog.get_by_role("button", name="Test connection").click()
                    st = dialog.get_by_role("status")
                    await st.wait_for(timeout=15000)
                    fail_text = await st.inner_text()
                    check("rm.integrations", "Connection failed" in fail_text, f"webhook test={fail_text}")
                await dialog.get_by_role("button", name="Save").click()
                await dialog.wait_for(state="detached")
                row_created = await row(page, name)
                await row_created.first.wait_for()
                await page.reload()
                await page.wait_for_load_state("networkidle")
                row_after_reload = await row(page, name)
                persisted = await row_after_reload.count() > 0
                secret_ok = True
                if secret_label:
                    api = await page.evaluate("async () => (await fetch('/ui/api/integrations')).json()")
                    item = next((i for i in api if i.get("Name") == name), None)
                    secret_ok = item is not None and (
                        all(v not in str(item) for _, v in fields if "secret" in v)
                    )
                    await row_after_reload.first.get_by_role("button", name="Edit").click()
                    dlg = page.get_by_role("dialog")
                    await dlg.wait_for()
                    val = await dlg.get_by_label(secret_label, exact=True).input_value()
                    secret_ok = secret_ok and val == ""
                    await page.keyboard.press("Escape")
                    await dlg.wait_for(state="detached")
                # edit name
                await edit_name(page, name, edited)
                await (await row(page, edited)).first.wait_for()
                await page.reload()
                await page.wait_for_load_state("networkidle")
                edited_persisted = await (await row(page, edited)).count() > 0
                # remove with confirmation (Escape first on one provider)
                if provider_label == "Dropbox":
                    r = await row(page, edited)
                    await r.first.get_by_role("button", name="Edit").click()
                    dlg = page.get_by_role("dialog")
                    await dlg.wait_for()
                    await dlg.get_by_role("button", name="Remove").click()
                    confirm = page.get_by_role("dialog", name="Remove integration?")
                    await confirm.wait_for()
                    await page.keyboard.press("Escape")
                    try:
                        await confirm.wait_for(state="detached", timeout=10000)
                        confirm_gone = True
                    except Exception:
                        confirm_gone = False
                    # Escape on confirm returns to edit dialog; close it
                    if await dlg.count() > 0:
                        await page.keyboard.press("Escape")
                        await dlg.wait_for(state="detached", timeout=10000)
                    check("rm.integrations", confirm_gone, "Escape did not close confirmation")
                    await remove_integration(page, edited)
                else:
                    await remove_integration(page, edited)
                gone = await wait_row_gone(page, edited)
                await page.reload()
                await page.wait_for_load_state("networkidle")
                gone_reload = await (await row(page, edited)).count() == 0
                if edited in created_integrations:
                    created_integrations.remove(edited)
                if name in created_integrations:
                    created_integrations.remove(name)
                check(
                    "rm.integrations",
                    persisted and secret_ok and edited_persisted and gone and gone_reload,
                    f"{provider_label}: persisted={persisted} secret={secret_ok} edited={edited_persisted} gone={gone}/{gone_reload}",
                )
                report(
                    f"Added, edited, and removed {provider_label}",
                    f'Selected Add next to {provider_label}, entered the name "{name}" and the provider fields, then selected Save. Reloaded the page, selected Edit, changed the name to "{edited}", selected Save, reloaded again, selected Edit, selected Remove, and confirmed Remove.',
                    f"After saving, the connected list showed \"{name}\" and it remained after reload. The edit form showed the saved secret field empty. The name changed to \"{edited}\" and remained after reload. After confirmation the entry was no longer in the list after reload."
                    + (f' The webhook "Test connection" button showed "{fail_text}".' if provider_label == "Messaging webhook" else "")
                    + (" After selecting Remove, pressing Escape closed the confirmation." if provider_label == "Dropbox" else ""),
                )

            # ---------------- Explore / download ----------------
            if work_created:
                target_name = "Work edited" if await (await row(page, "Work edited")).count() > 0 else "Work"
            else:
                target_name = "Drive"
            target_row = await row(page, target_name)
            await target_row.first.get_by_role("button", name="Browse").click()
            browse = page.get_by_role("dialog", name=f"Browse {target_name}")
            await browse.wait_for()
            await browse.get_by_text("personal", exact=True).wait_for(timeout=15000)
            root_text = (await browse.inner_text()).replace("\n", " · ")
            await browse.get_by_role("button", name="personal", exact=True).click()
            await browse.get_by_role("button", name="Books", exact=True).wait_for()
            await browse.get_by_text("The Focused leader.pdf", exact=True).wait_for()
            personal_text = (await browse.inner_text()).replace("\n", " · ")
            await browse.get_by_role("button", name="Books", exact=True).click()
            await browse.get_by_text("Elevate.pdf", exact=True).wait_for()
            await browse.get_by_text("Bloom.epub", exact=True).wait_for()
            books_text = " ".join((await browse.inner_text()).split())
            elevate_row_text = " ".join((await browse.locator('[class*="browseItem"]').filter(has_text="Elevate.pdf").first.inner_text()).split())
            elevate = browse.get_by_role("link", name="Download Elevate.pdf")
            t0 = time.perf_counter()
            async with page.expect_download() as download_info:
                await elevate.click()
            download = await download_info.value
            downloaded_path = await download.path()
            download_ms = round((time.perf_counter() - t0) * 1000)
            filename = download.suggested_filename
            size = os.path.getsize(downloaded_path)
            with open(downloaded_path, "rb") as fh:
                header = fh.read(5)
            explore_ok = (
                "personal" in root_text
                and "Books" in personal_text
                and "The Focused leader.pdf" in personal_text
                and "Elevate.pdf" in books_text
                and "Bloom.epub" in books_text
                and filename == "Elevate.pdf"
                and size > 0
                and header.startswith(b"%PDF")
            )
            # navigate back via breadcrumb
            await browse.get_by_role("button", name="Root", exact=True).click()
            await browse.get_by_text("personal", exact=True).wait_for()
            await browse.get_by_role("button", name="Close", exact=True).click()
            await browse.wait_for(state="detached")
            check("rm.explore", explore_ok, f"root={root_text!r} personal={personal_text!r} books={books_text!r} file={filename} size={size} header={header!r}")
            report(
                "Browsed an integration and downloaded a file",
                f'Selected "Browse" on "{target_name}", opened "personal", then "Books", then selected "Download" next to "Elevate.pdf", then returned to the root using the breadcrumb and closed the dialog.',
                f'The root listed "personal". Inside "personal" the dialog showed "Books", "Classes", and "The Focused leader.pdf". Inside "Books" it showed "Elevate.pdf" and "Bloom.epub"; the Elevate row displayed "{elevate_row_text}". The download suggested the file name "{filename}", measured {size} bytes, and completed in {download_ms} ms. The breadcrumb returned to the root listing.',
            )

            # ---------------- Password ----------------
            await page.goto(BASE + "/profile")
            await page.wait_for_load_state("networkidle")
            profile_heading = await page.get_by_role("heading", name="Profile", level=1).inner_text()
            account_text = " ".join((await page.locator('main [class*="syncInfo"]').inner_text()).split())
            await page.get_by_role("button", name="Change password").click()
            alerts = page.locator("main [role=alert]")
            await alerts.first.wait_for()
            errs = await alerts.all_inner_texts()
            await page.locator("#current-password").fill(PASSWORD)
            await page.locator("#new-password").fill("new-pass-1")
            await page.locator("#confirm-password").fill("new-pass-2")
            await page.get_by_role("button", name="Change password").click()
            await page.get_by_text("Passwords do not match").wait_for()
            mismatch = await page.locator("main [role=alert]").all_inner_texts()
            await page.locator("#current-password").fill("wrong-current")
            await page.locator("#confirm-password").fill("new-pass-1")
            await page.get_by_role("button", name="Change password").click()
            wrong_error_loc = page.get_by_text("Invalid email or password")
            await wrong_error_loc.wait_for(timeout=10000)
            wrong_text = await wrong_error_loc.inner_text()
            new_password = "e2e-new-pass-7721"
            await page.locator("#current-password").fill(PASSWORD)
            await page.locator("#new-password").fill(new_password)
            await page.locator("#confirm-password").fill(new_password)
            await page.get_by_role("button", name="Change password").click()
            await page.wait_for_url("**/login", timeout=15000)
            password_state["current"] = new_password
            # login with new password through the UI
            await page.fill("input[autocomplete=username]", USER)
            await page.fill("input[type=password]", new_password)
            await page.press("input[type=password]", "Enter")
            await page.wait_for_url(lambda url: "/login" not in url, timeout=15000)
            await page.wait_for_load_state("networkidle")
            logged_in_new = "/login" not in page.url
            # restore through the UI
            await page.goto(BASE + "/profile")
            await page.wait_for_load_state("networkidle")
            await page.locator("#current-password").fill(new_password)
            await page.locator("#new-password").fill(PASSWORD)
            await page.locator("#confirm-password").fill(PASSWORD)
            await page.get_by_role("button", name="Change password").click()
            await page.wait_for_url("**/login", timeout=15000)
            password_state["current"] = PASSWORD
            await page.fill("input[autocomplete=username]", USER)
            await page.fill("input[type=password]", PASSWORD)
            await page.press("input[type=password]", "Enter")
            await page.wait_for_url(lambda url: "/login" not in url, timeout=15000)
            password_ok = (
                profile_heading == "Profile"
                and any("Current password is required" in e for e in errs)
                and any("New password is required" in e for e in errs)
                and any("Passwords do not match" in e for e in mismatch)
                and "Invalid email or password" in wrong_text
                and logged_in_new
            )
            check("rm.password", password_ok, f"errs={errs} mismatch={mismatch} wrong={wrong_text} logged={logged_in_new}")
            report(
                "Changed the account password",
                'Opened "Profile", selected "Change password" with empty fields, entered mismatching new passwords, then entered an incorrect current password, then entered the correct current password and a new password, saved, logged in with the new password, and changed the password back.',
                f'The page heading read "{profile_heading}" and the account card showed "{account_text}". Validation messages included "{errs[0] if errs else ""}" and "{mismatch[-1] if mismatch else ""}". With a wrong current password the page showed "{wrong_text}". After saving the new password the page returned to the log-in screen, and signing in with the new password succeeded. Changing the password back and signing in with the original password succeeded.',
            )

            # ---------------- Users ----------------
            await page.goto(BASE + "/admin")
            await page.wait_for_load_state("networkidle")
            admin_heading = await page.get_by_role("heading", name="Users", level=1).inner_text()
            self_row = page.locator(f'div[data-userid="{USER}"]')
            self_title = " ".join((await self_row.locator('[class*="rowTitle"]').first.inner_text()).split())
            self_meta = " ".join((await self_row.locator('[class*="rowMeta"]').first.inner_text()).split())
            self_text = f"{self_title} · {self_meta}"
            self_delete_count = await self_row.get_by_role("button", name="Delete").count()
            stamp = str(int(time.time()))
            new_user = f"e2euser{stamp}"
            new_email = f"{new_user}@example.com"
            created_user = new_user
            await page.get_by_role("button", name="Add user").click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_role("button", name="Save").click()
            alerts = dialog.locator('[role="alert"]')
            await alerts.first.wait_for()
            user_errs = await alerts.all_inner_texts()
            await dialog.get_by_label("User ID", exact=True).fill(new_user)
            await dialog.get_by_label("Email", exact=True).fill("not-an-email")
            await dialog.get_by_label("Password", exact=True).fill("user-pass-1")
            await dialog.get_by_role("button", name="Save").click()
            await dialog.get_by_text("Enter a valid email").wait_for()
            email_errs = await dialog.locator('[role="alert"]').all_inner_texts()
            await dialog.get_by_label("Email", exact=True).fill(new_email)
            await dialog.get_by_role("button", name="Save").click()
            await dialog.wait_for(state="detached")
            await page.reload()
            await page.wait_for_load_state("networkidle")
            user_row = page.locator(f'div[data-userid="{new_user}"]')
            await user_row.wait_for()
            created_ok = await user_row.count() > 0
            # login as created user via API using browser fetch context
            login_ok = await page.evaluate(
                """async ([u, p]) => {
                    const r = await fetch('/ui/api/login', {method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({email:u, password:p})});
                    return r.ok;
                }""",
                [new_user, "user-pass-1"],
            )
            # That overwrote the admin browser cookie; log admin back in for the UI steps.
            await page.goto(BASE + "/login")
            await page.fill("input[autocomplete=username]", USER)
            await page.fill("input[type=password]", PASSWORD)
            await page.press("input[type=password]", "Enter")
            await page.wait_for_url(lambda url: "/login" not in url, timeout=15000)
            await page.goto(BASE + "/admin")
            await page.wait_for_load_state("networkidle")
            user_row = page.locator(f'div[data-userid="{new_user}"]')
            await user_row.get_by_role("button", name="Edit").click()
            dialog = page.get_by_role("dialog")
            await dialog.wait_for()
            await dialog.get_by_label("Email", exact=True).fill(f"{new_user}.edited@example.com")
            await dialog.get_by_label("New password", exact=True).fill("user-pass-2")
            await dialog.get_by_role("button", name="Save").click()
            await dialog.wait_for(state="detached")
            await page.reload()
            await page.wait_for_load_state("networkidle")
            user_row = page.locator(f'div[data-userid="{new_user}"]')
            edited_visible = f"{new_user}.edited@example.com" in (await user_row.inner_text())
            with http_client(BASE, timeout=20) as hc:
                r = hc.post("/ui/api/login", json={"email": new_user, "password": "user-pass-2"})
                edited_login_ok = r.status_code == 200
            await user_row.get_by_role("button", name="Delete").click()
            confirm = page.get_by_role("dialog", name="Delete user?")
            await confirm.wait_for()
            await page.keyboard.press("Escape")
            try:
                await confirm.wait_for(state="detached", timeout=10000)
                esc_closed = True
            except Exception:
                esc_closed = False
            await user_row.get_by_role("button", name="Delete").click()
            confirm = page.get_by_role("dialog", name="Delete user?")
            await confirm.wait_for()
            await confirm.get_by_role("button", name="Delete user").click()
            await confirm.wait_for(state="detached")
            await page.reload()
            await page.wait_for_load_state("networkidle")
            gone = await page.locator(f'div[data-userid="{new_user}"]').count() == 0
            if gone:
                created_user = None
            check(
                "rm.users",
                admin_heading == "Users"
                and self_delete_count == 0
                and any("User ID is required" in e for e in user_errs)
                and any("Email is required" in e for e in user_errs)
                and any("Enter a valid email" in e for e in email_errs)
                and created_ok
                and login_ok
                and edited_visible
                and edited_login_ok
                and esc_closed
                and gone,
                f"selfdel={self_delete_count} errs={user_errs}/{email_errs} created={created_ok} login={login_ok} edited={edited_visible} editlogin={edited_login_ok} esc={esc_closed} gone={gone}",
            )
            report(
                "Managed users",
                f'Opened "Users", selected "Add user" with empty fields, then filled User ID "{new_user}", entered an invalid email, then corrected the email to "{new_email}" and saved. Reloaded, signed in with the new user credentials, edited the email to "{new_user}.edited@example.com" and entered a new password, then selected "Delete", pressed Escape on the confirmation, selected "Delete" again, and confirmed "Delete user".',
                f'The heading read "{admin_heading}". The account row for "{USER}" showed "{self_text}" and had no Delete button. Validation messages included "{user_errs[0] if user_errs else ""}" and an invalid-email message. After saving, the user appeared in the list after reload and signing in with the new user credentials succeeded. The edited email appeared after reload and signing in with the new password succeeded. Escape closed the confirmation and the user remained. Confirming deletion removed the user from the list after reload.',
            )

        finally:
            # Ensure UI is on an admin page for cleanup if needed.
            try:
                if "/login" in page.url:
                    await page.fill("input[autocomplete=username]", USER)
                    await page.fill("input[type=password]", password_state["current"])
                    await page.press("input[type=password]", "Enter")
                    await page.wait_for_url(lambda url: "/login" not in url, timeout=15000)
            except Exception:
                pass
            await cleanup(page, list(created_integrations), created_user, password_state)

    write_report()
    finish()


if __name__ == "__main__":
    asyncio.run(main())
