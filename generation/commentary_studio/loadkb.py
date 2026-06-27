"""Bulk-load enrichment facts into the knowledge store (P2-7).

The *source* of historical stats is a product/licensing decision (a licensed
data feed, a scraped dataset, or integrator-provided). This is the ingestion
path: point it at any JSON file of facts and it upserts them, so swapping the
truth source is a data task, not a code change.

    python -m commentary_studio.loadkb facts.json
    python -m commentary_studio.loadkb facts.json --dsn postgresql://...

Each fact: {domain, subject_id, subject_name, fact, tags[], numbers[], weight}.
"""
from __future__ import annotations

import json
import sys

from .config import Config


def load_facts(dsn: str, facts: list[dict]) -> int:
    import psycopg

    n = 0
    with psycopg.connect(dsn) as conn:
        for f in facts:
            conn.execute(
                """
                INSERT INTO knowledge (domain, subject_id, subject_name, fact, tags, numbers, weight)
                VALUES (%(domain)s, %(subject_id)s, %(subject_name)s, %(fact)s,
                        %(tags)s, %(numbers)s, %(weight)s)
                """,
                {
                    "domain": f["domain"],
                    "subject_id": f["subject_id"],
                    "subject_name": f.get("subject_name", ""),
                    "fact": f["fact"],
                    "tags": f.get("tags", []),
                    "numbers": f.get("numbers", []),
                    "weight": float(f.get("weight", 1.0)),
                },
            )
            n += 1
        conn.commit()
    return n


def main(argv: list[str] | None = None) -> int:
    argv = argv if argv is not None else sys.argv[1:]
    if not argv:
        print(__doc__)
        return 2
    path = argv[0]
    dsn = Config.load().postgres_dsn
    if "--dsn" in argv:
        dsn = argv[argv.index("--dsn") + 1]

    with open(path) as fh:
        facts = json.load(fh)
    if not isinstance(facts, list):
        print("expected a JSON array of facts")
        return 1
    n = load_facts(dsn, facts)
    print(f"loaded {n} facts into the knowledge store")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
