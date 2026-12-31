import asyncio
import datetime
import json
import os
import re
import sys
import uuid

from lib import browser_page, check, finish, logged_in

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:4110"
USER = os.environ.get("RMF_USER", "demo")
PASSWORD = os.environ.get("RMF_PASSWORD", "demo")
CODE_RE = re.compile(r"^[A-Z]{4} [A-Z]{4}$")


def unexpected_errors(errors):
    return [e for e in errors if "Failed to load resource" not in e]


async def test_login():
    async with browser_page(BASE, login=False) as page:
        errors = []
        page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
        page.on("pageerror", lambda e: errors.append(str(e)))

        await page.goto(BASE + "/login")
        await page.wait_for_load_state("networkidle")

        check(
            "pair.login",
            await page.get_by_role("heading", name="Working across devices").is_visible(),
            "start screen heading missing",
        )
        start_button = page.get_by_role("button", name="Log in", exact=True)
        check("pair.login", await start_button.is_visible(), "start screen Log in button missing")
        await start_button.click()
        await page.get_by_role("heading", name="Log in", exact=True).wait_for()

        user_input = page.locator('input[autocomplete="username"]')
        pass_input = page.locator('input[autocomplete="current-password"]')
        check(
            "pair.login",
            await user_input.count() == 1 and await pass_input.count() == 1,
            "login inputs missing",
        )
        check(
            "pair.login",
            await page.get_by_label("Email").count() == 1
            and await page.get_by_label("Password").count() == 1,
            "login inputs are not associated with labels",
        )

        # Empty submit shows a validation error.
        await page.locator('form button[type="submit"]').click()
        alert = page.get_by_role("alert")
        await alert.wait_for()
        check(
            "pair.login",
            "Enter your email and password" in (await alert.inner_text()),
            f"empty submit error: {await alert.inner_text()!r}",
        )

        # Wrong credentials fail with a readable error.
        await user_input.fill(USER)
        await pass_input.fill("definitely-wrong-password")
        await pass_input.press("Enter")
        await page.wait_for_function(
            "() => (document.querySelector('[role=alert]')?.textContent || '').includes('Incorrect')"
        )
        check(
            "pair.login",
            "Incorrect email or password" in (await alert.inner_text()),
            f"wrong password error: {await alert.inner_text()!r}",
        )

        # Keyboard login with Enter succeeds.
        await user_input.fill(USER)
        await pass_input.fill(PASSWORD)
        await pass_input.press("Enter")
        await page.wait_for_url(lambda url: "/login" not in url)
        stored = await page.evaluate("localStorage.getItem('authToken')")
        check("pair.login", bool(stored), "auth token was not stored after login")

        # Phone layout: 390x844 without horizontal overflow.
        await page.evaluate("localStorage.clear()")
        await page.set_viewport_size({"width": 390, "height": 844})
        await page.goto(BASE + "/login")
        await page.wait_for_load_state("networkidle")
        metrics = await page.evaluate(
            "({sw: document.documentElement.scrollWidth, iw: window.innerWidth})"
        )
        box = await page.get_by_role("button", name="Log in", exact=True).bounding_box()
        check(
            "pair.login",
            metrics["sw"] <= metrics["iw"]
            and box is not None
            and box["x"] >= 0
            and box["x"] + box["width"] <= 390,
            f"mobile overflow metrics={metrics} box={box}",
        )
        check(
            "pair.login",
            len(unexpected_errors(errors)) == 0,
            f"console errors: {unexpected_errors(errors)[:3]}",
        )


async def test_register_rules():
    async with browser_page(BASE, login=False) as page:
        async def fake_no_users(route):
            await route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps(
                    {"hasUsers": False, "firstUser": True, "registrationOpen": False}
                ),
            )

        await page.route("**/ui/api/info", fake_no_users)
        await page.goto(BASE + "/login")
        await page.wait_for_load_state("networkidle")
        await page.get_by_role("button", name="Log in", exact=True).click()
        first_text = page.get_by_text(re.compile("no accounts yet", re.I))
        try:
            await first_text.wait_for()
            first_visible = True
        except Exception:
            first_visible = False
        check(
            "rm.register",
            first_visible,
            "first-user creation text missing when there are no users",
        )

        await page.unroute("**/ui/api/info")
        info = await page.evaluate("fetch('/ui/api/info').then(r => r.json())")
        check(
            "rm.register",
            info.get("hasUsers") is True and info.get("firstUser") is False,
            f"server info after seeded user: {info}",
        )
        status = await page.evaluate(
            """async () => {
                const r = await fetch('/ui/api/register', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({email: 'e2e-register-probe', password: 'pw'}),
                });
                return r.status;
            }"""
        )
        check(
            "rm.register",
            status == 400,
            f"registration should be closed by default, got HTTP {status}",
        )


