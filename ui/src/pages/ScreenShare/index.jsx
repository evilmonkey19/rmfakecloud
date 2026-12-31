import { useState, useEffect, useRef, useCallback } from "react";
import { Link } from "react-router-dom";
import { Spinner } from "react-bootstrap";
import {
  BsArrowClockwise,
  BsArrowCounterclockwise,
  BsFullscreen,
  BsFullscreenExit,
  BsPalette,
  BsPencilFill,
  BsStopFill,
} from "react-icons/bs";
import pako from "pako";
import constants from "../../common/constants";
import styles from "./ScreenShare.module.scss";

const MSG = {
  FRAMEBUFFER: 0,
  CURSOR: 100,
  SHUTDOWN: 101,
  ROTATION: 102,
  PING: 103,
  HANDSHAKE: 104,
};

// Frame wire format: [type(1), rectCount(2 BE), deflatedSize(4 BE), zlib...]
const HEADER_SIZE = 7;
// Rect wire format (after inflate): [x(2), y(2), w(2), h(2), pixelDataLen(4), pixels...]
const RECT_HEADER_SIZE = 12;

// Reassembles framebuffer frames split across multiple data-channel messages;
// other message types pass through untouched.
class FrameAssembler {
  constructor() {
    this.reset();
  }

  reset() {
    this.buffer = null;
    this.expectedSize = 0;
    this.receivedSize = 0;
  }

  // Returns a complete message ArrayBuffer, or null while a frame is still arriving.
  process(data) {
    if (this.buffer) return this.appendChunk(data);
    if (data.byteLength < HEADER_SIZE) return data;
    const view = new DataView(data);
    if (view.getUint8(0) !== MSG.FRAMEBUFFER) return data;
    const total = HEADER_SIZE + view.getUint32(3, false);
    if (data.byteLength >= total) return data;
    this.expectedSize = total;
    this.buffer = new Uint8Array(total);
    this.buffer.set(new Uint8Array(data), 0);
    this.receivedSize = data.byteLength;
    return null;
  }

  appendChunk(data) {
    const chunk = new Uint8Array(data);
    const take = Math.min(chunk.byteLength, this.expectedSize - this.receivedSize);
    this.buffer.set(chunk.subarray(0, take), this.receivedSize);
    this.receivedSize += take;
    if (this.receivedSize < this.expectedSize) return null;
    const done = this.buffer.buffer;
    this.reset();
    return done;
  }
}

function decodeFramebuffer(data, view) {
  const rectCount = view.getUint16(1, false);
  const deflatedSize = view.getUint32(3, false);
  if (HEADER_SIZE + deflatedSize > data.byteLength) {
    throw new Error("deflated size exceeds message buffer");
  }
  const compressed = new Uint8Array(data.slice(HEADER_SIZE, HEADER_SIZE + deflatedSize));
  const raw = pako.inflate(compressed);
  if (!raw) throw new Error("inflate produced no output (truncated stream)");

  const rv = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  const rects = [];
  let pos = 0;
  for (let i = 0; i < rectCount; i++) {
    if (pos + RECT_HEADER_SIZE > raw.byteLength) break;
    const x = rv.getUint16(pos, false);
    const y = rv.getUint16(pos + 2, false);
    const w = rv.getUint16(pos + 4, false);
    const h = rv.getUint16(pos + 6, false);
    const pxDataLen = rv.getUint32(pos + 8, false);
    if (pos + RECT_HEADER_SIZE + pxDataLen > raw.byteLength) break;

    const pxView = new DataView(raw.buffer, raw.byteOffset + pos + RECT_HEADER_SIZE, pxDataLen);
    const imgData = new ImageData(w, h);
    const out = imgData.data;
    const pixels = w * h;
    for (let p = 0; p < pixels; p++) {
      const val = pxView.getUint16(p * 2, true);
      const r5 = (val >> 11) & 0x1f;
      const g6 = (val >> 5) & 0x3f;
      const b5 = val & 0x1f;
      out[p * 4] = (r5 << 3) | (r5 >> 2);
      out[p * 4 + 1] = (g6 << 2) | (g6 >> 4);
      out[p * 4 + 2] = (b5 << 3) | (b5 >> 2);
      out[p * 4 + 3] = 255;
    }
    pos += RECT_HEADER_SIZE + pxDataLen;
    rects.push({ x, y, imageData: imgData });
  }
  return { type: MSG.FRAMEBUFFER, rects };
}

