# Tracenet POC

A distributor has purchase orders. For each open one, the poller asks the manufacturer for the latest details, sends them through Kafka, spots shipment date changes by comparing against what is stored in MySQL, tells the distributor about each change, and shows it all in a small UI.

## How it fits together

```text
distributor <-------------- poller --------------> manufacturer
     ^                        |
     |                        | publish events
     |                        v
     |                      Kafka (received topic, dlq topic)
     |                        | consume
     |                        v
     +-- write-back ------ backend <------> MySQL
                              ^
                              | HTTP /api
                              UI
```

## Service responsibilities

Each service has one job and doesn't reach into another's.

**Distributor** (simulated)
- Owns: the PO list with its status, and the write-backs it receives.
- Doesn't: poll the manufacturer, read Kafka or compare dates.

**Manufacturer** (simulated)
- Owns: PO, line item, product and shipment details. Its data changes between lookups so there is something to detect.
- Doesn't: know about Kafka, the distributor or the backend.

**Poller**
- Owns: deciding which POs to fetch (open only), fetching them, and publishing one event per PO to Kafka.
- Doesn't: touch MySQL, compare dates or call the distributor's write-back.

**Backend**
- Owns: consuming events, routing bad messages to the DLQ, detecting date changes against MySQL, saving state, writing changes back to the distributor, and serving the UI's API.
- Doesn't: fetch from the manufacturer or poll on a schedule. The only call to the poller is the manual **Poll Now** forward as a proxy.
- Inside it the work is split further: the consumer handles offsets and the DLQ, the detector is a pure function that compares dates, the processor decides what to do with a change, the store is the only code that talks to MySQL, and the API only reads.

**UI**
- Owns: showing POs, line items, shipments, date changes and write-back status.
- Doesn't: keep state of its own or talk to anything but the backend.

## Running it

You only need Docker.

```bash
docker compose down
docker compose up -d --build && open http://localhost:5173
docker compose logs -f
open http://localhost:8085  # Kafka UI (optional)
```

**MySQL runs without a password.** It uses the `root` user with an empty password (`MYSQL_ALLOW_EMPTY_PASSWORD`), and the backend connects as `root`, so there are no credentials to set up. Ideally I would avoid this, doing this here just to avoid any friction while testing.

(`make up` does the same in the background.) The first build takes a couple of minutes.

- UI: http://localhost:5173
- Backend API: http://localhost:8080/api/purchase-orders
- Kafka UI: http://localhost:8085

