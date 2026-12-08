{
  "version": 1,
  "id": "prj-30c1a0bdc8",
  "name": "Cinematic Drift",
  "author": "Wisp",
  "notes": "Ambient: slow pad swell, bell motif, drone and long reverb.",
  "bpm": 76,
  "timeSigNum": 4,
  "timeSigDen": 4,
  "sampleRate": 48000,
  "masterGain": 0.85,
  "masterFx": [
    {
      "id": "fx-93f64a2cc6",
      "plugin": "wisp.reverb",
      "bypass": false,
      "mix": 1,
      "params": {
        "damp": 0.3,
        "mix": 0.18,
        "predelay": 0.05
      }
    },
    {
      "id": "fx-4fd2aeb931",
      "plugin": "wisp.limiter",
      "bypass": false,
      "mix": 1,
      "params": {
        "ceiling": -0.5,
        "release": 0.2
      }
    }
  ],
  "tracks": [
    {
      "id": "trk-727937c1b0",
      "name": "Glass Pad",
      "kind": "midi",
      "color": "#9b8cff",
      "volume": 0.8,
      "pan": 0,
      "mute": false,
      "solo": false,
      "height": 84,
      "clips": [
        {
          "id": "clp-1f88db58b4",
          "name": "Pad 8 bars",
          "kind": "midi",
          "start": 0,
          "length": 32,
          "offset": 0,
          "gain": 1,
          "fadeIn": 0,
          "fadeOut": 0,
          "notes": [
            {
              "start": 0,
              "length": 7.5,
              "key": 50,
              "vel": 0.55
            },
            {
              "start": 0,
              "length": 7.5,
              "key": 57,
              "vel": 0.55
            },
            {
              "start": 0,
              "length": 7.5,
              "key": 62,
              "vel": 0.55
            },
            {
              "start": 0,
              "length": 7.5,
              "key": 66,
              "vel": 0.55
            },
            {
              "start": 4,
              "length": 7.5,
              "key": 48,
              "vel": 0.55
            },
            {
              "start": 4,
              "length": 7.5,
              "key": 55,
              "vel": 0.55
            },
            {
              "start": 4,
              "length": 7.5,
              "key": 60,
              "vel": 0.55
            },
            {
              "start": 4,
              "length": 7.5,
              "key": 64,
              "vel": 0.55
            },
            {
              "start": 8,
              "length": 7.5,
              "key": 46,
              "vel": 0.55
            },
            {
              "start": 8,
              "length": 7.5,
              "key": 53,
              "vel": 0.55
            },
            {
              "start": 8,
              "length": 7.5,
              "key": 58,
              "vel": 0.55
            },
            {
              "start": 8,
              "length": 7.5,
              "key": 62,
              "vel": 0.55
            },
            {
              "start": 12,
              "length": 7.5,
              "key": 45,
              "vel": 0.55
            },
            {
              "start": 12,
              "length": 7.5,
              "key": 52,
              "vel": 0.55
            },
            {
              "start": 12,
              "length": 7.5,
              "key": 57,
              "vel": 0.55
            },
            {
              "start": 12,
              "length": 7.5,
              "key": 61,
              "vel": 0.55
            },
            {
              "start": 16,
              "length": 7.5,
              "key": 50,
              "vel": 0.55
            },
            {
              "start": 16,
              "length": 7.5,
              "key": 57,
              "vel": 0.55
            },
            {
              "start": 16,
              "length": 7.5,
              "key": 62,
              "vel": 0.55
            },
            {
              "start": 16,
              "length": 7.5,
              "key": 66,
              "vel": 0.55
            },
            {
              "start": 20,
              "length": 7.5,
              "key": 48,
              "vel": 0.55
            },
            {
              "start": 20,
              "length": 7.5,
              "key": 55,
              "vel": 0.55
            },
            {
              "start": 20,
              "length": 7.5,
              "key": 60,
              "vel": 0.55
            },
            {
              "start": 20,
              "length": 7.5,
              "key": 64,
              "vel": 0.55
            },
            {
              "start": 24,
              "length": 7.5,
              "key": 46,
              "vel": 0.55
            },
            {
              "start": 24,
              "length": 7.5,
              "key": 53,
              "vel": 0.55
            },
            {
              "start": 24,
              "length": 7.5,
              "key": 58,
              "vel": 0.55
            },
            {
              "start": 24,
              "length": 7.5,
              "key": 62,
              "vel": 0.55
            },
            {
              "start": 28,
              "length": 7.5,
              "key": 45,
              "vel": 0.55
            },
            {
              "start": 28,
              "length": 7.5,
              "key": 52,
              "vel": 0.55
            },
            {
              "start": 28,
              "length": 7.5,
              "key": 57,
              "vel": 0.55
            },
            {
              "start": 28,
              "length": 7.5,
              "key": 61,
              "vel": 0.55
            }
          ]
        }
      ],
      "fx": [
        {
          "id": "fx-bec1c10d18",
          "plugin": "wisp.analog",
          "bypass": false,
          "mix": 1,
          "params": {
            "depth": 0.005,
            "mix": 0.45,
            "rate": 0.12
          }
        },
        {
          "id": "fx-dea1ceb687",
          "plugin": "wisp.reverb",
          "bypass": false,
          "mix": 1,
          "params": {
            "damp": 0.25,
            "mix": 0.55,
            "predelay": 0.08
          }
        }
      ],
      "instrument": {
        "plugin": "wisp.synth",
        "params": {
          "attack": 1.8,
          "cutoff": 1800,
          "decay": 1.2,
          "detune": 0.7,
          "envamt": 0.15,
          "gain": 0.5,
          "mix": 0.75,
          "octave": -1,
          "release": 3.5,
          "reso": 0.4,
          "sub": 0.15,
          "sustain": 0.8,
          "wave": 3
        }
      },
      "automation": {
        "volume": {
          "param": "volume",
          "points": [
            {
              "beat": 0,
              "value": 0.3,
              "curve": 0.4
            },
            {
              "beat": 16,
              "value": 0.75
            },
            {
              "beat": 30,
              "value": 0.85
            },
            {
              "beat": 32,
              "value": 0.4
            }
          ]
        }
      }
    },
    {
      "id": "trk-06f9c1485c",
      "name": "Bell Motif",
      "kind": "midi",
      "color": "#7ee7ff",
      "volume": 0.8,
      "pan": 0,
      "mute": false,
      "solo": false,
      "height": 84,
      "clips": [
        {
          "id": "clp-49592d9bc9",
          "name": "Bells 8 bars",
          "kind": "midi",
          "start": 0,
          "length": 32,
          "offset": 0,
          "gain": 1,
          "fadeIn": 0,
          "fadeOut": 0,
          "notes": [
            {
              "start": 0.5,
              "length": 1.2,
              "key": 78,
              "vel": 0.62
            },
            {
              "start": 1.5,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 3,
              "length": 1.2,
              "key": 81,
              "vel": 0.62
            },
            {
              "start": 5,
              "length": 1.2,
              "key": 76,
              "vel": 0.62
            },
            {
              "start": 6,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 8.5,
              "length": 1.2,
              "key": 71,
              "vel": 0.62
            },
            {
              "start": 10,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 12,
              "length": 1.2,
              "key": 78,
              "vel": 0.62
            },
            {
              "start": 14,
              "length": 1.2,
              "key": 81,
              "vel": 0.62
            },
            {
              "start": 16.5,
              "length": 1.2,
              "key": 78,
              "vel": 0.62
            },
            {
              "start": 17.5,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 19,
              "length": 1.2,
              "key": 81,
              "vel": 0.62
            },
            {
              "start": 21,
              "length": 1.2,
              "key": 76,
              "vel": 0.62
            },
            {
              "start": 22,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 24.5,
              "length": 1.2,
              "key": 71,
              "vel": 0.62
            },
            {
              "start": 26,
              "length": 1.2,
              "key": 74,
              "vel": 0.62
            },
            {
              "start": 28,
              "length": 1.2,
              "key": 78,
              "vel": 0.62
            },
            {
              "start": 30,
              "length": 1.2,
              "key": 81,
              "vel": 0.62
            }
          ]
        }
      ],
      "fx": [
        {
          "id": "fx-3d7273af94",
          "plugin": "wisp.reverb",
          "bypass": false,
          "mix": 1,
          "params": {
            "damp": 0.3,
            "mix": 0.6,
            "predelay": 0.12
          }
        },
        {
          "id": "fx-b2a164c41b",
          "plugin": "wisp.delay",
          "bypass": false,
          "mix": 1,
          "params": {
            "feedback": 0.4,
            "mix": 0.25,
            "time": 0.62,
            "tone": 7000
          }
        }
      ],
      "instrument": {
        "plugin": "wisp.synth",
        "params": {
          "attack": 0.004,
          "cutoff": 9000,
          "decay": 1.6,
          "detune": 0.05,
          "envamt": 0.1,
          "gain": 0.35,
          "mix": 0.2,
          "octave": 0,
          "release": 2.2,
          "reso": 0.3,
          "sub": 0,
          "sustain": 0,
          "wave": 2
        }
      }
    },
    {
      "id": "trk-c98767b427",
      "name": "Sub Drone",
      "kind": "midi",
      "color": "#3ad1a3",
      "volume": 0.8,
      "pan": 0,
      "mute": false,
      "solo": false,
      "height": 84,
      "clips": [
        {
          "id": "clp-58c4e4ff46",
          "name": "Drone 8 bars",
          "kind": "midi",
          "start": 0,
          "length": 32,
          "offset": 0,
          "gain": 1,
          "fadeIn": 0,
          "fadeOut": 0,
          "notes": [
            {
              "start": 0,
              "length": 30,
              "key": 38,
              "vel": 0.7
            },
            {
              "start": 16,
              "length": 14,
              "key": 36,
              "vel": 0.6
            }
          ]
        }
      ],
      "fx": [
        {
          "id": "fx-838068a221",
          "plugin": "wisp.comp",
          "bypass": false,
          "mix": 1,
          "params": {
            "attack": 0.03,
            "makeup": 3,
            "ratio": 3,
            "release": 0.3,
            "threshold": -24
          }
        }
      ],
      "instrument": {
        "plugin": "wisp.synth",
        "params": {
          "attack": 2.5,
          "cutoff": 220,
          "decay": 2,
          "detune": 0.01,
          "envamt": 0.05,
          "gain": 0.55,
          "mix": 0.1,
          "octave": -2,
          "release": 4,
          "reso": 0.3,
          "sub": 0.9,
          "sustain": 0.9,
          "wave": 2
        }
      }
    }
  ],
  "loop": {
    "enabled": true,
    "start": 0,
    "end": 32
  },
  "created": "2026-12-08T11:44:50.7959301+08:00",
  "modified": "2026-12-08T11:44:50.7959301+08:00"
}