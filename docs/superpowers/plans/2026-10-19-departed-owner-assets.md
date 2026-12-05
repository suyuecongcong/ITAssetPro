# Departed owner asset alerts implementation plan

**Goal:** Highlight retained devices belonging to employees confirmed absent from WeCom, and clear the warning after return or reassignment.

**Approved design:** Conversation of 2026-10-19: preserve employee records, independently record departure, show a red pending-handover warning in asset list/detail, reuse anomaly filtering and existing handling flows, avoid treating department scope changes as departure.

**Architecture:** Persist an optional departure timestamp on users. Before processing missing members, obtain a complete, paginated enterprise member ID inventory; fail closed on errors or unsupported identities. Keep account status independent. Derive warnings from current ownership, rather than storing stale asset flags.

**Stack:** Go, GORM SQLite/Postgres, Gin templates, existing JavaScript/Tailwind.

- [x] Add behavioral tests for confirmed absence, department changes, verification failures, rejoining, retained accounts and assets; implement the timestamp and authoritative directory verification.
- [x] Add asset API tests for departure warnings, visibility, resolution and filtering across pages; reuse existing anomaly API flags with an independent departure flag.
- [x] Add list red emphasis, detail warning and links to existing assignment/return controls, plus personnel departure badges. Verify rendered templates and browser behavior.
- [x] Run all Go tests, frontend tests/lint, rebuild CSS, review diffs. Do not push or deploy without a user request.

Directory verification uses the enterprise contact-sync ID inventory endpoint; insufficient permission must report a failed verification without marking or deleting employees. ID-only inventory entries that cannot be compared with stored WeCom user IDs must fail closed.
