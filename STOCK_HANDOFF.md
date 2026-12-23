# Stock module handoff

## Current state

- **Phase 1 — stock mutations and inventory integrity: complete (Red → Green → Refactor).**
- **Phase 2 — stock movement history: Red and Green complete.** Refactor review recommended no further changes; no refactor performed.
- **Next: Phase 3 — current stock balances: planning only.** Inspect the implementation and tests, resolve the open questions below, present a plan, and wait for explicit approval before Red.
- Phase 1 and Phase 2 unit tests and integration regression suites passed on disposable PostgreSQL containers via rootless Podman.
- Migrations were tested on disposable PostgreSQL containers, **not applied to the development database**. The warehouse balance migration irreversibly resets existing variant quantities.

Read `AGENTS.md` before continuing. Inspect the current files and tests before relying on this snapshot. Do not create/edit code, tests, or migrations without explicit user approval. Do not inspect Git state unless asked.

## Requirements and decisions

The user wants purchases, sales and manual increases/decreases. Every movement belongs to one organization, warehouse and product variant. The existing `product_variants.stock` is a read-only total across warehouses, updated synchronously on every stock change.

The user confirmed that development data is disposable, new variants start at zero, and this phase tracks quantities only. Record opening inventory through a purchase or an adjustment increase. A purchase here means goods received, not an order placed. Future valuation will use **weighted average cost (WAC)** exclusively.

Use an append-only movement ledger plus current balances, not stock lots. A ledger explains changes; a warehouse balance supports atomic deductions without summing history; the variant total keeps catalogue reads inexpensive. The cost is maintaining all three in one transaction. Correct mistakes with new movements, not edits or deletes. Append-only is an application rule; the schema does not forbid arbitrary SQL updates or deletes.

## Where Phase 1 finished

| Path | State and responsibility |
|---|---|
| `internal/domain/inventory.go`, `inventory_test.go` | Movement types, fields, errors and signed delta implementation (`StockMovement.Delta()`). |
| `internal/domain/audit_log.go` | `AuditModuleInventoryStockMovement` is `inventory.stock_movement`. |
| `internal/module/inventory/stock/` | Live implementation: `module.go` wires constructors; `dto.go` defines validated request/response DTOs and mappers; `handler.go` owns `Service` and implements `POST /v1/stock-movements`; `service.go` owns dependency interfaces, `normalizeMovement`/`normalizeAdjustmentReason`, and transactional `CreateMovement`; `repository.go` implements row-locked, organization-scoped SQL methods using `database.ExecutorFor`. |
| `internal/module/inventory/stock/mock/` | Generated Uber Mock service and dependencies. Never edit by hand. |
| `internal/router/router.go` | Registers the stock module and authenticated organization-scoped stock movements route group (POST in Phase 1, list and detail GETs in Phase 2). No balance routes yet. |
| `internal/module/catalogue/{product,variant}/` | Closed direct `stock` write paths: removed `Stock` from create/update request DTOs (rejected via `json.RejectUnknownMembers(true)`), zeroed `Stock` on service `Create`, omitted `stock` from variant insert/update SQL. Kept `stock` in responses. Mapped `ErrStockConflict` to `409`. |
| `internal/module/inventory/warehouse/` | Soft delete locks the warehouse row (`FOR UPDATE`) before checking positive balances; permanent delete maps PostgreSQL `23503` to `ErrStockConflict`; handler maps `ErrStockConflict` to `409`. |
| `tests/testutil/fixture/database.go` | Variant fixture uses the database default instead of seeding 10 units. |
| `tests/integration/{product,variant}_test.go` | Ordinary catalogue payloads no longer supply initial stock. |
| `tests/integration/stock_test.go`, `tests/testutil/stock_migration_test.go` | End-to-end stock scenarios and legacy quantity reset test. |

## Schema and invariants

The following Goose migrations already exist. Do not regenerate them. For any future approved migration, use `make migration name=<descriptive_name>` as requested by the user.

1. `migrations/20261220113136_add_organization_variant_unique_constraint.sql` adds uniqueness on `product_variants (organization_id, id)` for composite references. Warehouses already have this constraint.
2. `migrations/20261220113139_create_warehouse_stocks.sql` resets nonzero legacy stock to zero without inventing warehouse allocations or opening movements. It creates `warehouse_stocks` keyed by `(organization_id, warehouse_id, variant_id)` with nonnegative integer `quantity`, timestamps and an organization/variant index. **Down does not restore discarded quantities.** Do not use on valuable inventory without a separate migration plan.
3. `migrations/20261220113142_create_stock_movements.sql` creates a UUIDv7 ledger with organization, warehouse, variant, type, positive integer quantity, optional reason, creator principal and creation time. Checks enforce allowed types and nonblank adjustment reasons. Newest-first indexes cover organization, warehouse and variant histories.

Both new tables use composite foreign keys to enforce same-organization warehouses and variants. They do not cascade away inventory history. Reuse the existing nonnegative integer `product_variants.stock`; do not add another total column.

After each committed transaction, within one organization:

