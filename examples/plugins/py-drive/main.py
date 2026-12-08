"""Wisp out-of-process plugin example.

Speaks newline-delimited JSON on stdin/stdout:
  {"id":1,"method":"init","params":{"sampleRate":48000,"params":{"drive":3}}}
  {"id":2,"method":"process","params":{"frames":256,"channels":2,"audio":"<b64>"}}
  {"id":3,"method":"reset"}

A soft one-pole lowpass plus tanh drive. Small on purpose: it is a reference,
not a product.
"""

import base64
import json
import math
import struct
import sys

state = {
    "sampleRate": 48000.0,
    "params": {"drive": 3.0, "tone": 9000.0},
    "lpL": 0.0,
    "lpR": 0.0,
}


def init(params):
    state["sampleRate"] = float(params.get("sampleRate") or 48000)
    for key, value in (params.get("params") or {}).items():
        state["params"][key] = float(value)


def process(p):
    frames = int(p["frames"])
    channels = int(p.get("channels") or 2)
    raw = base64.b64decode(p["audio"])
    count = frames * channels
    floats = [
        struct.unpack_from("<f", raw, i * 4)[0] for i in range(count)
    ]

    drive = max(state["params"].get("drive", 3.0), 0.0)
    tone = max(state["params"].get("tone", 9000.0), 100.0)
    alpha = min(1.0, 2.0 * math.pi * tone / state["sampleRate"])
    norm = 1.0 / math.tanh(1.0 + drive)

    for i in range(0, count, channels):
        state["lpL"] += alpha * (floats[i] - state["lpL"])
        floats[i] = math.tanh(state["lpL"] * (1.0 + drive)) * norm
        if channels > 1:
            state["lpR"] += alpha * (floats[i + 1] - state["lpR"])
            floats[i + 1] = math.tanh(state["lpR"] * (1.0 + drive)) * norm

    out = bytearray(count * 4)
    for i, value in enumerate(floats):
        struct.pack_into("<f", out, i * 4, value)
    return {"audio": base64.b64encode(bytes(out)).decode("ascii")}


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            req = json.loads(line)
        except json.JSONDecodeError:
            continue
        method = req.get("method")
        rid = req.get("id")
        try:
            if method == "init":
                init(req.get("params") or {})
                result = {}
            elif method == "process":
                result = process(req.get("params") or {})
            elif method == "reset":
                state["lpL"] = state["lpR"] = 0.0
                result = {}
            else:
                raise ValueError("unknown method %r" % method)
            reply = {"id": rid, "result": result}
        except Exception as exc:  # keep the host alive, report the failure
            reply = {"id": rid, "error": str(exc)}
        sys.stdout.write(json.dumps(reply) + "\n")
        sys.stdout.flush()


if __name__ == "__main__":
    main()
