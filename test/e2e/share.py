#!/usr/bin/env python3
"""End-to-end checks for Screen Share (invitation, viewing, pointer, stop, errors)."""
import asyncio
import base64
import json
import os
import pathlib
import sys
import time
import uuid

import httpx

from lib import check, finish, logged_in

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:4110").rstrip("/")
REPORT_PATH = os.environ.get("RMF_REPORT")
REPORT_STEPS = []


def record(action, *observed):
    REPORT_STEPS.append((action, [str(item) for item in observed if item not in (None, "")]))


def write_report():
    if not REPORT_PATH:
        return
    lines = ["# Screen Share session", ""]
    for index, (action, observed) in enumerate(REPORT_STEPS, 1):
        lines.append(f"{index}. {action}")
        for item in observed:
            lines.append(f"   - {item}")
        lines.append("")
    path = pathlib.Path(REPORT_PATH)
    if path.parent and not path.parent.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(lines).rstrip() + "\n", encoding="utf-8")


async def wait_until(predicate, timeout, interval=0.05):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        value = predicate()
        if asyncio.iscoroutine(value):
            value = await value
        if value:
            return value
        await asyncio.sleep(interval)
    return None


def jwt_payload(token):
    part = token.split(".")[1]
    part += "=" * (-len(part) % 4)
    return json.loads(base64.urlsafe_b64decode(part))


async def open_tablet_page(browser):
    context = await browser.new_context(
        viewport={"width": 1280, "height": 733},
        device_scale_factor=1.0,
        ignore_https_errors=True,
    )
    page = await context.new_page()
    await page.goto(BASE + "/robots.txt")
    return context, page


async def install_tablet_peer(page):
    await page.evaluate(
        """async () => {
          const W = 400, H = 300;
          const canvas = document.createElement('canvas');
          canvas.width = W; canvas.height = H;
          const ctx = canvas.getContext('2d');
          ctx.fillStyle = '#ffffff'; ctx.fillRect(0, 0, W, H);
          ctx.fillStyle = '#c0392b'; ctx.fillRect(50, 50, 150, 100);
          ctx.fillStyle = '#2b7bb9'; ctx.fillRect(220, 120, 130, 130);

          const pc = new RTCPeerConnection();
          const dc = pc.createDataChannel('share', { ordered: true });
          dc.binaryType = 'arraybuffer';
          const state = {
            pc, dc, canvas, ctx, W, H, closed: false, opened: false,
            received: null, candidates: [], answerSet: false,
          };
          dc.onclose = () => { state.closed = true; };
          dc.onmessage = (e) => {
            try { state.received = new TextDecoder().decode(new Uint8Array(e.data).slice(0, 10)); } catch (err) {}
          };
          pc.onicecandidate = (e) => { if (e.candidate) state.candidates.push(e.candidate.toJSON()); };

          state.sendBytes = (buf) => {
            const chunk = 12000;
            for (let off = 0; off < buf.byteLength; off += chunk) {
              state.dc.send(buf.slice(off, Math.min(off + chunk, buf.byteLength)));
            }
          };
          state.sendCursor = (x, y) => {
            const b = new ArrayBuffer(5);
            const v = new DataView(b);
            v.setUint8(0, 100); v.setUint16(1, x, false); v.setUint16(3, y, false);
            state.dc.send(b);
          };
          state.sendRotation = (deg) => {
            const b = new ArrayBuffer(5);
            const v = new DataView(b);
            v.setUint8(0, 102); v.setUint32(1, (360 - deg) % 360, false);
            state.dc.send(b);
          };
          state.sendShutdown = () => {
            const b = new ArrayBuffer(1);
            new DataView(b).setUint8(0, 101);
            state.dc.send(b);
          };
          state.makeFrame = async () => {
            const img = ctx.getImageData(0, 0, W, H).data;
            const pxLen = W * H * 2;
            const raw = new ArrayBuffer(12 + pxLen);
            const rv = new DataView(raw);
            rv.setUint16(0, 0, false); rv.setUint16(2, 0, false);
            rv.setUint16(4, W, false); rv.setUint16(6, H, false);
            rv.setUint32(8, pxLen, false);
            let pos = 12;
            for (let p = 0; p < W * H; p++) {
              const r5 = img[p * 4] >> 3;
              const g6 = img[p * 4 + 1] >> 2;
              const b5 = img[p * 4 + 2] >> 3;
              rv.setUint16(pos, (r5 << 11) | (g6 << 5) | b5, true);
              pos += 2;
            }
            const cs = new CompressionStream('deflate');
            const writer = cs.writable.getWriter();
            writer.write(raw);
            writer.close();
            const compressed = await new Response(cs.readable).arrayBuffer();
            const out = new ArrayBuffer(7 + compressed.byteLength);
            const ov = new DataView(out);
            ov.setUint8(0, 0);
            ov.setUint16(1, 1, false);
            ov.setUint32(3, compressed.byteLength, false);
            new Uint8Array(out).set(new Uint8Array(compressed), 7);
            return out;
          };
          state.sendHandshake = () => {
            const b = new ArrayBuffer(7);
            const v = new DataView(b);
            v.setUint8(0, 104); v.setUint16(3, W, false); v.setUint16(5, H, false);
            state.dc.send(b);
          };

          const offer = await pc.createOffer();
          await pc.setLocalDescription(offer);
          if (pc.iceGatheringState !== 'complete') {
            await new Promise((resolve) => {
              const onState = () => {
                if (pc.iceGatheringState === 'complete') {
                  pc.removeEventListener('icegatheringstatechange', onState);
                  resolve();
                }
              };
              pc.addEventListener('icegatheringstatechange', onState);
              setTimeout(resolve, 3000);
            });
          }
          state.offerSdp = pc.localDescription.sdp;
          window.__rm = state;
        }"""
    )


