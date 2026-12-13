# History

Tick's design documents from before Ledger, as Agentic Workflows left them on its `agentic-workflows-state` branch on 13 Dec 2026, copied word for word. They hold the talk and investigation behind the decisions, with every change of mind and dead end. They're frozen: the record check refuses any change to them.

The record is what holds now. Never rely on a history file without checking the record: a point here may since have been replaced or overtaken, and the record says what stands. Each entry replayed from Workflows' event stream names in `said` and `cites` the headings here, or in `specs/built/`, it came from.

Workflows kept the work in units, one folder each. Each unit's spec, or a quick fix's summary, is in `specs/built/<unit>.md`. The rest of each unit is here:

- **`<unit>/topics/<topic>/log.md`**: a topic's discussion, or a bug's investigation. The `v1` unit holds sixteen topics; every other unit holds one, named as the unit.
- **`<unit>/discovery/session-001.md`**: the discovery session that shaped the unit, where it had one.
- **`<unit>/seeds/`**: the inbox items a unit was started from.
- **`<unit>/manifest.json`**: Workflows' state for the unit: its type, dates, phases and topics.
- **`inbox/bugs/` and `inbox/ideas/`**: what Workflows' inbox still held. Each is an open question in the record now.
- **`inbox/archived/`**: inbox items Workflows had already taken up into units.

The record was replayed from Workflows' event stream, `.ledger.jsonl` on the state branch: 798 decisions, 249 findings and 214 questions, each keeping its old id in `origin.was`. Each entry is dated the day its topic's first file entered Tick's git history, as the stream dates every event the day Workflows' migration wrote it. The knowledge records, which Workflows built from the stream, and its task store and settings stay on the state branch.
