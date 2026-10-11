Status: ready-for-agent
Phase: 3 — UI

DaisyUI toast notifications for download completion, failure, and cancellation. Triggered via HTMX response headers (`HX-Trigger`) — no polling needed.

## Acceptance criteria

- [ ] Toast container div in `layout.html`, positioned fixed bottom-right
- [ ] Server sets `HX-Trigger: {"showToast": {"message": "...", "type": "success|error"}}` on relevant responses
- [ ] HTMX event listener renders a DaisyUI alert into the toast container
- [ ] Toast auto-dismisses after 4s
- [ ] Success toast on download completion
- [ ] Error toast on download failure (with short error summary)
- [ ] Info toast on cancellation

## Comments

The container exists: `layout.html:28` has
`<div id="toast-container" class="toast toast-end toast-bottom z-50">`.
Nothing else is wired. No handler sets `HX-Trigger` and there is no event
listener, so the first criterion is met and the rest are not.