async def test_connect():
    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/connect")
        await page.get_by_role("heading", name="Connect a device").wait_for()

        code_box = page.locator('[aria-label^="Verification code"]')
        await page.wait_for_function(
            """() => {
                const el = document.querySelector('[aria-label^="Verification code"]');
                return el && /^[A-Z]{4} [A-Z]{4}$/.test(el.textContent.trim());
            }"""
        )
        display = (await code_box.inner_text()).strip()
        check("pair.code", bool(CODE_RE.match(display)), f"unexpected code: {display!r}")

        countdown = page.get_by_text(re.compile(r"Code expires in \d:\d\d"))
        await countdown.wait_for()
        first = await countdown.inner_text()
        await page.wait_for_timeout(1300)
        second = await countdown.inner_text()
        check(
            "pair.code",
            first != second and "Code expires in" in second,
            f"countdown did not tick: {first!r} -> {second!r}",
        )

        await session.context.grant_permissions(["clipboard-read", "clipboard-write"])
        await page.get_by_role("button", name="Copy code").click()
        await page.get_by_role("button", name="Copied").wait_for()
        clip = await page.evaluate("navigator.clipboard.readText()")
        check(
            "pair.code",
            clip.strip().lower() == display.replace(" ", "").lower(),
            f"clipboard={clip!r} display={display!r}",
        )

        # The displayed code really pairs a device through the tablet API.
        device_status = await page.evaluate(
            """async (code) => {
                const r = await fetch('/token/json/2/device/new', {
                    method: 'POST',
                    headers: {'Content-Type': 'application/json'},
                    body: JSON.stringify({
                        code,
                        deviceDesc: 'reMarkable 2',
                        deviceID: 'e2e-pair-device',
                    }),
                });
                return r.status;
            }""",
            display.replace(" ", "").lower(),
        )
        check("pair.code", device_status == 200, f"device pairing status={device_status}")

        await page.get_by_role("button", name="Get a new code").click()
        await page.wait_for_function(
            """(old) => {
                const el = document.querySelector('[aria-label^="Verification code"]');
                const text = el ? el.textContent.trim() : '';
                return /^[A-Z]{4} [A-Z]{4}$/.test(text) && text !== old;
            }""",
            arg=display,
        )
        new_display = (await code_box.inner_text()).strip()
        check("pair.code", new_display != display, "new code did not replace the old code")

        # Simulate a short expiry to exercise the expired state.
        async def short_expiry(route):
            expires = (
                datetime.datetime.now(datetime.timezone.utc)
                + datetime.timedelta(seconds=1.2)
            ).isoformat().replace("+00:00", "Z")
            await route.fulfill(
                status=200,
                content_type="application/json",
                body=json.dumps({"code": "expiredx", "expiresAt": expires}),
            )

        await page.route("**/ui/api/connect/code", short_expiry)
        await page.get_by_role("button", name="Get a new code").click()
        await page.get_by_text(re.compile("This code has expired")).wait_for(timeout=6000)
        check(
            "pair.code",
            await page.get_by_role("button", name="Copy code").is_disabled(),
            "Copy code should be disabled when the code has expired",
        )
        await page.unroute("**/ui/api/connect/code")
        await page.get_by_role("button", name="Get a new code").click()
        await page.get_by_text(re.compile(r"Code expires in \d:\d\d")).wait_for()

        steps_ok = (
            await page.get_by_role("heading", name="On your paper tablet").count() == 1
            and await page.get_by_role(
                "heading", name="On the desktop and mobile apps"
            ).count() == 1
        )
        steps_text = await page.locator("section").inner_text()
        check(
            "pair.code",
            steps_ok and "Settings" in steps_text and "Log in" in steps_text,
            "tablet / app pairing steps missing",
        )

        # Legacy /pair paths still open the page.
        await session.goto("/pair/app")
        check(
            "pair.code",
            await page.get_by_role("heading", name="Connect a device").is_visible(),
            "/pair/app did not open the connect page",
        )

        await page.set_viewport_size({"width": 390, "height": 844})
        await page.goto(BASE + "/connect")
        await page.wait_for_function(
            """() => {
                const el = document.querySelector('[aria-label^="Verification code"]');
                return el && /^[A-Z]{4} [A-Z]{4}$/.test(el.textContent.trim());
            }"""
        )
        metrics = await page.evaluate(
            "({sw: document.documentElement.scrollWidth, iw: window.innerWidth})"
        )
        check(
            "pair.code",
            metrics["sw"] <= metrics["iw"],
            f"mobile connect page overflow: {metrics}",
        )
        check(
            "pair.login",
            len(unexpected_errors(session.console_errors)) == 0,
            f"console errors: {unexpected_errors(session.console_errors)[:3]}",
        )