async def tablet_send_offer(page, token, room_id, browser_id):
    return await page.evaluate(
        """async ({ token, roomId, browserId }) => {
          const s = window.__rm;
          const headers = { Authorization: 'Bearer ' + token, 'Content-Type': 'application/json' };
          const post = (payload) => fetch(`/screenshare/v1/rooms/${roomId}/messages/direct`, {
            method: 'POST', headers,
            body: JSON.stringify({ targetClientId: browserId, payload }),
          });
          let res = await post({ type: 'webtrc', payload: { type: 'offer', description: s.offerSdp } });
          if (!res.ok) throw new Error('offer failed ' + res.status);
          for (const c of s.candidates.slice(0, 4)) {
            res = await post({ type: 'webtrc', payload: { type: 'candidate', candidate: c.candidate, mid: c.sdpMid || '0' } });
            if (!res.ok) throw new Error('candidate failed ' + res.status);
          }
          return { offerLength: s.offerSdp.length, candidates: s.candidates.length };
        }""",
        {"token": token, "roomId": room_id, "browserId": browser_id},
    )


async def tablet_accept_answer(page, answer_sdp):
    await page.evaluate(
        """async (sdp) => {
          const s = window.__rm;
          await s.pc.setRemoteDescription({ type: 'answer', sdp });
          s.answerSet = true;
          s.dc.onopen = async () => {
            s.opened = true;
            s.sendHandshake();
            await new Promise((r) => setTimeout(r, 120));
            const frame = await s.makeFrame();
            s.sendBytes(frame);
          };
        }""",
        answer_sdp,
    )