function parseMessage(data) {
  if (data.byteLength < 1) throw new Error("empty message");
  const view = new DataView(data);
  const type = view.getUint8(0);
  switch (type) {
    case MSG.HANDSHAKE:
      if (data.byteLength < HEADER_SIZE) throw new Error("short handshake");
      return { type, width: view.getUint16(3, false), height: view.getUint16(5, false) };
    case MSG.FRAMEBUFFER:
      return decodeFramebuffer(data, view);
    case MSG.CURSOR:
      return { type, x: view.getUint16(1, false), y: view.getUint16(3, false) };
    case MSG.ROTATION:
      return { type, degrees: (360 - view.getUint32(1, false)) % 360 };
    case MSG.SHUTDOWN:
    case MSG.PING:
      return { type };
    default:
      throw new Error(`unknown message type: ${type}`);
  }
}

function unwrapSignal(raw) {
  let value = raw;
  if (typeof value === "string") {
    try {
      value = JSON.parse(value);
    } catch {
      return value;
    }
  }
  let guard = 0;
  while (
    guard < 4 &&
    value &&
    typeof value === "object" &&
    value.type === undefined &&
    value.payload !== undefined
  ) {
    value = value.payload;
    guard += 1;
  }
  return value;
}

function unwrapTransport(raw) {
  let value = unwrapSignal(raw);
  if (value && value.type === "webtrc" && value.payload !== undefined) {
    value = unwrapSignal(value.payload);
  }
  return value;
}

const STATUS = {
  WAITING: "waiting",
  CONNECTING: "connecting",
  STREAMING: "streaming",
  ERROR: "error",
  ENDED: "ended",
};

const BACKDROP_PRESETS = {
  neutral: "#E5E5E5",
  white: "#FFFFFF",
  "off-white": "#F9F6F1",
  gray: "#2D2D2D",
  black: "#000000",
};

const BACKDROP_LABELS = {
  neutral: "Light gray",
  white: "White",
  "off-white": "Off-white",
  gray: "Dark gray",
  black: "Black",
};

