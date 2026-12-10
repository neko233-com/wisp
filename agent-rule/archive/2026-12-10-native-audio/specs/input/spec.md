# input Specification Delta

## ADDED Requirements

### Requirement: Native device stacks without cgo

The device layer MUST reach ASIO and WASAPI with `CGO_ENABLED=0` and no SDK: COM
interfaces are driven by vtable slot, ASIO drivers by their exported C entry
points.

#### Scenario: The cgo gate stays green

- **WHEN** `pwsh tools/checks.ps1` runs
- **THEN** `go list -f '{{.CgoFiles}}' ./...` is empty and build, vet, test and
  `mygo vet` all pass

#### Scenario: ASIO is refused when absent, not faked

- **WHEN** no driver is registered under `HKLM\SOFTWARE\ASIO` and the backend is
  set to `asio`
- **THEN** Start fails naming ASIO, and `auto` continues to WASAPI

### Requirement: Output stack selection

A machine MUST be able to choose the output stack, and `auto` MUST prefer the
lowest-latency stack that actually opens.

#### Scenario: Auto on a machine with no ASIO driver

- **WHEN** the backend is `auto` and the default endpoint runs at 44.1 kHz
- **THEN** the mix plays through WASAPI with the project at 48 kHz, and the
  measured queue is reported (22 ms on the reference machine, against waveOut's
  64 ms)

#### Scenario: Explicit choice that cannot open

- **WHEN** the backend is set to a stack that fails to open
- **THEN** the error names that stack; another stack is not chosen silently

### Requirement: Rate conversion at the edge

A device whose rate differs from the project's MUST NOT change the project's
rate, and MUST NOT transpose a take.

#### Scenario: Capture from a 44.1 kHz endpoint into a 48 kHz project

- **WHEN** a take is recorded from an endpoint whose mix format is 44.1 kHz
- **THEN** the take is delivered at the project rate, at the same pitch, and a
  440 Hz tone still shows about 880 zero crossings per second after conversion
