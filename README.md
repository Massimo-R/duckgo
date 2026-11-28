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
