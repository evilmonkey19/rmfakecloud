# Show changes from the tablet without reloading

**Goal.** When a tablet, another browser or the desktop app finishes a sync, the open web UI shows the change by itself in about two seconds, and the user loses neither place, selection nor typed text.

**Out of scope.** Messages for an expired session or a lost connection, phone layout (both later pieces), and sending anything new to tablets. New dependencies. It starts from `viewer-ink`, which gives changed pages a new address.

## Interface

`GET /ui/api/events`, behind the same login as the other routes: a `text/event-stream` with

- `event: sync`, `data: {}` when something of this user changed;
- a comment line (`: ping`) every 25 seconds.

`(*hub.Hub).Subscribe(uid string) (<-chan struct{}, func())` gives the events of one user and a function to stop.

In the browser one connection per tab, open only while logged in. It fires the window event `rm-sync`.

## Acceptance criteria

1. After a sync by a device of the user, every open stream of that user gets `sync` in less than a second. This covers the old sync, sync 1.5 and a change made from another browser.
2. A stream never gets events of another user. The event says nothing about what changed.
3. Without a valid session the answer is 401 and no stream is opened.
4. A slow or stuck browser delays neither the server nor others: several pending events become one.
5. Closing the tab frees the stream on the server. Stopping the server with open streams takes no longer than without them.
6. A stream closes by itself when the session's token expires, and after one hour at the latest. The browser then connects again and the login is checked again.
7. Library, folders, tags, trash, search and filters show the change. Selection, scroll, sort, view and open dialogs stay as they were; an item that no longer exists leaves the selection.
8. The open document shows changed, new and removed pages, on the same page and zoom. If the current page was removed, the nearest one is shown. If the document was removed, the viewer says so and offers the way back to the library.
9. Text being typed is never lost or overwritten, nor does the cursor move. If the same page changed elsewhere, the existing conflict message appears when saving.
10. After a lost connection, the browser connects again by itself and refreshes once, also if it missed events.
11. Ten events in one second cause at most two refreshes. With no events there are no periodic requests.

## Files

- Change: `internal/app/hub/hub.go`, `internal/ui/routes.go`, `ui/src/App.jsx`, `ui/src/library/store.jsx`, `ui/src/pages/{Tags,Trash,Search}/index.jsx`, `ui/src/pages/Viewer/index.jsx`. New: `internal/ui/events.go`, `ui/src/common/liveSync.js`.
- Read: `internal/app/{app,handlers}.go`, `internal/ui/{middleware,backend10,backend15}.go`, `ui/src/pages/Viewer/TextEditor.jsx`.

## Commands that must be green

The same as in `viewer-ink`. The lead also runs every test in `test/e2e` after steps 4 to 6.

## Steps

One commit each. After every step the commands are green.

| # | Step | Criteria | Test |
|---|---|---|---|
| 1 | `Hub.Subscribe` | 1, 2, 4 | `internal/app/hub/subscribe_test.go`, `subscribe_hidden_test.go` |
| 2 | Route, login, ping | 1, 2, 3 | `internal/ui/events_test.go`, `events_hidden_test.go` |
| 3 | End of the stream: tab closed, server stop, token, one hour | 5, 6 | `internal/ui/events_end_test.go`, `events_end_hidden_test.go`, `internal/app/stop_test.go`, `stop_hidden_test.go` |
| 4 | Connection in the browser, and the library | 7, 10, 11 | `test/e2e/live.py`, `live_hidden.py`, `live_dialogs.py` |
| 5 | Tags, trash and search | 7 | `test/e2e/live_pages.py`, `live_pages_hidden.py` |
| 6 | The open document | 8, 9 | `test/e2e/live_viewer.py`, `live_viewer_hidden.py`, `live_overview_hidden.py`, `live_keep.py`, `live_keep_hidden.py`, `live_first.py`, `live_back_hidden.py` |

## Push

Remote `evilmonkey19/rmfakecloud` (public), branch `code-loop/live-sync`. Nothing else is pushed, merged or deployed.
