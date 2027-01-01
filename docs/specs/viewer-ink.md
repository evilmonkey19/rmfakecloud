# Show pages complete and up to date

**Goal.** The web UI shows a notebook page with all its ink, also what was written beyond the edge of the page, and shows the new version as soon as the page has changed. Today strokes outside 1404x1872 are cut off, and the browser may keep an old page image for a year, because its address never changes and it is served as `immutable`.

**Out of scope.** PDF and EPUB pages: their ink must keep matching the printed page, so they look as today. Live refresh without reloading (piece `live-sync`). Editing ink. New dependencies.

## Interface

The *frame* of a notebook page is the rectangle the UI draws. It is 1404x1872 from the top left corner, and grows in whole pixels on any side to contain all visible ink, highlights and text, stroke width included.

- `rmrender.Graphics` gets `X, Y int`: the top left corner of the frame, 0 or less. `Width` and `Height` are the size of the frame. Coordinates of strokes, text and rectangles do not change.
- SVG: `width="W" height="H" viewBox="X Y W H"`.
- `svgUrl` and `thumbnailUrl` in the page list, and `inkUrl`, get `?v=<version>` (`&v=` after another parameter). The version changes when the page's ink file or the renderer changes.

## Acceptance criteria

1. After the ink of a page changes, its `svgUrl` and `thumbnailUrl` are different; while it does not change, they stay the same. Other pages keep theirs.
2. A page address without `v`, or with an old one, answers the current page and is not cached as immutable. With the current `v` it is, for page images (SVG). The JSON thumbnail answer of a PDF or EPUB page also depends on other files, so it is never immutable. The page list must not answer 304 after only the ink changed.
3. A stroke beyond the left, right, top or bottom edge is completely inside the frame, in v3, v5 and v6 files.
4. A page with everything inside 1404x1872 gives the same SVG, byte for byte, and the same PNG as before.
5. With `Options.Transparent` (ink over a PDF or EPUB) the output is the same as before.
6. The frame grows at most 1404 px to the left and to the right, and 1872 px upwards, so a damaged file cannot ask for a huge image. Invalid numbers (NaN, infinite) do not make it grow. Downwards it works as today.
7. PNG export has the size of the frame times `Scale` and contains all the ink.
8. PDF export of a notebook: a page whose frame grew is larger in the same proportion, with the ink at its usual scale; the others keep 445 pt width. Annotated PDFs export as before.
9. In the viewer, text typed on a page whose frame grew stays exactly where the page image shows it, and a click lands on the right letter.
10. Thumbnails, the page overview and the quick browser show the whole frame, not stretched.

## Files

- Change: `internal/rmrender/{render,graphics}.go`, `internal/docexport/pdf.go`, `internal/ui/pages.go`, `ui/src/pages/Viewer/{index,TextEditor}.jsx`; styles only if criterion 10 needs them.
- Read: `internal/rmrender/text.go`, `ui/src/components/PageView.jsx`, `ui/src/pages/Library/Thumbnail.jsx`.

## Commands that must be green

    mkdir -p ui/dist && touch ui/dist/x
    test -z "$(git diff --name-only --diff-filter=d origin/beta -- '*.go' | xargs -r gofmt -l)"
    go vet ./internal/... ./cmd/... > /tmp/vet.log 2>&1 || tail -30 /tmp/vet.log
    go test -race ./internal/... > /tmp/test.log 2>&1 || tail -30 /tmp/test.log
    cd ui && pnpm build > /tmp/ui.log 2>&1 || tail -30 /tmp/ui.log

The lead also runs every test in `test/e2e` after steps 1, 4 and 5.

## Steps

One commit each. After every step the commands above are green.

| # | Step | Criteria | Test |
|---|---|---|---|
| 1 | Page addresses with a version, and the cache header that goes with it | 1, 2 | `internal/ui/pages_version_test.go`, hidden |
| 2 | Frame in `Graphics` and in the SVG | 3, 4, 5, 6 | `internal/rmrender/frame_test.go`, hidden |
| 3 | PNG with the frame | 4, 7 | `internal/rmrender/frame_png_test.go`, hidden |
| 4 | PDF with the frame | 8 | `internal/docexport/frame_test.go`, hidden |
| 5 | Viewer, text editor and thumbnails with the frame | 9, 10 | `test/e2e/frame.py`, hidden |

## Push

Remote `evilmonkey19/rmfakecloud` (public), branch `code-loop/viewer-ink`. Test pages are synthetic, never the user's. Nothing else is pushed, merged or deployed.