async def main():
    user = os.environ.get("RMF_USER", "demo")
    password = os.environ.get("RMF_PASSWORD", "demo")

    ui_http = httpx.Client(base_url=BASE, timeout=15)
    login_res = ui_http.post("/ui/api/login", json={"email": user, "password": password})
    login_res.raise_for_status()
    code_res = ui_http.get("/ui/api/newcode")
    code_res.raise_for_status()
    code = code_res.json()
    device_id = "tablet-" + uuid.uuid4().hex[:10]
    dev_res = httpx.post(
        BASE + "/token/json/2/device/new",
        json={"code": code, "deviceDesc": "paper tablet", "deviceID": device_id},
        timeout=15,
    )
    dev_res.raise_for_status()
    device_token = dev_res.text.strip()
    user_res = httpx.post(
        BASE + "/token/json/2/user/new",
        headers={"Authorization": "Bearer " + device_token},
        timeout=15,
    )
    user_res.raise_for_status()
    tablet_token = user_res.text.strip()
    tablet_http = httpx.Client(
        base_url=BASE,
        headers={"Authorization": "Bearer " + tablet_token},
        timeout=15,
    )

    room_ids = []

    def create_room():
        res = tablet_http.post("/screenshare/v1/rooms")
        res.raise_for_status()
        room_id = res.json()["roomId"]
        room_ids.append(room_id)
        return room_id

    def delete_room(room_id):
        try:
            tablet_http.delete(f"/screenshare/v1/rooms/{room_id}")
        except Exception:
            pass

    def active_share(client):
        res = client.get("/ui/api/screenshare/active")
        res.raise_for_status()
        return res.json()

    try:
        async with logged_in(BASE) as session:
            page = session.page

            # 1. Waiting page and instructions
            await session.goto("/screenshare")
            heading = await page.get_by_role("heading", level=1).inner_text()
            main_text = await page.locator("main").inner_text()
            expected_steps = [
                "On your paper tablet, open the notebook, PDF, or ebook you want to present.",
                "Tap the three-dot menu, then select Share.",
                "Select Present with Screen Share.",
            ]
            steps_ok = all(step in main_text for step in expected_steps)
            waiting_ok = "Waiting for your paper tablet..." in main_text
            check("rm.screenshare", heading == "Screen Share" and steps_ok and waiting_ok,
                  f"heading={heading!r} steps_ok={steps_ok} waiting_ok={waiting_ok} text={main_text!r}")
            record(
                "Opened Screen Share from the menu while no share was active.",
                f"Page heading read: {heading!r}.",
                f"Three instructions shown: {'; '.join(repr(s) for s in expected_steps)}.",
                f"Waiting line shown: 'Waiting for your paper tablet...' ({waiting_ok}).",
            )

            # 2. Invitation appears on another view and can be declined
            await session.goto("/tags")
            room1 = create_room()
            t_room1 = time.monotonic()
            invite = page.get_by_role("dialog", name="Screen Share invitation")
            await invite.wait_for(timeout=7000)
            t_invite1 = time.monotonic() - t_room1
            invite_text = await invite.inner_text()
            accept_visible = await invite.get_by_role("button", name="Accept").is_visible()
            decline_visible = await invite.get_by_role("button", name="Decline").is_visible()
            check("share.accept", accept_visible and decline_visible and "Screen Share invitation" in invite_text,
                  f"invite text={invite_text!r} accept={accept_visible} decline={decline_visible}")
            record(
                "Created a share room from the tablet side while the Tags view was open.",
                f"Invitation appeared after {t_invite1:.2f} s on the Tags view.",
                f"Invitation text read: {invite_text!r}.",
                f"Buttons visible: Accept={accept_visible}, Decline={decline_visible}.",
            )

            await invite.get_by_role("button", name="Decline").click()
            await invite.wait_for(state="detached", timeout=3000)
            await asyncio.sleep(2.6)
            still_gone = await page.get_by_role("dialog", name="Screen Share invitation").count() == 0
            check("share.accept", still_gone, "invitation reappeared after Decline")
            record(
                "Selected Decline.",
                f"Invitation disappeared and did not return after 2.6 s ({still_gone}).",
                f"Active share still existed: {active_share(ui_http).get('active')}.",
            )
            delete_room(room1)

            # 3. Invitation can be accepted and opens the share
            await session.goto("/")
            await page.get_by_role("button", name="Account menu").click()
            token = await page.evaluate("localStorage.getItem('authToken')")
            browser_id = jwt_payload(token)["BrowserID"]
            await page.keyboard.press("Escape")

            tablet_ctx, tablet_page = await open_tablet_page(session.browser)
            await install_tablet_peer(tablet_page)

            room2 = create_room()
            t_room2 = time.monotonic()
            invite = page.get_by_role("dialog", name="Screen Share invitation")
            await invite.wait_for(timeout=7000)
            t_invite2 = time.monotonic() - t_room2

            events = {
                "offer_event": asyncio.Event(),
                "answer_sdp": None,
                "answer_event": asyncio.Event(),
            }

            def on_request(req):
                url = req.url
                if req.method == "GET" and url.endswith("/ui/api/screenshare/offer"):
                    events["offer_event"].set()
                if req.method == "POST" and "/ui/api/screenshare/room/" in url and url.endswith("/answer"):
                    try:
                        body = json.loads(req.post_data or "{}")
                        sdp = body["payload"]["payload"]["description"]
                        events["answer_sdp"] = sdp
                        events["answer_event"].set()
                    except Exception:
                        pass

            page.on("request", on_request)

            await invite.get_by_role("button", name="Accept").click()
            await page.wait_for_url("**/screenshare**", timeout=5000)
            await asyncio.wait_for(events["offer_event"].wait(), timeout=8)
            t_offer = time.monotonic()
            await asyncio.sleep(0.45)
            offer_info = await tablet_send_offer(tablet_page, tablet_token, room2, browser_id)
            t_offer_sent = time.monotonic()
            await asyncio.wait_for(events["answer_event"].wait(), timeout=12)
            t_answer = time.monotonic()
            await tablet_accept_answer(tablet_page, events["answer_sdp"])

            stop_button = page.get_by_role("button", name="Stop sharing")
            await stop_button.wait_for(timeout=12000)
            t_stream = time.monotonic()
            await page.wait_for_timeout(350)
            check("share.accept", "offer" in page.url or "/screenshare" in page.url,
                  f"url after Accept: {page.url}")
            record(
                "Created a new share room from the tablet side on My files and selected Accept.",
                f"Invitation appeared after {t_invite2:.2f} s; Accept navigated to {page.url.split(BASE)[-1]}.",
                f"Offer sent {t_offer_sent - t_offer:.2f} s after the page requested it: offer text {offer_info['offerLength']} characters, {offer_info['candidates']} ICE candidates.",
                f"Answer returned {t_answer - t_offer_sent:.2f} s after the offer was sent.",
                f"Share controls became visible {(t_stream - t_answer):.2f} s after the answer.",
            )

            # 4. Viewing: canvas content, window fill, pointer, rotation, full screen, background
            stage = page.locator("[data-screenshare-stage]")
            stage_visible = await stage.is_visible()
            stage_box = await stage.bounding_box()
            top_element = await page.evaluate(
                "(() => { const el = document.elementFromPoint(10, 10); return !!(el && el.closest('[data-screenshare-stage]')); })()"
            )
            stage_bg = await stage.evaluate("el => getComputedStyle(el).backgroundColor")
            canvas_info = await page.evaluate(
                """(() => {
                  const c = document.querySelector('canvas');
                  if (!c) return null;
                  const d = c.getContext('2d').getImageData(100, 100, 1, 1).data;
                  return { width: c.width, height: c.height, pixel: [d[0], d[1], d[2], d[3]] };
                })()"""
            )
            canvas_ok = bool(
                canvas_info
                and canvas_info["width"] == 400
                and canvas_info["height"] == 300
                and 150 <= canvas_info["pixel"][0] <= 255
                and canvas_info["pixel"][1] < 110
                and canvas_info["pixel"][2] < 110
            )
            check("share.view", stage_visible and stage_box and stage_box["width"] >= 1279 and stage_box["height"] >= 732
                  and top_element and canvas_ok,
                  f"stage={stage_box} top={top_element} canvas={canvas_info} bg={stage_bg}")
            record(
                "Accepted share opened full-window.",
                f"Share stage visible={stage_visible}, size {round(stage_box['width'])} × {round(stage_box['height'])} px, topmost at (10, 10)={top_element}, background {stage_bg}.",
                f"Canvas read back {canvas_info['width']} × {canvas_info['height']} px; pixel at (100, 100) was rgba{tuple(canvas_info['pixel'])}.",
            )

            # Pointer: pencil button + mouse + tablet cursor message
            pointer_button = page.get_by_role("button", name="Pointer")
            await pointer_button.click()
            await page.mouse.move(640, 430)
            await page.wait_for_timeout(120)
            cursor_info_mouse = await page.evaluate(
                """(() => { const c = document.getElementById('pen-cursor'); const r = c.getBoundingClientRect();
                  return { display: getComputedStyle(c).display, x: Math.round(r.left + r.width / 2), y: Math.round(r.top + r.height / 2) }; })()"""
            )
            await tablet_page.evaluate("window.__rm.sendCursor(300, 200)")
            await page.wait_for_timeout(250)
            cursor_info_pen = await page.evaluate(
                """(() => { const c = document.getElementById('pen-cursor'); const r = c.getBoundingClientRect();
                  return { display: getComputedStyle(c).display, x: Math.round(r.left + r.width / 2), y: Math.round(r.top + r.height / 2) }; })()"""
            )
            pointer_ok = (
                await pointer_button.get_attribute("aria-pressed") == "true"
                and cursor_info_mouse["display"] != "none"
                and abs(cursor_info_mouse["x"] - 640) <= 3
                and abs(cursor_info_mouse["y"] - 430) <= 3
                and cursor_info_pen["display"] != "none"
                and abs(cursor_info_pen["x"] - cursor_info_mouse["x"]) > 5
            )
            check("share.view", pointer_ok, f"mouse={cursor_info_mouse} pen={cursor_info_pen}")
            record(
                "Selected the pencil icon in the upper-left corner and moved the pointer.",
                f"Pointer button aria-pressed={await pointer_button.get_attribute('aria-pressed')}.",
                f"Red pointer appeared at {cursor_info_mouse['x']}, {cursor_info_mouse['y']} for a mouse move to 640, 430.",
                f"After the tablet sent cursor coordinates 300, 200, the pointer moved to {cursor_info_pen['x']}, {cursor_info_pen['y']}.",
            )

            # Rotation: tablet message and buttons
            rotator = page.locator("[data-screenshare-rotator]")
            await tablet_page.evaluate("window.__rm.sendRotation(90)")
            await page.wait_for_timeout(220)
            rot_after_tablet = await rotator.evaluate("el => el.style.transform")
            await page.get_by_role("button", name="Rotate left").click()
            await page.wait_for_timeout(120)
            rot_after_left = await rotator.evaluate("el => el.style.transform")
            await page.get_by_role("button", name="Rotate right").click()
            await page.wait_for_timeout(120)
            rot_after_right = await rotator.evaluate("el => el.style.transform")
            rot_ok = "rotate(90deg)" in rot_after_tablet and "rotate(0deg)" in rot_after_left and "rotate(90deg)" in rot_after_right
            check("share.view", rot_ok, f"tablet={rot_after_tablet} left={rot_after_left} right={rot_after_right}")
            record(
                "Changed orientation from the tablet and with the rotation buttons.",
                f"After a tablet rotation message the page transform was {rot_after_tablet!r}.",
                f"After Rotate left: {rot_after_left!r}; after Rotate right: {rot_after_right!r}.",
            )

            # Full screen
            full_button = page.get_by_role("button", name="Full screen")
            await full_button.click()
            try:
                await page.wait_for_function("document.fullscreenElement !== null", timeout=2500)
                entered_full = True
            except Exception:
                entered_full = False
            exit_button = page.get_by_role("button", name="Exit full screen")
            exited_full = False
            if entered_full:
                await exit_button.click()
                try:
                    await page.wait_for_function("document.fullscreenElement === null", timeout=2500)
                    exited_full = True
                except Exception:
                    exited_full = False
            check("share.view", entered_full and exited_full,
                  f"entered={entered_full} exited={exited_full}")
            record(
                "Selected Full screen, then Exit full screen.",
                f"Browser fullscreen element became active={entered_full}, then cleared={exited_full}.",
            )

            # Background palette (existing function preserved)
            await page.get_by_role("button", name="Background").click()
            palette = page.get_by_role("dialog", name="Background")
            await palette.wait_for()
            await palette.get_by_role("button", name="Black").click()
            await page.wait_for_timeout(300)
            bg_black = await stage.evaluate("el => getComputedStyle(el).backgroundColor")
            stored_black = await page.evaluate("localStorage.getItem('screenshare-backdrop')")
            await palette.get_by_role("button", name="Light gray").click()
            await page.wait_for_timeout(300)
            bg_light = await stage.evaluate("el => getComputedStyle(el).backgroundColor")
            stored_light = await page.evaluate("localStorage.getItem('screenshare-backdrop')")
            check("rm.screenshare", bg_black == "rgb(0, 0, 0)" and stored_black == "black"
                  and bg_light == "rgb(229, 229, 229)" and stored_light == "neutral",
                  f"black={bg_black}/{stored_black} light={bg_light}/{stored_light}")
            record(
                "Opened Background and chose Black, then Light gray.",
                f"Stage background changed to {bg_black} (stored value {stored_black!r}), then {bg_light} (stored value {stored_light!r}).",
            )
            await page.keyboard.press("Escape")

            # 5. Stop sharing
            t_stop = time.monotonic()
            await page.get_by_role("button", name="Stop sharing").click()
            ended_heading = page.get_by_role("heading", name="Screen Share ended")
            await ended_heading.wait_for(timeout=5000)
            t_ended = time.monotonic() - t_stop
            ended_text = await page.locator("main").inner_text()
            stage_after = await stage.is_visible()
            active_after = await wait_until(
                lambda: (lambda data: data if not data.get("active") else None)(active_share(ui_http)),
                2.0,
            ) or active_share(ui_http)
            await wait_until(
                lambda: tablet_page.evaluate("window.__rm.closed || window.__rm.dc.readyState !== 'open'"),
                2.0,
            )
            peer_closed = await tablet_page.evaluate("window.__rm.closed || window.__rm.dc.readyState !== 'open'")
            ended_ok = (
                "Screen Share ended" in ended_text
                and "You stopped sharing your screen" in ended_text
                and not stage_after
                and active_after.get("active") is False
                and peer_closed
            )
            check("share.stop", ended_ok,
                  f"text={ended_text!r} stage={stage_after} active={active_after} peerClosed={peer_closed}")
            record(
                "Selected Stop sharing.",
                f"After {t_ended:.2f} s the page showed heading 'Screen Share ended' and text: {ended_text!r}.",
                f"Share stage visible={stage_after}; tablet data channel closed={peer_closed}.",
                f"Active-share endpoint response after stop: {active_after}.",
            )

            await session.goto("/screenshare")
            reload_text = await page.locator("main").inner_text()
            reload_waiting = "Waiting for your paper tablet..." in reload_text
            check("share.stop", reload_waiting, f"after reload: {reload_text!r}")
            record(
                "Reloaded the Screen Share page.",
                f"Page showed the waiting line again: {reload_waiting}.",
            )

            await page.set_viewport_size({"width": 390, "height": 844})
            await page.wait_for_timeout(150)
            phone_metrics = await page.evaluate(
                "({ width: window.innerWidth, scrollWidth: document.documentElement.scrollWidth, height: window.innerHeight })"
            )
            phone_heading = await page.get_by_role("heading", level=1).is_visible()
            phone_ok = phone_heading and phone_metrics["scrollWidth"] <= phone_metrics["width"]
            check("rm.screenshare", phone_ok,
                  f"phone heading={phone_heading} metrics={phone_metrics}")
            record(
                "Resized the waiting view to 390 × 844.",
                f"Heading visible={phone_heading}; document width {phone_metrics['scrollWidth']} px in a {phone_metrics['width']} px viewport.",
            )
            await page.set_viewport_size({"width": 1280, "height": 733})
            await page.wait_for_timeout(100)

            # 6. Connection failure message with an invalid offer
            events["offer_event"].clear()
            room3 = create_room()
            await asyncio.wait_for(events["offer_event"].wait(), timeout=8)
            await asyncio.sleep(0.35)
            bad = tablet_http.post(
                f"/screenshare/v1/rooms/{room3}/messages/direct",
                json={
                    "targetClientId": browser_id,
                    "payload": {"type": "webtrc", "payload": {"type": "offer", "description": "not-a-valid-sdp"}},
                },
            )
            bad.raise_for_status()
            error_heading = page.get_by_role("heading", name="Screen Share couldn't connect")
            await error_heading.wait_for(timeout=8000)
            error_text = await page.locator("main").inner_text()
            try_again_visible = await page.get_by_role("button", name="Try again").is_visible()
            error_ok = (
                "Screen Share couldn't connect" in error_text
                and "Make sure your paper tablet is connected to the cloud" in error_text
                and try_again_visible
            )
            check("rm.screenshare", error_ok, f"error text={error_text!r} tryAgain={try_again_visible}")
            record(
                "Sent an invalid share offer from the tablet side.",
                f"Page showed heading 'Screen Share couldn't connect' and text: {error_text!r}.",
                f"Try again button visible={try_again_visible}.",
            )
            delete_room(room3)

            console_ok = len(session.console_errors) == 0
            check("rm.screenshare", console_ok, f"console errors: {session.console_errors[:3]}")
            record("Checked the browser console at the end of the session.", f"Console error count: {len(session.console_errors)}.")

            await tablet_ctx.close()
    finally:
        for rid in room_ids:
            delete_room(rid)
        try:
            ui_http.delete(f"/ui/api/screenshare/room/{room_ids[-1] if room_ids else 'none'}")
        except Exception:
            pass
        ui_http.close()
        tablet_http.close()


async def run():
    await main()


try:
    asyncio.run(run())
finally:
    write_report()
finish()
