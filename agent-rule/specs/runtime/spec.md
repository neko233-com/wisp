# runtime Specification

## Purpose

runtime behavior and requirements.

## Requirements

### Requirement: No foreground console windows

Every process Wisp spawns (out-of-process plugins, helpers) SHALL run without a
visible console window on Windows. A DAW that flashes `cmd.exe` windows while
loading plugins is a broken DAW.

#### Scenario: Plugin host stays hidden

- **WHEN** an out-of-process plugin is started on Windows
- **THEN** the child carries `SysProcAttr.HideWindow = true`
- **AND** `CreationFlags` includes `CREATE_NO_WINDOW` (0x08000000)

#### Scenario: Unix stays a no-op

- **WHEN** the same code path runs on Linux or macOS
- **THEN** the window-hiding helper does nothing and the process starts normally

#### Scenario: A silent failure is still reported

- **WHEN** the hidden child fails to start or exits non-zero
- **THEN** Wisp logs the plugin failure and bypasses the plugin instead of
  aborting the session
