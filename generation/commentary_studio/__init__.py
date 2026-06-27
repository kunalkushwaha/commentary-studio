"""Commentary Studio generation + voice service.

Consumes GenerationRequests from cs.beats, builds a persona prompt, generates
text (LLM abstraction), guards it (style/safety/dedup), synthesizes audio (TTS
abstraction), stores the audio, and publishes rendered Beats to
cs.beats.rendered.
"""

import os as _os
import sys as _sys

# The generated protobuf modules use absolute imports rooted at the proto
# package (e.g. `from commentary.v1 import event_pb2`). Put the generated `pb`
# directory on sys.path so those imports resolve no matter the CWD.
_PB_DIR = _os.path.join(_os.path.dirname(__file__), "pb")
if _os.path.isdir(_PB_DIR) and _PB_DIR not in _sys.path:
    _sys.path.insert(0, _PB_DIR)

__version__ = "0.0.1"