async def test_passcode_resets():
    async with logged_in(BASE) as session:
        page = session.page
        await session.goto("/")
        created = []

        async def tokens():
            result = await page.evaluate(
                """async () => {
                    const code = await fetch('/ui/api/connect/code').then(r => r.json());
                    const deviceRes = await fetch('/token/json/2/device/new', {
                        method: 'POST',
                        headers: {'Content-Type': 'application/json'},
                        body: JSON.stringify({
                            code: code.code,
                            deviceDesc: 'e2e tablet',
                            deviceID: 'e2e-passcode-device',
                        }),
                    });
                    const deviceToken = (await deviceRes.text()).trim().replace(/^"|"$/g, '');
                    const userRes = await fetch('/token/json/2/user/new', {
                        method: 'POST',
                        headers: {'Authorization': 'Bearer ' + deviceToken},
                    });
                    return {
                        deviceStatus: deviceRes.status,
                        userStatus: userRes.status,
                        token: (await userRes.text()).trim().replace(/^"|"$/g, ''),
                    };
                }"""
            )
            return result

        async def create_reset(token, request_id):
            return await page.evaluate(
                """async ({token, id}) => {
                    const r = await fetch('/passcode/v1/resets/' + id, {
                        method: 'POST',
                        headers: {'Authorization': 'Bearer ' + token},
                    });
                    return r.status;
                }""",
                {"token": token, "id": request_id},
            )

        async def get_reset(token, request_id):
            return await page.evaluate(
                """async ({token, id}) => {
                    const r = await fetch('/passcode/v1/resets/' + id, {
                        headers: {'Authorization': 'Bearer ' + token},
                    });
                    const body = await r.text();
                    return {status: r.status, body};
                }""",
                {"token": token, "id": request_id},
            )

        async def cleanup(request_id):
            if request_id not in created:
                return
            if "/login" in page.url:
                return
            try:
                await page.evaluate(
                    """async (id) => {
                        await fetch('/ui/api/passcode/resets/' + id, {method: 'DELETE'});
                    }""",
                    request_id,
                )
            except Exception:
                pass
            if request_id in created:
                created.remove(request_id)

        try:
            tok = await tokens()
            check(
                "rm.passcode",
                tok["deviceStatus"] == 200 and tok["userStatus"] == 200 and bool(tok["token"]),
                f"could not obtain tablet token: {tok}",
            )

            id1 = "e2e-reset-" + uuid.uuid4().hex[:10]
            created.append(id1)
            status = await create_reset(tok["token"], id1)
            check("rm.passcode", status == 201, f"create reset status={status}")

            await page.reload()
            await page.wait_for_load_state("networkidle")
            await page.get_by_text("Passcode reset requested").first.wait_for(timeout=8000)
            check(
                "rm.passcode",
                "e2e tablet"
                in (
                    await page.locator(
                        'section[aria-label="Passcode reset requests"]'
                    ).inner_text()
                ),
                "reset banner does not identify the device",
            )
            account_button = page.get_by_role(
                "button", name=re.compile(r"Account menu.*1 passcode reset request")
            )
            check(
                "rm.passcode",
                await account_button.is_visible(),
                "account control does not announce the pending reset",
            )
            await account_button.click()
            menu = page.get_by_role("menu", name="Account")
            pending_item = menu.get_by_text("1 passcode reset request")
            try:
                await pending_item.wait_for()
                pending_visible = True
            except Exception:
                pending_visible = False
            check(
                "rm.passcode",
                pending_visible,
                "account menu does not show the pending reset",
            )
            await page.keyboard.press("Escape")

            await page.get_by_role("button", name="Approve", exact=True).click()
            await page.get_by_text("Passcode reset requested").first.wait_for(
                state="detached", timeout=6000
            )
            approved = await get_reset(tok["token"], id1)
            check(
                "rm.passcode",
                approved["status"] == 200 and json.loads(approved["body"]).get("Approved") is True,
                f"approve result: {approved}",
            )
            try:
                await page.get_by_role("button", name="Account menu", exact=True).wait_for()
                no_badge_after_approve = True
            except Exception:
                no_badge_after_approve = False
            check(
                "rm.passcode",
                no_badge_after_approve,
                "account control still announces a reset after approval",
            )
            await cleanup(id1)

            id2 = "e2e-reset-" + uuid.uuid4().hex[:10]
            created.append(id2)
            status = await create_reset(tok["token"], id2)
            check("rm.passcode", status == 201, f"create second reset status={status}")
            await page.reload()
            await page.wait_for_load_state("networkidle")
            await page.get_by_text("Passcode reset requested").first.wait_for(timeout=8000)
            await page.get_by_role("button", name="Dismiss", exact=True).click()
            await page.get_by_text("Passcode reset requested").first.wait_for(
                state="detached", timeout=6000
            )
            dismissed = await get_reset(tok["token"], id2)
            check(
                "rm.passcode",
                dismissed["status"] == 404,
                f"dismiss result: {dismissed}",
            )
            try:
                await page.get_by_role("button", name="Account menu", exact=True).wait_for()
                no_badge_after_dismiss = True
            except Exception:
                no_badge_after_dismiss = False
            check(
                "rm.passcode",
                no_badge_after_dismiss,
                "account control still announces a reset after dismissal",
            )
        finally:
            for request_id in created:
                await cleanup(request_id)

        check(
            "rm.passcode",
            len(unexpected_errors(session.console_errors)) == 0,
            f"console errors: {unexpected_errors(session.console_errors)[:3]}",
        )


async def main():
    await test_login()
    await test_register_rules()
    await test_connect()
    await test_passcode_resets()
    finish()


asyncio.run(main())
