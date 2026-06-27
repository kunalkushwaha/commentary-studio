"""Persona profiles (design doc §6): declarative voice/tone/energy/language.

A persona resolves to a prompt style for the LLM and a voice id + emotion for
the TTS layer. Phase 0 ships a couple of presets; full customization + cloning
is P1-PERSONA / P2.
"""
from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class Persona:
    id: str
    language: str
    voice: str            # TTS voice id
    tone: str             # prose hint for the LLM
    energy_bias: float    # added to per-beat energy, clamped later


_PERSONAS = {
    "neutral-en-anchor": Persona(
        id="neutral-en-anchor",
        language="en",
        voice="af_heart",
        tone="a measured, professional broadcast anchor",
        energy_bias=0.0,
    ),
    "excited-en-hype": Persona(
        id="excited-en-hype",
        language="en",
        voice="am_adam",
        tone="a high-energy, excitable commentator who loves big moments",
        energy_bias=0.15,
    ),
    "excited-hi-anchor": Persona(
        id="excited-hi-anchor",
        language="hi",
        voice="hf_alpha",
        tone="a passionate Hindi cricket commentator",
        energy_bias=0.1,
    ),
    # A cloned/named personality: with the F5 TTS backend, `voice` is a path to
    # the reference audio to clone (governance/consent applies — see P2-6 notes).
    "legend-clone": Persona(
        id="legend-clone",
        language="en",
        voice="voices/legend_ref.wav",
        tone="a legendary, instantly-recognizable broadcast voice",
        energy_bias=0.1,
    ),
}

_DEFAULT = _PERSONAS["neutral-en-anchor"]


def get(persona_id: str) -> Persona:
    """Resolve a persona id, falling back to the neutral anchor."""
    return _PERSONAS.get(persona_id, _DEFAULT)
