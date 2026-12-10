# Tasks

- [x] 1.1 Call WASAPI through COM vtable slots with hand-parsed GUIDs, and build WAVEFORMATEXTENSIBLE as bytes because WAVEFORMATEX is 18 bytes packed.
- [x] 2.1 Output backend: event-driven shared-mode render, 20 ms client buffer, measured queue.
- [x] 2.2 Capture endpoint: same client with the capture service, 10 ms blocks, friendly names from the property store.
- [x] 3.1 ASIO: registry discovery, LoadLibrary plus C entry points, bufferSwitch callback, one shared session for play and record.
- [x] 3.2 Selector: auto (asio to wasapi to waveout), explicit choice that reports why, environment overrides.
- [x] 4.1 Rate conversion at the edge, both directions, project keeps its own rate.
- [x] 5.1 Surfaces: output.list and output.use, state.output, inspector OUTPUT and ENDPOINT rows, wisp input list output section.
- [x] 6.1 Tests: format offsets, resampler ratio and frequency and chunk independence, selector normalisation, ASIO negative paths, session output commands.
- [x] 7.1 Real-hardware probe under the audiohardware build tag, and pwsh tools/checks.ps1.

<!-- Edit freely. Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
