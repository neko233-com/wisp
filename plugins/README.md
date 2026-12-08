# Wisp plugins

Drop a folder here and restart Wisp. A folder is a plugin when it holds a
`plugin.json`; anything else is ignored.

```
plugins/
  lofi-dust/
    plugin.json
    lofi-dust.exe      # or .dll / .so, named by "entry"
  my-python-fx/
    plugin.json         # "exec": ["python", "main.py"]
    main.py
```

Wisp scans this folder on start and re-scans when the Plugins panel asks it to.
Broken plugins show up in the log and in the status bar; they never take the
host down.

- Shared-library plugins export the C ABI in `docs/PLUGIN.md`.
- Out-of-process plugins speak JSON lines on stdin/stdout and can be written in
  any language.
- The seven built-in effects (`wisp.eq`, `wisp.comp`, `wisp.tape`,
  `wisp.reverb`, `wisp.delay`, `wisp.limiter`, `wisp.analog`) are ordinary
  plugins internally, so a folder plugin is exactly as powerful.

Set `WISP_PLUGIN_DIR=/path/to/folder` to load a different folder while
developing.
