# JLPT Prep — Implementation Plan

## Vision

A multi-agent JLPT preparation system (N5→N3, extensible to N2) built around:
- **MCP** servers exposing data/tools (vocab, kanji, grammar, SRS, progress store)
- **A2A** communication between domain-specialist agents, coordinated by an Orchestrator
- **Agent Skills** per domain (Vocab, Kanji, Grammar, Listening/Reading, Mock Exam)

This document covers three buildable phases: an adaptive IRT-based placement test (Phase 0), an SRS-driven daily practice loop with a progress dashboard (Phase 1), and time-to-level projection plus mock exams (Phase 2). Orchestrator/A2A/MCP wiring across domain agents comes after these are solid.

### Honest scope check

Phases 0-2 as planned cover **vocab, kanji, and grammar recognition** — roughly half of what the actual JLPT tests. **Reading comprehension, listening, and full timed mock exams** are not yet scoped in detail (see Phase 3+ below) and are necessary for a complete N5→N3 preparation tool, not just a nice-to-have. Treat this plan as a strong, well-architected on-ramp — not a claim that finishing Phase 2 alone gets someone to exam-ready N3.

---

## Agentic Architecture (current vs planned)

```
Learner
   │
   ▼
React SPA  (quiz UI, dashboard)
   │
   ▼
Orchestrator agent  ─────────────────────  coordinates via A2A
   │            │            │
   ▼            ▼            ▼
Vocab agent   Kanji agent   Grammar agent      (Phase 3+: Reading, Listening,
   │            │            │                  Mock Exam agents join here as peers)
   └────────────┼────────────┘
                ▼  MCP calls
   ┌─────────────────────────────────────┐
   │  MCP layer                          │
   │  Content MCP   SRS MCP   Progress MCP│
   └─────────────────────────────────────┘
                │
                ▼
        SQLite database
        (items, reviews, ability)
```

### What's solid today vs what's planned

- **Built (Phases 0-2)**: React SPA talking directly to a single Go backend API. There is no separate Orchestrator, no A2A calls, and no MCP servers yet — the vocab/kanji/grammar logic lives as internal functions inside one monolithic backend.
- **Planned migration**: the Orchestrator, Vocab/Kanji/Grammar agents, and MCP layer shown above are the target architecture this monolith is designed to grow into. The migration path is to extract each domain's logic into its own service, wrap it as an MCP server, and give it an Agent Skill definition — at which point the "Orchestrator" role shifts from calling a function directly to making an A2A call and merging the response.
- **Phase 3+ agents** (Reading, Listening, Mock Exam) slot in as additional peers in the domain-agent tier once they exist, with matching new MCP servers (e.g. an audio/TTS MCP for listening) added to the MCP layer.

This decomposition is deliberately deferred until Phases 0-2 are working end to end as a monolith — splitting into real agents/MCP servers before the core logic is proven just adds distributed-systems complexity with no payoff yet.

---

## Phase 0 — Placement Test MVP

### Goal
Estimate the user's ability (θ) independently for **vocab, kanji, and grammar** domains using adaptive Rasch-model (1PL) testing with Bayesian EAP estimation, and report "distance from target level" (N5–N2) per domain.

### Why this scope first
- No dependency on SRS/review loop yet — it's a self-contained estimation problem
- Validates the core data model (items, difficulty seeding, per-domain ability) that every later agent will consume
- Produces the θ values that seed the Vocab/Kanji/Grammar agents' study plans later

---

## Architecture

```
┌─────────────────┐        REST/JSON        ┌──────────────────────┐
│   React SPA      │ ◄─────────────────────► │   Go Backend API      │
│  (quiz UI, gauges)│                         │  (Rasch/EAP engine)   │
└─────────────────┘                          └──────────┬───────────┘
                                                          │
                                                   ┌──────▼───────┐
                                                   │  SQLite DB    │
                                                   │ items, resp., │
                                                   │ domain_ability│
                                                   └───────────────┘
```

- **Backend**: Go, single binary, SQLite file storage (Pi-deployable later)
- **Frontend**: React SPA (Vite), talks to backend via JSON API
- **No LLM calls in this phase** — pure data + statistical estimation

---

## Data Model