- For each warehouse/variant pair, `quantity = sum(signed movement deltas)`.
- For each variant, `stock = sum(warehouse quantities) = sum(signed movement deltas)`.
- Neither balance may be negative or exceed PostgreSQL integer maximum `2,147,483,647`.
- A missing balance means zero. Create it on the first increase and keep it after exact depletion.
- One successful mutation creates one movement and one audit event. A failed mutation leaves no partial changes.

## Phase 1 HTTP contract (live)

`POST /v1/stock-movements` uses the existing authenticated principal and `X-Organization-ID` context. Do not trust actor or organization IDs from the body.

```json
{
  "warehouse_id": "019d0000-0000-7000-8000-000000000001",
  "variant_id": "019d0000-0000-7000-8000-000000000002",
  "type": "adjustment_decrease",
  "quantity": 3,
  "reason": "Damaged packaging"
}
```

| Type | Delta | Reason |
|---|---:|---|
| `purchase` | +quantity | Optional |
| `sale` | −quantity | Optional |
| `adjustment_increase` | +quantity | Required, trimmed and nonblank |
| `adjustment_decrease` | −quantity | Required, trimmed and nonblank |

Always accept a positive integer quantity, never a signed input. Example `201 Created` response:

```json
{
  "data": {
    "id": "019d0000-0000-7000-8000-000000000003",
    "warehouse_id": "019d0000-0000-7000-8000-000000000001",
    "variant_id": "019d0000-0000-7000-8000-000000000002",
    "type": "adjustment_decrease",
    "quantity": 3,
    "reason": "Damaged packaging",
    "created_by": "019d0000-0000-7000-8000-000000000004",
    "created_at": "2026-12-20T10:00:00Z"
  }
}
```

Returns `400` for invalid JSON, UUIDs, type, quantity, adjustment reason or missing organization context; `401` for missing authentication; `404` for missing, foreign or deleted resources; `409` for insufficient warehouse stock, resulting balance overflow or inventory deletion conflicts; `500` for unexpected failures. An inactive catalogue variant can still hold or move stock. A soft-deleted variant or parent product cannot.

### Deletion policy (live)

| Entity | Block soft deletion when | Block permanent deletion when |
|---|---|---|
| Warehouse | Any balance is positive | Movement history exists |
| Variant | Aggregate stock is positive | Movement history exists |
| Product | Any child variant has positive stock | Any child variant has movement history |

Zero stock permits soft deletion. Preserve historical references after soft deletion.

## Phase 1 verification & notes

All suites passed after Green and the `normalizeAdjustmentReason` refactor:

- Unit tests: `go test ./internal/domain ./internal/module/inventory/... ./internal/module/catalogue/product ./internal/module/catalogue/variant`
- Stock unit tests after refactor: `go test -count=1 ./internal/module/inventory/stock`
- Integration & regression tests (via rootless Podman): `DOCKER_HOST="unix://${XDG_RUNTIME_DIR}/podman/podman.sock" go test -tags integration -count=1 ./internal/domain ./internal/module/inventory/... ./internal/module/catalogue/product ./internal/module/catalogue/variant ./tests/testutil/... ./tests/integration`

Key implementation findings to preserve in future phases:

- **Catalogue services zero `Stock` on `Create`** so direct callers passing a non-zero `domain.ProductVariant.Stock` cannot forward it.
- **PostgreSQL `READ COMMITTED` soft-delete race:** Using `UPDATE ... WHERE NOT EXISTS (...)` read a stale snapshot after waking from a concurrent lock on `warehouses`. `warehouse.SoftDelete`, `variant.SoftDelete`, and `variant.SoftDeleteByProduct` now lock rows with `FOR UPDATE` first and check positive balances in a separate query so the check sees committed changes.
- **`SoftDeleteByProduct` closes `rows` explicitly** before executing its second `UPDATE` query on the same `pgx` connection.
- **Lock order:** `stock.LockVariant` locks the parent `products` row before the `product_variants` row to match `product.SoftDelete` and prevent deadlocks.
- **Watchpoint for `23503` mapping:** `PermanentDelete` currently maps any PostgreSQL `23503` foreign-key violation to `domain.ErrStockConflict`. When later phases add more non-cascading foreign keys to `products`, `product_variants`, or `warehouses`, switch to matching `pgErr.TableName`/`pgErr.ConstraintName` or explicit `EXISTS` checks.

## Phase 2 — stock movement history (live)

### HTTP contract
Read-only, organization-scoped access to the append-only `stock_movements` ledger (no edits or deletes):

- `GET /v1/stock-movements` — paginated list
  - Filters: optional `warehouse_id`, `variant_id`, `type`
  - Pagination: existing `internal/pagination` (`limit`/`offset`)
  - Ordering: deterministic `created_at DESC, id DESC` (matches the existing composite indexes in `create_stock_movements.sql`)
- `GET /v1/stock-movements/{id}` — single movement detail
- Historical access: movements remain readable after a warehouse, variant, or product is soft deleted.
- Authentication & tenant isolation: require authenticated principal (`401`) and `X-Organization-ID` (`400`); foreign or missing movement IDs return `404`.
- Existing response envelope: reuse `StockMovementResponse`, `httpx.RespondData`, and `httpx.RespondDataWithPagination`.

