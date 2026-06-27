"""Historical & Knowledge store retrieval (design §8.6).

Fetches grounded enrichment facts about the actors in an event ("Kohli averages
52 in run-chases") so the Analytical/Historical tier can add insight. Retrieved
facts become *additional grounded facts* — their numbers are added to the
filter's allowed set so the no-hallucination guard still applies.

Phase-2 v0 ranks by subject match + situational-tag overlap (works on a laptop,
no embedding model). The schema carries a pgvector column so semantic ranking
can be layered on once an embedder is configured, behind this same interface.
"""
from __future__ import annotations

import logging
from dataclasses import dataclass, field

log = logging.getLogger(__name__)


@dataclass
class Fact:
    text: str
    numbers: list[int] = field(default_factory=list)
    subject_id: str = ""
    tags: list[str] = field(default_factory=list)
    weight: float = 1.0


def rank_facts(facts: list[Fact], situation_tags: list[str], limit: int) -> list[Fact]:
    """Rank candidate facts by situational relevance × weight, keeping only the
    ones that actually relate to the current moment (>=1 tag overlap)."""
    sit = set(situation_tags)
    scored = []
    for f in facts:
        overlap = len(sit & set(f.tags))
        if overlap == 0:
            continue
        scored.append((overlap * 2 + f.weight, f))
    scored.sort(key=lambda x: x[0], reverse=True)
    return [f for _, f in scored[:limit]]


class KnowledgeStore:
    """Retrieves enrichment facts. `fetch_rows(domain, subject_ids) -> rows`
    is injectable so the ranking logic is testable without a database."""

    def __init__(self, fetch_rows):
        self._fetch = fetch_rows

    def retrieve(self, domain: str, subject_ids: list[str], situation_tags: list[str], limit: int = 2) -> list[Fact]:
        if not subject_ids:
            return []
        try:
            rows = self._fetch(domain, subject_ids)
        except Exception as e:  # noqa: BLE001  (retrieval must never break a beat)
            log.warning("knowledge retrieve failed: %s", e)
            return []
        facts = [
            Fact(text=r["fact"], numbers=list(r.get("numbers") or []),
                 subject_id=r["subject_id"], tags=list(r.get("tags") or []),
                 weight=float(r.get("weight", 1.0)))
            for r in rows
        ]
        return rank_facts(facts, situation_tags, limit)


def from_dsn(dsn: str) -> KnowledgeStore:
    """Build a Postgres-backed KnowledgeStore. Imports psycopg lazily so unit
    tests (which inject a fake fetch) don't need the driver."""
    import psycopg
    from psycopg.rows import dict_row

    def fetch_rows(domain: str, subject_ids: list[str]):
        with psycopg.connect(dsn, row_factory=dict_row) as conn:
            cur = conn.execute(
                "SELECT subject_id, fact, tags, numbers, weight "
                "FROM knowledge WHERE domain = %s AND subject_id = ANY(%s)",
                (domain, list(subject_ids)),
            )
            return cur.fetchall()

    return KnowledgeStore(fetch_rows)