```sql
CREATE TABLE items (
    id INTEGER PRIMARY KEY,
    domain TEXT NOT NULL,          -- vocab | kanji | grammar
    content TEXT NOT NULL,         -- JSON: { question, choices[], correct_index }
    jlpt_level TEXT NOT NULL,      -- N5, N4, N3, N2
    difficulty_b REAL NOT NULL     -- seeded from jlpt_level
);

CREATE TABLE placement_sessions (
    id INTEGER PRIMARY KEY,
    started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    completed_at DATETIME
);

CREATE TABLE placement_responses (
    id INTEGER PRIMARY KEY,
    session_id INTEGER REFERENCES placement_sessions(id),
    domain TEXT NOT NULL,
    item_id INTEGER REFERENCES items(id),
    correct BOOLEAN NOT NULL,
    theta_estimate_after REAL,
    ts DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE domain_ability (
    session_id INTEGER REFERENCES placement_sessions(id),
    domain TEXT NOT NULL,          -- vocab | kanji | grammar
    theta REAL NOT NULL,
    credible_interval_low REAL,
    credible_interval_high REAL,
    items_administered INTEGER,
    last_updated DATETIME,
    PRIMARY KEY (session_id, domain)
);
```

### Difficulty seeding (informative prior, since single-user precludes joint calibration)

| JLPT Level | difficulty_b |
|---|---|
| N5 | -2.0 |
| N4 | -1.0 |
| N3 |  0.0 |
| N2 | +1.0 |

Add small random jitter (±0.2) per item at seed time so items within a level aren't all identical difficulty — gives the adaptive selector finer granularity to work with.

---

## Rasch / EAP Estimation Engine

### Model
Rasch (1PL): P(correct | θ, b) = 1 / (1 + e^(-(θ - b)))

### Estimation method: Bayesian EAP via discrete grid
- Grid: θ ∈ [-4, 4], step 0.1 (81 points)
- Prior: standard normal N(0, 1) over the grid
- After each response, update posterior: `posterior[θ] ∝ prior[θ] × P(response | θ, b_item)`
- Point estimate: weighted mean of posterior
- Credible interval: narrowest interval containing ~90% of posterior mass

### Adaptive item selection
1. Compute current θ estimate for the domain
2. Among unused items in that domain, pick the one with `difficulty_b` closest to current θ
3. (Optional refinement later: maximize Fisher information `I(θ) = P(θ)(1-P(θ))` instead of raw closeness — equivalent for Rasch since information peaks exactly at θ=b)

### Stopping rule (per domain)
Stop when **either**:
- Credible interval width < 1.0 logit, **or**
- 20 items administered (safety cap), **or**
- Item bank exhausted for that domain

### Level mapping (for UI display)
Convert final θ to a human-readable position, e.g.:
```
θ < -1.5        → "N5 range"
-1.5 ≤ θ < -0.5 → "N4 range"
-0.5 ≤ θ < 0.5  → "N3 range"
0.5 ≤ θ < 1.5   → "N2 range"
θ ≥ 1.5         → "Above N2"
```
Plus explicit "distance to N3" = `0.0 - θ` shown as a gap value.

---

## API Endpoints

```
POST /placement/start
  → creates placement_session row
  → returns first item for domain "vocab" (θ=0 prior → item near b=0... 
     actually first item per domain should start near that domain's expected 
     entry point; default to b≈-1 if no prior info, or ask user's rough guess)

POST /placement/{domain}/answer
  body: { session_id, item_id, choice_index }
  → records response, runs EAP update
  → if stopping rule not met: returns next item for this domain
  → if stopping rule met: marks domain complete, returns next domain's first item
    (or "placement complete" if all 3 domains done)

GET /placement/{session_id}/result
  → returns per-domain { theta, credible_interval, level_label, distance_to_n3 }
```

---

## Frontend (React SPA)

### Screens
1. **Landing / Start** — brief explanation, "Begin Placement Test" button
2. **Quiz screen** — question + 4 choices, immediate correct/incorrect feedback, progress bar per domain (e.g. "Vocab: item 8, est. remaining ≤12")
3. **Domain transition screen** — "Vocab complete → starting Kanji" (brief pause/confirmation)
4. **Result screen** — three gauges/bars (Vocab, Kanji, Grammar), each showing θ position on an N5–N2 axis with credible interval whiskers, plus a plain-language summary ("You're solidly N4 in vocab, borderline N3/N4 in grammar, N5 in kanji")

