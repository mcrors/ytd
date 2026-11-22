1. Should we check that the binary is present on startup rather than waiting to get the first download request
2. Should format options in the html be fed from the enum? If format options change we have to remember to update them in two places
3. Question rather than tech debt. When Enqueue, we don't check that a new name has been passed:
    * Is new name mandatory in the form?
    * if not, should we gaurd against an empty newName value
4. ~~Add server options. For example we pass in dev as a bool, but instead we should pass in options that
   are built from the config~~ — DONE. `web.Options` carries BaseDir, Dev and YtDlpBin;
   `cmd/ytd/main.go` builds it from `config.Config`, so the web package has no
   dependency on the config package. `RegisterRoutes(mux, queue, db, opts)`.
5. remove dev and add an option like "shouldPerLoadTmpls", as it's more descriptive for the parts of the code where
   dev is used — STILL OPEN. `Options.Dev` is now the single place it enters the web
   package, so the rename is a one-field change. It gates two things: reloading
   templates and reloading static files, both via the `assetFS` field.
6. We probably don't need two structs in config. One for Config and one for YamlConfig. Can move both
   into config


7. E2E runs against the `dev` image, not the distroless `runtime` image. Nothing
   currently exercises the hand-copied shared libs, the `nonroot` user, or
   `read_only: true`, which is the failure class most likely to appear only in
   the cluster. Deliberate for now: testing the dev image keeps the bug-first
   loop fast and reproduces what manual testing shows. Worth a second compose
   target before the first k3s deploy (see issue 23).
8. Distroless has no shell, so `docker-compose.yaml` sets `healthcheck.disable`.
   Any orchestrator-level readiness gate on the prod image needs either a
   `ytd healthcheck` subcommand on the Go binary or a polling client. k3s probes
   use HTTP, so this only bites compose.

9. `make unit-test` and `make integration-test` differ only by `-short`, and
   exactly one test is gated by `testing.Short()`
   (`TestGetChannel_Integration`). So `integration-test` runs all 30 tests to
   reach one, and the default `go test ./...` hits the network. Issue 29
   removes the gate and the target. Until then the two targets are
   misleading: neither name describes what it runs.
10. The 1080p preset is not covered end to end anywhere.
    `best[height<=1080]` needs yt-dlp to report a video height, which the
    generic extractor does not do for the e2e fixture, so only a real video
    can exercise it. `TestFormatArgs` covers the flag string. Tracked in
    issue 29.

11. Nothing covers progress end to end. The e2e suite only waits for terminal
    states; `grep progress e2e/*.go` returns nothing. `ParseProgress` is
    covered by unit tests against canned strings, so a change in yt-dlp's
    output format would pass every test and still leave the UI showing a bar
    stuck at 0%. This is the exact gap that let issue 27 (the `\r` vs `\n`
    bug) ship green. An assertion that progress goes above 0 and below 100
    mid-download would close it; the fixture server can already throttle the
    transfer, which is what makes such an assertion possible.

