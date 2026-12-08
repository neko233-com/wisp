# Tasks

- [x] 1.1 Add `hideWindow(cmd)` with build-tagged implementations: `proc_windows.go` sets `HideWindow` and `CREATE_NO_WINDOW`, `proc_unix.go` is a no-op.
- [x] 1.2 Call `hideWindow` from `internal/plugins/exec.go` right after `cmd.Dir` is set, so every out-of-process plugin inherits the flag.
- [x] 2.1 Add `proc_windows_test.go` asserting both flags, then run `go test ./internal/plugins/ -v` and record the result as evidence.

<!-- Edit freely. Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