### State management
Simple local state machine (no need for Redux/heavy state libs):
`idle → in_progress(domain, item) → domain_complete → next_domain | all_complete`

---

## Build Order (concrete steps)

1. **Go project scaffold** — module init, SQLite driver, migration runner
2. **Item seeding script** — CSV/JSON → `items` table, with difficulty_b from level table + jitter
3. **EAP engine** (pure Go, unit-testable in isolation) — grid posterior update + credible interval calc
4. **Adaptive selector + stopping rule logic**
5. **API handlers** wiring engine + DB (start / answer / result)
6. **Seed item banks** — need real vocab/kanji/grammar question content per level (this is the biggest content-sourcing task — open JLPT datasets can seed vocab and kanji; grammar items will likely need manual authoring or LLM-assisted generation reviewed by hand)
7. **React SPA** — quiz flow screens, API integration, result gauges
8. **Manual test pass** — run through all 3 domains, sanity-check θ convergence behaves reasonably against your own known level

---

## Phase 1 — SRS Review Loop + Progress Dashboard

### Goal
Turn the placement θ into an actual daily practice habit, and give the user visibility into what they've learned so far.

### SRS review loop

Reuses the item bank from Phase 0, extended beyond placement-only items to a full practice pool per level/domain.

```sql
CREATE TABLE review_state (
    user_item_id INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id INTEGER REFERENCES items(id),
    domain TEXT NOT NULL,
    ease_factor REAL DEFAULT 2.5,
    interval_days INTEGER DEFAULT 0,
    repetitions INTEGER DEFAULT 0,
    due_date DATE NOT NULL,
    last_reviewed DATE,
    first_seen DATE DEFAULT CURRENT_DATE,
    mastered BOOLEAN DEFAULT FALSE   -- e.g. repetitions >= 5 AND interval_days >= 21
);
```

- **Seeding the queue**: after placement, each domain's item pool is filtered to items near that domain's θ (not below — no point drilling what's already known; not too far above — avoid frustration). This is the direct link between Phase 0's output and Phase 1's input.
- **Algorithm**: SM-2 (same as originally scoped for the CLI MVP) — correct/incorrect from multiple-choice maps to a grade, updates `ease_factor`/`interval_days`/`repetitions`.
- **Daily session**: `GET /review/due?domain=vocab` returns today's due items (existing + a few new items introduced gradually, e.g. 10 new/day cap so the queue doesn't explode).
- **Level progression**: once a domain's current-level item pool crosses a mastery threshold (e.g. 80% of N4 vocab marked `mastered`), the next level's items unlock into the rotation automatically.

### Progress dashboard ("what have I learned so far")

Directly addresses "show all vocab/kanji I've learned":

```
GET /progress/{domain}
  → { total_items_at_each_level, mastered_count, learning_count, due_today_count }

GET /progress/{domain}/items?status=mastered&level=N4
  → paginated list of actual items (kanji/word + reading + meaning) at that status
```

UI: a filterable/searchable table or grid (mastered / learning / not-yet-started, filterable by level), plus summary counters like "312/650 N3 kanji mastered." This is a straightforward read against `review_state` — no new algorithmic work, just good queries and a clean UI.

### Daily Session Design (15-30 min habit support)

The rest of Phase 1 assumed daily use but didn't actually time-box a session — `/review/due` returning "everything due" doesn't work for someone who wants a fixed 15-30 minute habit rather than an open-ended queue. This closes that gap.

**Time-budgeted session assembly**

```
POST /session/start
  body: { budget_minutes: 15 | 20 | 30 }
  → assembles a session that fits the budget, mixed across domains
```

- Estimate seconds-per-item (start with a flat ~10s assumption for multiple-choice; refine later from actual measured response times once `placement_responses`/`review_state` timestamps give real data)
- Fill the session up to budget: overdue items first, then due-today, then a capped number of new items (e.g. 5-10/day regardless of budget, so vocabulary/kanji introduction stays steady rather than spiking when the queue happens to be light)
- Split roughly evenly across domains with items due (e.g. 20 min → ~7 min vocab / 7 min kanji / 6 min grammar) rather than requiring three separate domain sessions back to back

