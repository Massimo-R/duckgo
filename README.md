# DuckGo — High-Concurrency Event Ticketing API

A fault-tolerant event ticketing and reservation REST API built in **Go** and **PostgreSQL**, engineered to prevent race conditions, double-bookings, and duplicate requests during high-concurrency traffic spikes.

## Architecture & Key Features

* **Pessimistic Row-Level Locking (`SELECT ... FOR UPDATE`):** Wraps inventory checks and ticket decrements inside atomic PostgreSQL transactions so available seat counts can never drop below zero when hundreds of concurrent requests hit the same event simultaneously.
* **Idempotent Checkout Pipeline:** Requires a client-generated `Idempotency-Key` header on `POST /book` requests. Responses are persisted inside the same database transaction, safely deduplicating network retries and timeout replays without double-booking.
* **Connection Pooling:** Uses `pgxpool` to manage concurrent PostgreSQL connections efficiently under burst load.
* **Containerized Deployment:** Includes a multi-stage `Dockerfile` and `docker-compose.yml` that automatically initializes the database schema and seeds test inventory.
* **Load Testing Suite:** Ships with a `k6` stress-test script (`loadtest.js`) simulating 200 concurrent virtual users competing for limited inventory.

## Tech Stack

* **Language:** Go (`net/http`, `pgx/v5`)
* **Database:** PostgreSQL 16
* **Infrastructure:** Docker & Docker Compose
* **Load Testing:** k6

## Quick Start

1. **Clone the repository:**
   ```bash
   git clone [https://github.com/Massimo-R/duckgo.git](https://github.com/Massimo-R/duckgo.git)
   cd duckgo
   ```

2. **Start the API and PostgreSQL database:**
   ```bash
   docker compose up --build -d
   ```

3. **Verify the service is healthy:**
   ```bash
   curl http://localhost:8080/health
   ```

## API Endpoints

### `GET /events/{id}`
Returns the event name and current remaining ticket inventory.

```bash
curl http://localhost:8080/events/1
```

### `POST /book`
Books a single ticket atomically. Requires a unique `Idempotency-Key` header.

```bash
curl -X POST http://localhost:8080/book \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: order-12345" \
  -d '{"event_id": 1, "user_id": "user-1"}'
```

* **`200 OK`:** Ticket confirmed (`remaining_tickets` decremented).
* **`409 Conflict`:** Event sold out (`remaining_tickets: 0`).
* **`X-Idempotent-Replay: true`:** Returned on duplicate retries with the cached response.

## Load Testing with k6

To simulate 200 concurrent virtual users competing for 100 seeded tickets:

```bash
k6 run loadtest.js
```

Verify that zero tickets were oversold after the spike:

```bash
curl http://localhost:8080/events/1
# Expected: {"available_tickets":0,"id":"1","name":"Champions Final - Section A"}
```