function getBackdrop() {
  const stored = localStorage.getItem("screenshare-backdrop");
  if (stored && (BACKDROP_PRESETS[stored] || /^#[0-9a-fA-F]{6}$/.test(stored))) {
    return stored;
  }
  return "neutral";
}

function setBackdropPref(val) {
  localStorage.setItem("screenshare-backdrop", val);
}

function getCustomColor() {
  return localStorage.getItem("screenshare-custom-color") || "#808080";
}

function setCustomColorPref(val) {
  localStorage.setItem("screenshare-custom-color", val);
}

function resolveBackdrop(pref) {
  return BACKDROP_PRESETS[pref] || pref;
}

function isLightColor(hex) {
  const c = hex.replace("#", "");
  const r = parseInt(c.substring(0, 2), 16);
  const g = parseInt(c.substring(2, 4), 16);
  const b = parseInt(c.substring(4, 6), 16);
  return (r * 299 + g * 587 + b * 114) / 1000 > 128;
}

function api(path, opts = {}) {
  return fetch(`${constants.ROOT_URL}/screenshare/${path}`, {
    headers: { "Content-Type": "application/json" },
    ...opts,
  });
}

export default function ScreenShare() {
  const [status, setStatus] = useState(STATUS.WAITING);
  const [errorMsg, setErrorMsg] = useState("");
  const [endedMsg, setEndedMsg] = useState("");
  const [manualRotation, setManualRotation] = useState(0);
  const [canvasSize, setCanvasSize] = useState({ width: 0, height: 0 });
  const [stageSize, setStageSize] = useState({ width: window.innerWidth, height: window.innerHeight });
  const [backdrop, setBackdrop] = useState(getBackdrop);
  const [customColor, setCustomColor] = useState(getCustomColor);
  const [pointerEnabled, setPointerEnabled] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);

  const videoRef = useRef(null);
  const stageRef = useRef(null);
  const pointerRef = useRef(null);
  const paletteRef = useRef(null);
  const pcRef = useRef(null);
  const dcRef = useRef(null);
  const roomIdRef = useRef(null);
  const sessionRef = useRef(0);
  const abortRef = useRef(null);
  const manualRotationRef = useRef(0);
  const pointerEnabledRef = useRef(false);
  const updateCursorRef = useRef(() => {});

  useEffect(() => {
    manualRotationRef.current = manualRotation;
  }, [manualRotation]);

  useEffect(() => {
    pointerEnabledRef.current = pointerEnabled;
    if (!pointerEnabled && pointerRef.current) {
      pointerRef.current.style.display = "none";
    } else if (pointerEnabled) {
      updateCursorRef.current();
    }
  }, [pointerEnabled]);

  useEffect(() => {
    updateCursorRef.current();
  }, [manualRotation, stageSize]);

  const closePeer = useCallback(() => {
    if (dcRef.current) {
      try {
        dcRef.current.close();
      } catch {
        // already closed
      }
      dcRef.current = null;
    }
    if (pcRef.current) {
      try {
        pcRef.current.close();
      } catch {
        // already closed
      }
      pcRef.current = null;
    }
  }, []);

  const dispose = useCallback(() => {
    sessionRef.current += 1;
    if (abortRef.current) {
      abortRef.current.abort();
      abortRef.current = null;
    }
    closePeer();
  }, [closePeer]);

  const exitFullscreen = useCallback(() => {
    if (document.fullscreenElement) {
      document.exitFullscreen().catch(() => {});
    }
  }, []);

  const toggleFullscreen = useCallback(async () => {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen();
      } else if (stageRef.current?.requestFullscreen) {
        await stageRef.current.requestFullscreen();
      }
    } catch {
      // Full screen was denied; the share still fills the window.
    }
  }, []);

  useEffect(() => {
    const onChange = () => setIsFullscreen(Boolean(document.fullscreenElement));
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  useEffect(() => {
    if (!paletteOpen) return undefined;
    const onPointerDown = (event) => {
      if (paletteRef.current && !paletteRef.current.contains(event.target)) {
        setPaletteOpen(false);
      }
    };
    const onKeyDown = (event) => {
      if (event.key === "Escape") {
        setPaletteOpen(false);
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [paletteOpen]);

  useEffect(() => {
    if (status !== STATUS.STREAMING) return undefined;
    const measure = () => {
      const el = stageRef.current;
      if (!el) return;
      setStageSize({ width: el.clientWidth, height: el.clientHeight });
    };
    measure();
    const observer = new ResizeObserver(measure);
    if (stageRef.current) observer.observe(stageRef.current);
    window.addEventListener("resize", measure);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [status]);

  const setupPeerConnection = useCallback(
    (iceServers, session) => {
      if (pcRef.current) pcRef.current.close();

      const config = {};
      if (iceServers?.length) {
        config.iceServers = iceServers.map((s) => ({
          urls: s.url || s.urls,
          username: s.username,
          credential: s.credential,
        }));
      }

      const pc = new RTCPeerConnection(config);
      pcRef.current = pc;

      const disposed = () => session !== sessionRef.current;

      const finishRemote = () => {
        if (disposed()) return;
        dispose();
        setEndedMsg("Your paper tablet stopped sharing. To present again, start Screen Share on your paper tablet.");
        setStatus(STATUS.ENDED);
        exitFullscreen();
      };

      pc.ondatachannel = (event) => {
        const dc = event.channel;
        dc.binaryType = "arraybuffer";
        dcRef.current = dc;

        let screenWidth = 0;
        let screenHeight = 0;
        const canvas = videoRef.current;
        let ctx = null;
        let lastPenX = 0;
        let lastPenY = 0;
        let rotation = 0;
        const assembler = new FrameAssembler();

        function placeCursorAtPen() {
          const cursor = pointerRef.current;
          const currentCanvas = videoRef.current;
          if (!cursor || !currentCanvas) return;
          if (!pointerEnabledRef.current || (lastPenX === 0 && lastPenY === 0)) {
            cursor.style.display = "none";
            return;
          }
          const rect = currentCanvas.getBoundingClientRect();
          const cw = currentCanvas.width;
          const ch = currentCanvas.height;
          if (!cw || !ch) return;
          const rot = ((manualRotationRef.current % 360) + 360) % 360;
          const isLandscape = rot === 90 || rot === 270;
          const renderedW = isLandscape ? rect.height : rect.width;
          const renderedH = isLandscape ? rect.width : rect.height;
          const scaleX = renderedW / cw;
          const scaleY = renderedH / ch;

          const cx = (lastPenX - cw / 2) * scaleX;
          const cy = (lastPenY - ch / 2) * scaleY;

          const rad = (rot * Math.PI) / 180;
          const rx = cx * Math.cos(rad) - cy * Math.sin(rad);
          const ry = cx * Math.sin(rad) + cy * Math.cos(rad);

          const screenX = rect.left + rect.width / 2 + rx;
          const screenY = rect.top + rect.height / 2 + ry;

          cursor.style.display = "block";
          cursor.style.left = `${screenX - 6}px`;
          cursor.style.top = `${screenY - 6}px`;
        }

        updateCursorRef.current = placeCursorAtPen;

        dc.onopen = () => {
          if (disposed()) return;
          const header = new TextEncoder().encode("reMarkable");
          const buf = new ArrayBuffer(header.length + 2);
          new Uint8Array(buf).set(header);
          dc.send(buf);
        };

        dc.onmessage = (e) => {
          if (disposed()) return;
          const data = e.data;
          if (!(data instanceof ArrayBuffer)) return;

          const complete = assembler.process(data);
          if (!complete) return;

          try {
            const msg = parseMessage(complete);
            switch (msg.type) {
              case MSG.HANDSHAKE: {
                screenWidth = msg.width;
                screenHeight = msg.height;
                if (canvas) {
                  canvas.width = screenWidth;
                  canvas.height = screenHeight;
                  ctx = canvas.getContext("2d", { willReadFrequently: true });
                }
                setCanvasSize({ width: screenWidth, height: screenHeight });
                setStatus(STATUS.STREAMING);
                break;
              }
              case MSG.FRAMEBUFFER: {
                if (!ctx) break;
                for (const rect of msg.rects) {
                  const { width: w, height: h } = rect.imageData;
                  if (
                    rect.x === 0 &&
                    rect.y === 0 &&
                    w >= screenWidth * 0.9 &&
                    h >= screenHeight * 0.9 &&
                    (w !== screenWidth || h !== screenHeight)
                  ) {
                    screenWidth = w;
                    screenHeight = h;
                    if (canvas) {
                      canvas.width = screenWidth;
                      canvas.height = screenHeight;
                      ctx = canvas.getContext("2d", { willReadFrequently: true });
                    }
                    setCanvasSize({ width: screenWidth, height: screenHeight });
                  }
                  ctx.putImageData(rect.imageData, rect.x, rect.y);
                }
                break;
              }
              case MSG.CURSOR: {
                if (!ctx) break;
                lastPenX = msg.x;
                lastPenY = msg.y;
                placeCursorAtPen();
                break;
              }
              case MSG.ROTATION: {
                const newRotation = msg.degrees;
                if (newRotation !== rotation) {
                  const prev = rotation;
                  rotation = newRotation;
                  setManualRotation((r) => r + (((newRotation - prev + 540) % 360) - 180));
                }
                break;
              }
              case MSG.SHUTDOWN: {
                finishRemote();
                break;
              }
              case MSG.PING:
                break;
              default:
                break;
            }
          } catch (err) {
            assembler.reset();
            console.warn("[screenshare] message error:", err);
          }
        };

        dc.onclose = () => {
          if (!disposed()) finishRemote();
        };
      };

      // Don't trickle ICE candidates. The tablet crashes on mDNS candidates.
      // The SDP answer already contains our ICE info for LAN connectivity.
      pc.onicecandidate = () => {};

      pc.onconnectionstatechange = () => {
        if (disposed()) return;
        if (pc.connectionState === "failed") {
          dispose();
          setErrorMsg("Make sure your paper tablet is connected to the cloud, then try again.");
          setStatus(STATUS.ERROR);
          exitFullscreen();
        } else if (pc.connectionState === "disconnected") {
          window.setTimeout(() => {
            if (!disposed() && pc.connectionState === "disconnected") {
              dispose();
              setErrorMsg("The connection to your paper tablet was lost. Make sure it is connected to the cloud, then try again.");
              setStatus(STATUS.ERROR);
              exitFullscreen();
            }
          }, 2000);
        }
      };

      return pc;
    },
    [dispose, exitFullscreen]
  );

  const joinRoom = useCallback(async () => {
    dispose();
    const session = sessionRef.current;
    const controller = new AbortController();
    abortRef.current = controller;
    setErrorMsg("");
    setEndedMsg("");
    setCanvasSize({ width: 0, height: 0 });
    setStatus(STATUS.CONNECTING);

    const fail = (message) => {
      if (session !== sessionRef.current) return;
      closePeer();
      if (abortRef.current === controller) abortRef.current = null;
      setErrorMsg(message);
      setStatus(STATUS.ERROR);
      exitFullscreen();
    };

    try {
      const offerRes = await api("offer", { signal: controller.signal });
      if (session !== sessionRef.current) return;
      if (!offerRes.ok) {
        if (offerRes.status === 404) {
          fail("Screen sharing has ended. Start Screen Share again from your paper tablet.");
        } else if (offerRes.status === 504) {
          fail("Your paper tablet didn't respond. Make sure your paper tablet is connected to the cloud, then try again.");
        } else {
          fail("Make sure your paper tablet is connected to the cloud, then try again.");
        }
        return;
      }

      const data = await offerRes.json();
      if (session !== sessionRef.current) return;
      roomIdRef.current = data.roomId;

      const pc = setupPeerConnection(data.iceServers, session);
      const msgs = data.messages || [];

      let offerMsg = null;
      let offerPayload = null;
      for (const m of msgs) {
        const inner = unwrapTransport(m.payload);
        if (inner && inner.type === "offer") {
          offerMsg = m;
          offerPayload = inner;
          break;
        }
      }

      if (!offerMsg || !offerPayload) {
        fail("Your paper tablet didn't send the document. Make sure your paper tablet is connected to the cloud, then try again.");
        return;
      }

      let sdp = offerPayload.description || offerPayload.sdp;
      if (sdp && typeof sdp === "object") {
        sdp = sdp.sdp;
      }
      if (!sdp) {
        fail("Your paper tablet sent an incomplete share. Start Screen Share again from your paper tablet.");
        return;
      }

      await pc.setRemoteDescription(new RTCSessionDescription({ type: "offer", sdp }));
      if (session !== sessionRef.current) return;

      for (const m of msgs) {
        const inner = unwrapTransport(m.payload);
        if (inner && inner.type === "candidate" && inner.candidate) {
          const candidate = typeof inner.candidate === "string" ? inner.candidate : inner.candidate.candidate;
          if (!candidate) continue;
          try {
            await pc.addIceCandidate(
              new RTCIceCandidate({
                candidate,
                sdpMid: inner.mid || inner.sdpMid || "0",
                sdpMLineIndex: inner.mldIndex ?? inner.sdpMLineIndex,
              })
            );
          } catch {
            // Some browsers reject duplicate or end-of-candidates entries; the SDP still connects.
          }
        }
      }

      const answer = await pc.createAnswer();
      await pc.setLocalDescription(answer);
      if (session !== sessionRef.current) return;

      // Wait for ICE gathering to complete so relay candidates are in the SDP
      if (pc.iceGatheringState !== "complete") {
        await new Promise((resolve) => {
          let settled = false;
          const finish = () => {
            if (settled) return;
            settled = true;
            pc.removeEventListener("icegatheringstatechange", check);
            resolve();
          };
          const check = () => {
            if (pc.iceGatheringState === "complete") finish();
          };
          pc.addEventListener("icegatheringstatechange", check);
          setTimeout(finish, 5000);
        });
      }
      if (session !== sessionRef.current) return;

      const answerRes = await api(`room/${data.roomId}/answer`, {
        method: "POST",
        body: JSON.stringify({
          targetClientId: offerMsg.clientId,
          payload: {
            type: "webtrc",
            payload: { type: "answer", description: pc.localDescription.sdp },
          },
        }),
      });
      if (session !== sessionRef.current) return;
      if (!answerRes.ok) {
        fail("Make sure your paper tablet is connected to the cloud, then try again.");
      }
    } catch (err) {
      if (err?.name === "AbortError") return;
      if (session !== sessionRef.current) return;
      console.warn("[screenshare] connect error:", err);
      fail("Make sure your paper tablet is connected to the cloud, then try again.");
    }
  }, [closePeer, dispose, exitFullscreen, setupPeerConnection]);

  useEffect(() => {
    if (status !== STATUS.WAITING && status !== STATUS.ENDED) return undefined;
    let cancelled = false;
    let inFlight = false;
    const check = async () => {
      if (cancelled || inFlight) return;
      inFlight = true;
      try {
        const r = await api("active");
        if (r.ok) {
          const data = await r.json();
          if (!cancelled && data?.active) {
            cancelled = true;
            setEndedMsg("");
            joinRoom();
          }
        }
      } catch {
        // Keep waiting quietly while offline or between sessions.
      } finally {
        inFlight = false;
      }
    };
    check();
    const timer = setInterval(check, 1000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [status, joinRoom]);

  useEffect(() => {
    return () => {
      dispose();
      if (document.fullscreenElement) {
        document.exitFullscreen().catch(() => {});
      }
    };
  }, [dispose]);

  const stopSharing = () => {
    const dc = dcRef.current;
    if (dc && dc.readyState === "open") {
      try {
        const buf = new ArrayBuffer(4);
        new DataView(buf).setInt32(0, 0x65, false);
        dc.send(buf);
      } catch {
        // channel already closing
      }
    }
    const roomId = roomIdRef.current;
    dispose();
    roomIdRef.current = null;
    if (roomId) {
      api(`room/${roomId}`, { method: "DELETE" }).catch(() => {});
    }
    setPaletteOpen(false);
    setPointerEnabled(false);
    setEndedMsg("You stopped sharing your screen. To present again, start Screen Share on your paper tablet.");
    setStatus(STATUS.ENDED);
    exitFullscreen();
  };

  const retry = () => {
    setErrorMsg("");
    setStatus(STATUS.WAITING);
  };

  const shareAgain = () => {
    setEndedMsg("");
    setStatus(STATUS.WAITING);
  };

  const handlePointerMove = (event) => {
    if (!pointerEnabled || status !== STATUS.STREAMING) return;
    const cursor = pointerRef.current;
    if (!cursor) return;
    cursor.style.display = "block";
    cursor.style.left = `${event.clientX - 6}px`;
    cursor.style.top = `${event.clientY - 6}px`;
  };

  const rotate = (delta) => {
    setManualRotation((r) => r + delta);
  };

  const resolvedBackdrop = resolveBackdrop(backdrop);
  const lightBackdrop = isLightColor(resolvedBackdrop);
  const rot = ((manualRotation % 360) + 360) % 360;
  const isRotated = rot % 180 !== 0;
  const cw = canvasSize.width || 1;
  const ch = canvasSize.height || 1;
  const compact = stageSize.width <= 700;
  const padX = compact ? 16 : 48;
  const padTop = compact ? 76 : 92;
  const padBottom = compact ? 24 : 44;
  const availW = Math.max(120, stageSize.width - padX * 2);
  const availH = Math.max(120, stageSize.height - padTop - padBottom);
  const naturalW = isRotated ? ch : cw;
  const naturalH = isRotated ? cw : ch;
  const scale = Math.min(availW / naturalW, availH / naturalH);
  const boxW = cw * scale;
  const boxH = ch * scale;

  const toolbarTone = lightBackdrop ? styles.toolbarLight : styles.toolbarDark;

  return (
    <>
      {status !== STATUS.STREAMING && (
        <section className={styles.page}>
          <header className={styles.header}>
            <h1 className="rm-page-title">Screen Share</h1>
            <p className={styles.lede}>
              Present a notebook, PDF, or ebook from your paper tablet on this computer.
            </p>
          </header>

          {status === STATUS.WAITING && (
            <div className={styles.card}>
              <ol className={styles.steps}>
                <li className={styles.step}>
                  On your paper tablet, open the notebook, PDF, or ebook you want to present.
                </li>
                <li className={styles.step}>
                  Tap the three-dot menu, then select Share.
                </li>
                <li className={styles.step}>
                  Select Present with Screen Share.
                </li>
              </ol>
              <div className={styles.waiting} role="status" aria-live="polite">
                <Spinner animation="border" size="sm" aria-hidden="true" />
                <span>Waiting for your paper tablet...</span>
              </div>
            </div>
          )}

          {status === STATUS.CONNECTING && (
            <div className={styles.stateCard} role="status" aria-live="polite">
              <h2 className={styles.stateTitle}>Connecting</h2>
              <p className={styles.stateText}>
                Connecting to your paper tablet. Your document will appear as soon as the connection is ready.
              </p>
              <div className={styles.waiting}>
                <Spinner animation="border" size="sm" aria-hidden="true" />
                <span>Connecting to your paper tablet...</span>
              </div>
            </div>
          )}

          {status === STATUS.ERROR && (
            <div className={styles.stateCard} role="alert">
              <h2 className={styles.stateTitle}>Screen Share couldn&apos;t connect</h2>
              <p className={styles.stateText}>{errorMsg}</p>
              <div className={styles.stateActions}>
                <button type="button" className={`${styles.button} ${styles.primaryButton}`} onClick={retry}>
                  Try again
                </button>
                <Link className={styles.button} to="/">
                  Back to My files
                </Link>
              </div>
            </div>
          )}

          {status === STATUS.ENDED && (
            <div className={styles.stateCard} role="status" aria-live="polite">
              <h2 className={styles.stateTitle}>Screen Share ended</h2>
              <p className={styles.stateText}>{endedMsg}</p>
              <div className={styles.stateActions}>
                <button type="button" className={`${styles.button} ${styles.primaryButton}`} onClick={shareAgain}>
                  Share again
                </button>
                <Link className={styles.button} to="/">
                  Back to My files
                </Link>
              </div>
            </div>
          )}
        </section>
      )}

      <div
        ref={stageRef}
        data-screenshare-stage=""
        className={styles.stage}
        style={{
          background: resolvedBackdrop,
          display: status === STATUS.STREAMING ? "block" : "none",
        }}
        onPointerMove={handlePointerMove}
      >
        <div
          className={styles.canvasArea}
          style={{ padding: `${padTop}px ${padX}px ${padBottom}px` }}
        >
          <div
            className={styles.rotator}
            data-screenshare-rotator=""
            style={{
              width: `${boxW}px`,
              height: `${boxH}px`,
              transform: `rotate(${rot}deg)`,
            }}
          >
            <canvas ref={videoRef} className={styles.canvas} aria-label="Shared page" />
          </div>
        </div>

        <div ref={pointerRef} id="pen-cursor" className={styles.penCursor} aria-hidden="true" />

        <div className={`${styles.toolbar} ${toolbarTone}`}>
          <button
            type="button"
            className={`${styles.toolButton} ${pointerEnabled ? styles.toolButtonActive : ""}`}
            aria-label="Pointer"
            aria-pressed={pointerEnabled}
            title="Pointer"
            onClick={() => setPointerEnabled((value) => !value)}
          >
            <BsPencilFill aria-hidden="true" />
          </button>
        </div>

        <div className={`${styles.toolbarRight} ${toolbarTone}`}>
          <button
            type="button"
            className={styles.toolButton}
            aria-label="Rotate left"
            title="Rotate left"
            onClick={() => rotate(-90)}
          >
            <BsArrowCounterclockwise aria-hidden="true" />
          </button>
          <button
            type="button"
            className={styles.toolButton}
            aria-label="Rotate right"
            title="Rotate right"
            onClick={() => rotate(90)}
          >
            <BsArrowClockwise aria-hidden="true" />
          </button>

          <div className={styles.paletteAnchor} ref={paletteRef}>
            <button
              type="button"
              className={styles.toolButton}
              aria-label="Background"
              aria-expanded={paletteOpen}
              aria-haspopup="true"
              title="Background"
              onClick={() => setPaletteOpen((value) => !value)}
            >
              <BsPalette aria-hidden="true" />
            </button>
            {paletteOpen && (
              <div className={styles.palette} role="dialog" aria-label="Background">
                <p className={styles.paletteTitle}>Background</p>
                <div className={styles.swatches}>
                  {Object.entries(BACKDROP_PRESETS).map(([name, color]) => (
                    <button
                      key={name}
                      type="button"
                      className={`${styles.swatch} ${backdrop === name ? styles.swatchSelected : ""}`}
                      style={{ background: color }}
                      title={BACKDROP_LABELS[name] || name}
                      aria-label={BACKDROP_LABELS[name] || name}
                      aria-pressed={backdrop === name}
                      onClick={() => {
                        setBackdrop(name);
                        setBackdropPref(name);
                      }}
                    />
                  ))}
                  <label
                    className={`${styles.customSwatch} ${
                      !BACKDROP_PRESETS[backdrop] ? styles.swatchSelected : ""
                    }`}
                    title="Custom color"
                  >
                    <input
                      type="color"
                      aria-label="Custom background color"
                      value={customColor}
                      onClick={() => {
                        setBackdrop(customColor);
                        setBackdropPref(customColor);
                      }}
                      onInput={(event) => {
                        setCustomColor(event.target.value);
                        setCustomColorPref(event.target.value);
                        setBackdrop(event.target.value);
                        setBackdropPref(event.target.value);
                      }}
                    />
                  </label>
                </div>
              </div>
            )}
          </div>

          <button
            type="button"
            className={styles.toolButton}
            aria-label={isFullscreen ? "Exit full screen" : "Full screen"}
            title={isFullscreen ? "Exit full screen" : "Full screen"}
            onClick={toggleFullscreen}
          >
            {isFullscreen ? (
              <BsFullscreenExit aria-hidden="true" />
            ) : (
              <BsFullscreen aria-hidden="true" />
            )}
            <span className={styles.buttonLabel}>{isFullscreen ? "Exit full screen" : "Full screen"}</span>
          </button>

          <button
            type="button"
            className={`${styles.toolButton} ${styles.stopButton}`}
            aria-label="Stop sharing"
            title="Stop sharing"
            onClick={stopSharing}
          >
            <BsStopFill aria-hidden="true" />
            <span className={styles.buttonLabel}>Stop sharing</span>
          </button>
        </div>
      </div>
    </>
  );
}