**Backlog vs new-items tradeoff (explicit product decision)**

If the user misses days, due items accumulate faster than a time-boxed session can clear them. Two policies, pick one for v1:
- **Backlog-clearing**: prioritize oldest-overdue items first every session; new items get pushed out when backlog is large. Protects long-term retention of existing items at the cost of slower level progression during a backlog.
- **New-item-protected**: always reserve a fixed slice of the budget for new items regardless of backlog size; overdue items queue further. Keeps level progression steady at the cost of some existing items drifting further overdue.

Recommendation: start with backlog-clearing (simpler to reason about, and it's the safer default for retention) — revisit if it feels punishing after real usage.

**Streak / habit tracking**

```sql
CREATE TABLE daily_sessions (
    id INTEGER PRIMARY KEY,
    session_date DATE NOT NULL,
    minutes_spent REAL,
    domains_touched TEXT,        -- JSON array, e.g. ["vocab","kanji"]
    items_reviewed INTEGER,
    budget_minutes INTEGER,
    completed_at DATETIME
);

CREATE TABLE user_settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL          -- e.g. key='daily_budget_minutes', value='20'
);
```

- Powers a simple streak counter (consecutive `session_date`s with a completed session) for the dashboard
- `daily_sessions` also becomes a cleaner input to Phase 2's item-velocity ETA projection than inferring pace from raw review timestamps, since it directly captures "how much did the user actually do per day"
- `daily_budget_minutes` stored as a setting rather than hardcoded, so the 15/20/30-minute choice is changeable without a code change

---

## Phase 2 — Time-to-Level Projection + Mock Exams

### Goal
Answer "how long until I reach N3?" with a data-grounded estimate, and start validating readiness with realistic timed practice.

### Time-to-level projection

Two complementary models, both computed from data already being collected in Phase 1:

**1. Item-velocity projection (simple, robust)**
```
items_mastered_per_week = rolling average of mastered-count deltas (last 4 weeks)
items_remaining_to_level = total_items_at_level - mastered_count
eta_weeks = items_remaining_to_level / items_mastered_per_week
```
Works from week 1 of real usage, easy to explain, easy to sanity-check.

**2. θ-trajectory projection (uses existing IRT infrastructure)**
```sql
CREATE TABLE theta_history (
    domain TEXT NOT NULL,
    theta REAL NOT NULL,
    recorded_at DATE NOT NULL,
    source TEXT NOT NULL   -- 'placement' | 'recalibration_quiz' | 'inferred_from_srs'
);
```
- Periodic short recalibration quizzes (mini re-runs of the Phase 0 adaptive test, e.g. monthly) give clean θ readings over time.
- Fit a simple trend (linear regression is enough for v1) across `theta_history` points per domain, extrapolate to the date θ crosses the N3 threshold (θ=0).

**Reported as a range, not a single date** — e.g. "9-13 weeks to N3-level vocab at your current pace" — and always paired with the caveat below.

### Required caveat (surface in the UI, not just this doc)
This projects **item/ability mastery within the app**, not **JLPT pass probability**. Real exam performance also depends on timed reading speed, natural-speed listening comprehension, and test stamina — none of which a flashcard-style SRS loop fully captures. The projection should be labeled "projected mastery pace," not "pass date."

### Mock exams (first pass at closing the gap above)
- Timed, multi-domain test assembled from the item banks (vocab + kanji + grammar sections, JLPT-like time limits)
- Score reported per section, weak areas fed back into the SRS queue with priority
- This is the natural point to start scoping **reading passages** (leveled short texts + comprehension questions) even before full listening support exists, since reading is more tractable to source/author than audio content

---

## Phase 3+ — Not Yet Scoped In Detail

- **Listening domain** — hardest to source cheaply; likely needs TTS-generated audio for reading-aloud passages as an MVP substitute before investing in real listening-test-style audio
- **Reading comprehension domain** — leveled passages + comprehension questions, partially touched on on in Phase 2's mock exams but needs its own content pipeline
- Orchestrator agent + A2A wiring between Vocab/Kanji/Grammar as independent services
- MCP servers exposing item banks / progress store to other tools
- N2 content expansion
- Periodic re-calibration of item `difficulty_b` from accumulated response data (only meaningful once enough responses exist per item)
- Deployment to Raspberry Pi (mirrors URLVault pattern — single Go binary + SQLite file)

---

## Known Gaps & Refinements

Identified during planning, not yet folded into the phase build steps above. Ordered roughly by how much they'd change existing design if addressed.

### Statistical: guessing isn't modeled

Rasch (1PL) assumes P(correct) can approach 0 for a low-ability learner on a hard item, but 4-option multiple choice has a ~25% guess floor. This biases placement θ upward, most noticeably for true beginners early in the test when the posterior is still wide.

Fix: add a fixed guessing constant (c=0.25) to the likelihood calculation — effectively "3PL with a and c fixed, only b free" — not full 3PL, so it doesn't reintroduce the joint-calibration problem already ruled out for single-user data. Cheap to add to the EAP update step in Phase 0's engine.

### Content pipeline

- **De-dup pass on seeding**: source vocab lists have known cross-level duplicates (e.g. a word appearing in both N5 and N3 lists in some datasets). Add a de-dup step to the item-seeding script — same kanji/reading shouldn't get seeded at two levels.
- **Randomize distractors per attempt, don't cache them**: if the same 3 wrong options always accompany an item, the user can learn "it's the second one" instead of recalling the word. Generate distractors fresh (or from a rotating pool) at quiz time rather than storing a fixed distractor set on the item.
- **Watch item bank size vs SRS burn rate**: worth an early sanity check on whether seeded item counts per level actually sustain months of daily review before grammar (no bulk source) becomes the bottleneck.

### Access control (relevant now that it's browser/online, not local-network-only)

Since this will be reachable over the internet rather than just the home LAN, it needs real authentication — a login (even a single hardcoded user + password, or a simple token) rather than an open endpoint. This should be part of the Go backend from the start of Phase 0's API work, not bolted on later once something is already exposed.

### Ops

- **Backup**: no export/backup story yet for the SQLite file. At minimum, a scheduled `sqlite3 .backup` job; a manual export endpoint is a reasonable addition too.
- **Migrations**: pick a migration tool (e.g. `golang-migrate`) before schema changes pile up across phases, rather than hand-rolling ALTER TABLE scripts.
- **EAP engine validation**: before trusting θ estimates, simulate a synthetic "true θ" test-taker answering probabilistically per the Rasch model, run it through the adaptive engine, and confirm recovered θ converges to the true value. Catches estimation bugs a single manual test pass wouldn't.

### Licensing follow-through

Several content sources are CC-BY (requires attribution) or have unclear licensing. Once real datasets are baked in, add a simple "Sources & licenses" page in the app itself, not just a note in this planning doc.

### Explicitly out of scope (documented, not forgotten)

- **Mobile/PWA/offline support** — decided against; browser-only, online use is the target, so no service worker, push notifications, or offline queue work.
- **Kanji handwriting/stroke-order practice** — JLPT itself has no writing/production component (it's fully receptive: reading, listening, vocab/grammar recognition), so this was dropped from scope rather than treated as a gap, despite being mentioned in early brainstorming.
- **Grammar sentence-ordering questions** — real JLPT grammar sections include "arrange these fragments" items, not just multiple-choice-the-correct-particle. Current design only covers the latter; noted as a known simplification rather than a planned addition for now.

---

## Content Sourcing Notes

- **Vocab**: `elzup/jlpt-word-list` or `jamsinclair/open-anki-jlpt-decks` (GitHub, CSV/JSON, N1-N5) — check each repo's license file before use; tanos.co.uk lists (CC BY) are another option
- **Kanji**: KanjiVG (CC-BY-SA 3.0, stroke-order SVGs) + kanjiapi.dev or `davidluzgouveia/kanji-data` for JLPT-level-tagged metadata (built on KANJIDIC/EDRDG license)
- **Grammar**: no clean open dataset exists — most comprehensive coverage lives in copyrighted textbooks (Nihongo So Matome, Shin Kanzen Master). Plan: manually compile the list of grammar point *names* per level (not copyrightable) and author original example sentences, optionally LLM-assisted but human-reviewed for naturalness and appropriate difficulty. `tristcoil/hanabira.org` (MIT-licensed, self-hostable) is worth checking as a reference implementation or reuse candidate.
