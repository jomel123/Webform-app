# Key Trade-offs

Three architectural decisions where reasonable alternatives exist, what we rejected, and why.

---

## 1. JSONB in PostgreSQL vs. dedicated document store (MongoDB)

### Decision
Store form definitions and submission payloads as **JSONB columns in PostgreSQL**.

### Alternatives considered

**MongoDB (or DynamoDB)**
- Natural document model for arbitrary schemas.
- Horizontal scaling is built-in.
- No migration pain for schema changes.

**EAV relational model**
- Fully normalized; every field value is a row.
- Easy to add SQL constraints per column.

### Why JSONB won

1. **Multi-tenancy joins are first-class.** Every submission must be tied to `account_id`, `form_id`, and `form_version_id`. PostgreSQL handles these relational constraints and foreign keys natively; document stores require application-level consistency or duplicate embedding.

2. **Queryable without a second system.** Customers need paginated, filterable submission lists (`data->>'email' = 'x'`). PostgreSQL GIN indexes on JSONB support this today. MongoDB can do it too, but then we lose ACID cross-table transactions for publish (version insert + pointer update in one tx).

3. **Operational simplicity.** One primary datastore means one backup strategy, one replication story, one team skill set. At our scale target (millions of submissions, not billions), PostgreSQL with partitioning and read replicas is well-proven.

4. **Version immutability maps cleanly.** `form_versions.definition` is a frozen JSONB snapshot. Submissions reference `form_version_id`. This is a simple, auditable model.

### What we gave up

- Truly schemaless ad-hoc analytics across arbitrary field types at petabyte scale (would need a warehouse like BigQuery fed by CDC).
- Automatic shard management (we must plan partitioning ourselves).

### When we'd reconsider

If submission volume per tenant exceeds ~100M rows and JSONB GIN queries degrade despite partitioning, we'd add a CDC pipeline to a columnar warehouse for analytics while keeping PostgreSQL as the system of record.

---

## 2. Synchronous PostgreSQL write vs. Kafka-buffered async ingestion

### Decision (production design)
**Kafka queue** between API and database; API returns 201 after Kafka `acks=all`.

**Working slice**
Synchronous PostgreSQL insert for simplicity and correctness proof.

### Alternatives considered

**Sync write only (no queue)**
- Simplest architecture.
- Strong consistency: if API returns 201, data is in PG.
- Fails under extreme burst: DB becomes the bottleneck; connection pool exhaustion causes timeouts and client retries (amplifying load).

**Write-ahead to local disk / WAL log on API node**
- Fast ack without external queue.
- Fragile: disk loss on API node loses submissions; doesn't scale horizontally.

**SQS instead of Kafka**
- Fully managed, simpler ops.
- Lower throughput ceiling; ordering per form is harder.

### Why Kafka won (for production)

1. **Decouples accept rate from persist rate.** During a spike, API pods stay responsive; consumers drain at DB capacity. No submission is lost as long as Kafka retains messages.

2. **Natural retry semantics.** Consumer crash mid-write → message reprocessed. Combined with idempotency keys, this is safe.

3. **Fan-out.** Same submission event can trigger webhooks, email notifications, spam scoring, and warehouse sync without blocking the hot path.

### What we gave up

- Immediate read-your-writes consistency (submission may appear in admin UI milliseconds later). Acceptable for this domain.
- Operational complexity of running Kafka (mitigated by managed MSK / Confluent Cloud).

### Why the slice is synchronous

The assignment requires a working proof, not full infra. Sync PG writes demonstrate validation, versioning, and durability semantics correctly. The architecture doc shows exactly where Kafka slots in.

---

## 3. Immutable form versions vs. in-place schema mutation

### Decision
**Publish creates a new immutable `form_versions` row.** Submissions always reference `form_version_id`.

### Alternatives considered

**Single schema per form, updated in place**
- Simpler data model (no versions table).
- Editing a form immediately affects how old submissions are interpreted.

**Event-sourced field changelog**
- Full audit trail of every field change.
- Complex to query "what was the schema at time T?"

**Copy-on-write per submission**
- Store the full schema snapshot on each submission row.
- Massive storage duplication; schema drift hard to track.

### Why immutable versions won

1. **Correctness is non-negotiable.** If a customer changes "Plan" options from `[free, pro]` to `[starter, enterprise]`, old submissions with `plan=free` must remain valid and meaningful. In-place mutation silently corrupts historical interpretation.

2. **Cheap to implement.** A publish is one INSERT + one UPDATE. Version count per form is small (dozens, not millions).

3. **Enables safe draft editing.** Draft changes never touch the live version. Customers can iterate freely.

4. **Server-side validation is unambiguous.** On submit, load exactly one `form_version.definition` and validate against it. No "which schema applies?" logic.

### What we gave up

- Storage for version rows (negligible compared to submissions).
- Slightly more complex admin UX (show which version submissions belong to).

### When we'd reconsider

Never for submissions integrity. We might add a **materialized "current schema" cache** for read performance, but the version ID on each submission remains the source of truth.