To run the services on your machine instead of docker, start the infrastructure with `make infra`, then run `make run-distributor`, `make run-manufacturer`, `make run-poller`, `make run-backend` and `make run-ui` in separate terminals. Environment variables are set with local defaults (for Kafka, the three brokers' host ports 9092, 9094 and 9096), see `docker-compose.yml` for the names to overwrite.

## Trying it out

Seed data, 28 POs at the distributor:

| PO | At the distributor | What the manufacturer does |
| :--- | :--- | :--- |
| PO-1001 | OPEN | From the 3rd lookup, shipment `SHP-1001-1` moves from 2026-06-10 to 2026-06-15 |
| PO-1002 | ACTIVE | Never changes |
| PO-1003 | PENDING | From the 4th lookup it reports CLOSED |
| PO-1004, PO-1005 | CLOSED, COMPLETED | Never fetched, the poller skips them |
| PO-1006 | IN PROGRESS | From the 2nd lookup, two shipments move in the same event: `SHP-1006-1` three days earlier and `SHP-1006-3` seven days later. Two changes, two write-backs |
| PO-1007 | OPEN | From the 5th lookup only the delivery date moves. The shipment date is unchanged, so nothing is detected |
| PO-1008 | ACTIVE | From the 2nd lookup it reports CLOSED, with no date change |
| PO-1009 to PO-1014 | OPEN, ACTIVE, PENDING or IN PROGRESS | One shipment moves, earlier or later, at the 3rd, 4th, 5th, 6th, 7th and 8th lookup |
| PO-1015 to PO-1017 | same | Two shipments move in the same event, at the 4th, 6th and 9th lookup |
| PO-1018 to PO-1020 | same | The manufacturer closes the PO at the 5th, 7th and 10th lookup |
| PO-1021, PO-1022 | same | A shipment moves (4th and 6th lookup), then the PO closes (8th and 10th lookup) |
| PO-1023, PO-1024 | same | Never change |
| PO-1025, PO-1026 | same | Only the delivery date moves (6th and 8th lookup), so nothing is detected |
| PO-1027, PO-1028 | FULFILLED, CANCELLED | Never fetched, the poller skips them |

The poller does one lookup per open PO per cycle, so the lookup number is the number of polls so far. In Docker it polls every 10 seconds, so the changes show up over about two minutes, and the UI shows the interval next to the Poll Now button. Click **Poll Now** to move faster. A poll reports `published 24, skipped 4`.

1. Start it. The poller does the first lookup on startup and then polls every 10 seconds.
2. Click **Poll Now** once. PO-1006 shows "2 changed" and PO-1008 turns CLOSED. Click PO-1006 to see both old and new dates with a COMPLETED write-back each.
3. Keep polling. PO-1001 changes at the 3rd poll, PO-1003 closes at the 4th, and the PO-1009 onwards scenarios follow up to the 10th.
4. `curl localhost:8081/write-backs` shows what the distributor received. Kafka UI shows the events and consumer lag.

To replay from the start, run `docker compose down -v` and then `docker compose up --build`. Restarting only the manufacturer sends its dates back to the baseline, and the backend will record that as a change back the other way.

# Design choices

## Kafka

- **Cluster**: 3 brokers (KRaft, each is also a controller), so the cluster keeps working with any one broker down.
- **Topics**: `Tracenet.manufacturer.purchase-order.received` and `Tracenet.manufacturer.purchase-order.dlq`, 3 partitions each, replication factor 3, `min.insync.replicas=2`.
- **Key**: `po_number`, so all updates for one PO go to the same partition and stay in order. The producer uses the hash balancer.
- **Producing**: `RequiredAcks` is all, so a write is acknowledged only once at least 2 replicas have it. If the write fails, the poller counts that PO as `failed` in the poll result and carries on with the next one. Nothing is dropped silently.
- **Broker failure**: with one broker down, everything keeps working. With two down, publishing stops (as we have `min.insync.replicas=2`). Every publish fails with `Not Enough Replicas` after about 7 seconds of retries, so a poll of the 24 open POs takes roughly three minutes and returns `published: 0, failed: 24`. The next poll tries again once a broker is back.
- **Consuming**: auto-commit is off. An offset is committed only after the event is fully processed, so delivery is at-least-once.
- **Idempotency**: every event has an `event_id`. The backend inserts it into `processed_events` in the same transaction that updates the data, so a redelivered event is ignored. `shipment_date_changes` also has a unique key on `(correlation_id, shipment_id)`. So this ensures one time delivery and no double processing.
- **Bad messages**: invalid JSON or a failed validation (for example no `po_number`) goes to the DLQ topic with the original topic, partition, offset, error and raw payload. The offset is then committed so the partition isn't blocked.
- **Write-back failures**: no retries. The change is saved with a `FAILED` status and the error, and the offset is committed.


## Change detection

For each event the backend runs one MySQL transaction. It starts with two checks, and an event that fails either one is skipped:

- **Duplicate**: the `event_id` is inserted into `processed_events`. If it is already there, the event was processed before.
- **Stale**: the PO's row in `purchase_orders` is locked, and the event's `source_updated_at` is compared with the one stored on that row. If the event is older, it is out of date.

A skipped event is not an error. Nothing is changed or written back, the offset is committed and the consumer moves to the next message.

An event that passes both checks goes through these steps:

1. Load the stored shipment dates for the PO.
2. Compare shipment by shipment. A shipment seen for the first time is just a baseline. A known shipment with a different estimated shipment date is a change.
3. Save the PO, products, line items and shipments, plus a `PENDING` row in `shipment_date_changes` for each change.
4. Commit.

After the commit the backend sends the change to the distributor and marks the row `COMPLETED` or `FAILED`. The distributor ignores a repeated `(correlation_id, shipment_id)`.

## Decisions worth knowing about

- The poller only collects and publishes. All comparison happens in the backend, next to the stored data.
- **Status keywords.** In the interview we discussed how I would handle systems that use other words. The seed data mixes OPEN and CLOSED with other keywords (ACTIVE, PENDING, IN PROGRESS, COMPLETED, FULFILLED, CANCELLED), and the poller maps them all to OPEN or CLOSED in one place (`NormalizeStatus`). An unknown status is counted as a failure instead of being guessed.
- The event carries the full manufacturer PO, so the backend never has to call the manufacturer and events can be replayed.
- MySQL is a hard requirement as per the requirements, so the design is done keeping it in consideration.
- Lookups are served by indexes on the keys we query by. I didn't partition because InnoDB can't combine partitioning with foreign keys, and the foreign keys protect the PO, line item, shipment and change relation chain.
- If scaling is needed later on, partition can be done on `shipment_date_changes` and `processed_events` by month. Nothing references them, so only their own foreign key is lost. Old months can then be dropped instead of deleted. The partition column has to be added to their unique keys, so uniqueness is then checked per partition.
- Dates are `DATE`, timestamps are `DATETIME(3)` in UTC.
- The UI only talks to the backend, so **Poll Now** goes backend → poller. That button isn't in the spec, I added it so the demo doesn't need a long wait.

## Known limitations

- Unit and integration tests are not included in this submission. The functions and interfaces are written in a way that they can be easily mocked and tested.
- Write-backs are never retried. A failed call stays `FAILED`, and if the backend crashes after the DB commit but before the call, the change stays `PENDING`, because the redelivered event looks like a duplicate. A scheduled job that retries `PENDING` and `FAILED` rows would fix both.
- Any MySQL error stops the consumer. A permanent error would loop on restart. The fix is to classify errors and send permanent ones to the DLQ.
- `processed_events` is never cleaned up, it is ever growing.
- One consumer. It could scale to the 3 partitions by adding more to the group.
- If the distributor closes a PO first, it is no longer polled and MySQL keeps the old status. This can be fixed at the code level logic by handling the `CLOSED` POs instead of skipping them.
- The distributor keeps its write-backs in memory only. The seed JSON is read-only, so restarting the distributor loses them while MySQL keeps its change rows.

## Layout

```text
cmd/            entrypoints for the four services
internal/       distributor, manufacturer, poller, backend, shared helpers
pkg/contracts/  shared request, response and event types
migrations/     MySQL schema
ui/             React + TypeScript app
```

### Why this layout

I kept the layout simple since this is a POC.

- All four services share one repo and one Go module, which makes the build and shared types straightforward. In production, each service would have its own module and release pipeline.
- Each service lives in a flat package under `internal/`.
- `pkg/contracts` holds the shared request and event structs so every service uses the same shapes. In a real system, I'd use versioned schemas instead of a shared Go package.
- `cmd/` just loads config, wires dependencies, and handles shutdown.

## Endpoints

Every service also has a `GET /health`. The backend's is `GET /api/health`.

| Service (port)      | Endpoint                                 | What it does                                                                  |
| :------------------ | :--------------------------------------- | :---------------------------------------------------------------------------- |
| distributor (8081)  | `GET /purchase-orders`                   | Lists the POs with their raw status                                           |
| distributor (8081)  | `POST /purchase-orders/{po}/write-back`  | Receives a date change, a repeat is ignored.                                  |
| distributor (8081)  | `GET /write-backs`                       | Lists the write-backs received so far                                         |
| manufacturer (8082) | `GET /manufacturer/purchase-orders/{po}` | Returns the PO with its line items and shipments.                             |
| manufacturer (8082) | `POST /manufacturer/reset`               | Restarts the lookup scenario                                                  |
| poller (8083)       | `POST /poll`                             | Runs one poll cycle, returns `published`, `skipped`, `failed`                 |
| backend (8080)      | `GET /api/purchase-orders`               | PO list with change count and write-back status                               |
| backend (8080)      | `GET /api/purchase-orders/{po}`          | One PO with line items, shipments and change history                          |
| backend (8080)      | `POST /api/poll`                         | Forwards to the poller's `/poll`                                              |

The request and response shapes are the Go types in `pkg/contracts`.
