# "Convincing commentary" quality rubric (P1-EXIT-1)

How we judge whether a live run clears the v1 success bar. Proposed default —
adjust the weights/threshold once a real match is reviewed.

Score each beat 0–2 on the dimensions below; a run is **convincing** when the
mean total ≥ **7.5 / 10** with **zero** Grounding failures.

| Dimension | 0 | 1 | 2 |
|---|---|---|---|
| **Grounding** (hard gate) | states a fact not in the data | minor vagueness | every claim traceable to the event/state/retrieval |
| **Timeliness** | lands after the moment passed | slightly late | feels live (within the 2–8 s budget) |
| **Relevance** | wrong focus | acceptable | calls the right thing with the right emphasis |
| **Variety** | repeats earlier phrasing | mild repetition | fresh phrasing, no dedup hits |
| **Energy fit** | flat on a big moment / shouty on a dot | close | energy matches significance |

**Automated proxies** (already emitted, no human needed for these):
- Grounding → the hallucinated-number filter rejects ungrounded stats (0 should reach output).
- Timeliness → `cs_delivery_age_seconds` histogram inside the 2–8 s band.
- Variety → filter dedup-rejection rate stays low.
- Energy fit → beat `energy` correlates with `significance`.

**Method:** replay (or simulate-live via `feedsim`) one full match; have 2–3
reviewers score a sample of beats blind; combine with the automated proxies.
A blind A/B against a human commentary clip is the stretch goal once quality is
in range.

> Owner decides the final threshold and whether a specific marquee match is the
> acceptance fixture.
