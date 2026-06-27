#!/usr/bin/env python3
"""Convert a Cricsheet match JSON into Commentary Studio's ball-by-ball JSONL.

Cricsheet (https://cricsheet.org) publishes free, open, real ball-by-ball data
for thousands of matches. This turns one match file into the cricket adapter's
input schema so the pipeline replays a REAL recorded match (the design's Phase-0
exit: "watch a recorded match replay"), not a hand-authored sample.

    python scripts/cricsheet_to_jsonl.py <match.json> [out.jsonl]

Provenance/licensing: Cricsheet data is freely available under its own terms;
the integrator owns rights to any feed they ship (design §3 non-goals).
"""
from __future__ import annotations

import json
import sys


def convert(path: str) -> list[str]:
    data = json.load(open(path))
    mid = "real-" + path.rsplit("/", 1)[-1].removesuffix(".json")
    lines: list[str] = []
    first_total: int | None = None

    for inning_no, inn in enumerate(data["innings"], start=1):
        team = inn["team"]
        score, wickets = 0, 0
        target = (first_total + 1) if (inning_no == 2 and first_total is not None) else None

        for over in inn.get("overs", []):
            for d in over["deliveries"]:
                runs = d.get("runs", {})
                score += int(runs.get("total", 0))
                if "wickets" in d:
                    wickets += len(d["wickets"])

                # "13.4" -> over 13, ball 4 (legal-delivery numbering).
                ad = str(d.get("actual_delivery") or f"{over.get('over', 0)}.0")
                over_s, _, ball_s = ad.partition(".")

                rec = {
                    "match_id": mid,
                    "inning": inning_no,
                    "over": int(over_s),
                    "ball": int(ball_s or 1),
                    "batter": d.get("batter", ""),
                    "bowler": d.get("bowler", ""),
                    "runs_batter": int(runs.get("batter", 0)),
                    "runs_extras": int(runs.get("extras", 0)),
                    "team": team,
                    "team_score": score,
                    "team_wickets": wickets,
                }
                if "wickets" in d:
                    rec["wicket"] = d["wickets"][0].get("kind", "")
                if target is not None:
                    rec["target"] = target
                lines.append(json.dumps(rec))

        if inning_no == 1:
            first_total = score

    return lines


def main() -> None:
    if len(sys.argv) < 2:
        sys.exit("usage: cricsheet_to_jsonl.py <match.json> [out.jsonl]")
    lines = convert(sys.argv[1])
    out = sys.argv[2] if len(sys.argv) > 2 else None
    text = "\n".join(lines) + "\n"
    if out:
        open(out, "w").write(text)
        print(f"wrote {len(lines)} balls -> {out}")
    else:
        sys.stdout.write(text)


if __name__ == "__main__":
    main()
