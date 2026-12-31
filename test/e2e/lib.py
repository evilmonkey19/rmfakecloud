"""Shared helpers for rmfakecloud UI end-to-end tests.

Usage:
    from lib import logged_in, check, finish

    async with logged_in(base_url) as session:
        page = session.page
        ...
    finish()
"""
import atexit
import os
import sys
from contextlib import asynccontextmanager

from playwright.async_api import async_playwright

_failures = []


def _flush_exit():
    if _failures:
        sys.stdout.flush()
        sys.stderr.flush()
        os._exit(1)


atexit.register(_flush_exit)


def check(feature_id, ok, detail=""):
    """Print PASS/FAIL for a feature id; exit 1 on any FAIL when finished."""
    if ok:
        print(f"PASS {feature_id}", flush=True)
    else:
        _failures.append(feature_id)
        print(f"FAIL {feature_id} {detail}", flush=True)
    return bool(ok)


def finish():
    sys.stdout.flush()
    if _failures:
        sys.exit(1)


class Session:
    def __init__(self, page, context, browser, base_url):
        self.page = page
        self.context = context
        self.browser = browser
        self.base_url = base_url.rstrip("/")
        self.console_errors = []
        page.on(
            "console",
            lambda msg: self.console_errors.append(msg.text)
            if msg.type == "error"
            else None,
        )
        page.on("pageerror", lambda err: self.console_errors.append(str(err)))

    async def goto(self, path="/"):
        await self.page.goto(self.base_url + path)
        await self.page.wait_for_load_state("networkidle")

    async def login(self, username=None, password=None):
        username = username or os.environ.get("RMF_USER", "demo")
        password = password or os.environ.get("RMF_PASSWORD", "demo")
        await self.page.goto(self.base_url + "/login")
        await self.page.fill("input[autocomplete=username]", username)
        await self.page.fill("input[type=password]", password)
        await self.page.press("input[type=password]", "Enter")
        await self.page.wait_for_url(lambda url: "/login" not in url)
        await self.page.wait_for_load_state("networkidle")


@asynccontextmanager
async def logged_in(base_url=None, do_login=True):
    if base_url is None:
        base_url = (
            os.environ.get("BASE_URL")
            or (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:4110")
        )
    username = os.environ.get("RMF_USER", "demo")
    password = os.environ.get("RMF_PASSWORD", "demo")
    context_args = {
        "viewport": {"width": 1280, "height": 733},
        "ignore_https_errors": True,
    }
    cert = os.environ.get("RMF_CERT")
    key = os.environ.get("RMF_KEY")
    if cert and key:
        context_args["client_certificates"] = [
            {"origin": base_url.rstrip("/"), "certPath": cert, "keyPath": key}
        ]
    async with async_playwright() as pw:
        browser = await pw.chromium.launch()
        context = await browser.new_context(**context_args)
        page = await context.new_page()
        page.set_default_timeout(10000)
        session = Session(page, context, browser, base_url)
        if do_login:
            await session.login(username, password)
        try:
            yield session
        finally:
            await context.close()
            await browser.close()