Filters combine with AND. Pagination defaults to `limit=20&offset=0`; limit is 1–100 and offset is nonnegative. The total counts all matching records before pagination. Valid but unknown or foreign filter IDs yield `200` with `data: []` and total zero, not `404`. Invalid UUID filters, malformed detail IDs, unknown movement types, invalid pagination and nonempty `search` return `400`. Unexpected failures return `500`. Date filters are not implemented.

### Implementation and verification

- `internal/module/inventory/stock/`: `dto.go` defines `MovementFilter`; `handler.go` implements `ListMovements` and `GetMovement`. `service.go` delegates `ListMovements` and `FindMovement` to `repository.go` without a write transaction or audit event. Both reads query `stock_movements` directly with organization scope, without checking current resource visibility. `internal/domain/inventory.go` defines `ErrStockMovementNotFound`.
- `internal/router/router.go` groups both GETs with the existing POST. No new migration or dependency. The list uses separate count and page queries with shared predicates; concurrent writes can shift offset pages or change totals between statements.
- `TestMovementHistoryRepository`, `TestMovementHistoryService`, `TestMovementHistoryHandler` in the stock package and `TestStockHistory` in `tests/integration/stock_test.go` cover filtering, ordering, isolation, historical access, errors and read-only behavior. The uncached stock unit and full regression commands listed under Phase 1 verification passed again after Phase 2 Green on rootless Podman. The development database was untouched.
- Refactor review: keep the stock filter validator local for now. Reconsider shared `httpx` validation if more query DTOs need it. Keep static optional SQL predicates unless query plans show a performance problem.

## Phase 3 planning — current stock balances (next)

### Confirmed scope and starting points

Provide a paginated stock listing for a warehouse and a per-variant breakdown across warehouses. These are current quantities, not movement history or valuation. Neither endpoint is registered. Do not change the mutation path or introduce a second source of balances.

- Inspect `migrations/20261220113139_create_warehouse_stocks.sql`, `internal/module/inventory/stock/repository.go` and the Phase 1 invariants above. Read `warehouse_stocks.quantity` rather than summing movements. `product_variants.stock` is the organization-wide variant total, not the quantity at one warehouse.
- Inspect `internal/router/router.go`, `internal/module/inventory/warehouse/`, `internal/module/catalogue/{product,variant}/` and their tests for nested routes, parent ownership and deletion behavior. Review the stock module's Phase 2 read methods, generated mocks, `internal/pagination`, `internal/platform/httpx` and `tests/integration/stock_test.go` before proposing changes.

### Decisions to confirm before Red

1. **Routes and ownership:** Consider `GET /v1/warehouses/{id}/stocks` and a `GET .../products/{productID}/variants/{id}/stocks` breakdown under `/v1`. Verify actual parameter names and nesting. Prefer the existing stock module for balance reads. Confirm how to validate the variant belongs to the requested product and organization.
2. **Zero quantities:** A missing row means zero; exact depletion retains a zero row. Decide separately for each endpoint whether to return only positive balances, all recorded rows, or all eligible resources including those with no row. The last option requires including unmatched resources, not just selecting from `warehouse_stocks`.
3. **Visibility and errors:** Confirm treatment of inactive variants and soft-deleted warehouses, products and variants. Unlike history, current balances may need active parent checks. Distinguish a missing or foreign parent from an existing parent with no stock. Consider `404` for missing/foreign parents, `400` for malformed IDs and `200` with an empty list for no matching balances. Never expose another organization's data.
4. **Response and pagination:** Decide which IDs, display names, SKU, quantity and timestamps to expose, whether the breakdown needs pagination or an aggregate total, and whether to support search or filters. Choose deterministic ordering with an ID tie-breaker. A single page's sum is not the aggregate stock.

### Test planning prompts (not approved scenarios)

Cover both directions across multiple warehouses and variants, tenant isolation, parent mismatches, absent and depleted rows, resource visibility, pagination and totals. Check that the full breakdown reconciles with catalogue stock after receipts, sales and adjustments, and that reads do not change balances, movements or audits. Plan repository SQL and storage errors, service dependency calls and failures, handler validation and envelopes, and integration middleware and lifecycle coverage.

### TDD workflow
Follow `AGENTS.md`: **plan (with test layer table) → approved Red → report and approval → Green → stop for refactor review.** Regenerate mocks with `go generate ./internal/module/inventory/stock` when interfaces change.

## Later roadmap — not part of Phase 3

- **Purchasing and WAC.** Keep commercial purchase records separate from physical receipts so one purchase item can eventually produce multiple movements. Reuse the same transactional inventory write path. Perpetual organization-level WAC per variant was recommended, not finalized. Quantity-only history cannot reconstruct historical costs. Before real inventory use, plan cost-bearing receipts or explicit opening valuations.
- **Deferred:** lots, FIFO/FEFO, valuation columns, COGS, purchase/sale documents, generic reference IDs, warehouse transfers and idempotency. Transactions prevent partial writes, not duplicate client retries. Revisit idempotency before production use.
