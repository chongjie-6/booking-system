# microservices

Go backend and a React frontend.

## Layout

```
backend/      Go module (`booking-system`), one server
  cmd/          main.go, the server entry point
  internal/     feature code: admin, auth, booking (with payments), notification, outbox, resource, user, plus router
  pkg/          shared helpers: auth (JWT, passwords), db, rdb (Redis), geoip, middleware, response, stripe
  migrations/   SQL migrations, applied on startup
frontend/     React + TypeScript + Vite app
```

## Backend

Requires Go 1.27+ and PostgreSQL 18+ (the migrations use `uuidv7()`). Redis is optional; without it the server logs a warning, counts rate limits in each server process instead, and skips seat holds (see [Design decisions](#design-decisions)). [air](https://github.com/air-verse/air) is pinned as a Go tool in `go.mod`, so it needs no separate install.

Settings come from environment variables, or from `backend/.env` (gitignored), which is loaded on startup:

| Variable | Required | Value |
|---|---|---|
| `DATABASE_URL` | yes | Postgres connection string, e.g. `postgres://user:pass@localhost:5432/booking` |
| `JWT_PRIVATE_KEY` | yes | P-256 private key in PEM, for signing access tokens (ES256) |
| `KAFKA_ADDRESS` | yes | Kafka brokers, comma-separated, e.g. `localhost:9092`. Login alerts go through the `notifications` topic |
| `ALLOWED_ORIGINS` | yes | The one frontend origin allowed by CORS, e.g. `http://localhost:5173`; it isn't split on commas. Password reset emails link here |
| `PORT` | no | Port to listen on; default `8080` |
| `REDIS_ADDRESS`, `REDIS_PASSWORD` | no | Redis for rate limiting, e.g. `localhost:6379` |
| `GEOIP_DB_PATH` | no | See [IP country database](#ip-country-database) |
| `TMDB_TOKEN` | no | [TMDB](https://www.themoviedb.org/settings/api) API read access token. The seed already carries TMDB's synopsis, runtime, poster, backdrop and YouTube trailer for its films; with the token, the backend fetches them within a minute for any film with a TMDB ID that the seed doesn't cover, and without it those films keep a drawn poster. TMDB's runtime isn't taken if it would make the film's upcoming showings clash. TMDB's API is free for non-commercial use, and its terms require the credit in the page footer |
| `TRUST_PROXY` | no | `true` to take the client IP (for rate limits and login alerts) from `X-Real-IP`. Set it only when every request comes through a proxy that overwrites that header, like the frontend image's nginx; otherwise clients could forge it |
| `STRIPE_SECRET_KEY`, `STRIPE_PUBLISHABLE_KEY` | for booking | Stripe API keys (`sk_test_...`, `pk_test_...`). Without them checkout says payments aren't available. See [Payments](#payments) |
| `STRIPE_WEBHOOK_SECRET` | for booking | Signing secret (`whsec_...`) of the webhook that sends `payment_intent.succeeded` and `charge.refunded` to `/payments/webhook` |
| `RESEND_API_KEY`, `EMAIL_FROM` | no | [Resend](https://resend.com) key and sender for tickets, login alerts, password resets and other account emails; without them no emails are sent, and the events that would have sent them are dropped |

`docker-compose.yml` runs Postgres 18, Redis, Kafka and Kafka Connect (Debezium) locally; its header lists the matching settings. If you already run one of them, start only the others, e.g. `docker compose up -d redis kafka connect connect-init`.

```sh
docker compose up -d
```

On every `up`, the one-off `connect-init` service registers the outbox connector (`debezium/outbox.json`), which sends outbox rows to Kafka. It keeps retrying until the backend's migrations have made the `outbox` table, then exits; `docker compose logs connect-init` shows where it's up to.

Postgres needs `wal_level=logical` for Debezium, which the compose file sets.

For films to book, `docker compose up` loads the dev seed once the migrations have run (`docker compose logs seed` shows how it went). It has 15 hand-picked films at 2 cinemas, plus a bulk load at a realistic size: 2,000 real TMDB films, 23 more cinemas of 6 screens, 5,000 users and ~96,000 bookings, all over two weeks of showings from today. Like a real chain, only about 50 films are showing in any week (each cinema shows 18 of them, and 10 change over in week two); the rest are back catalogue. The seed wipes all movies, cinemas, showings and bookings first, so re-run it to move the showings forward. By hand (Git Bash):

```sh
docker compose exec -T postgres psql -U booking -d booking < backend/seed.sql
```

PowerShell has no `<` redirection, so pipe the file in instead:

```powershell
Get-Content backend/seed.sql -Raw | docker compose exec -T postgres psql -U booking -d booking
```

Generate a JWT key (Git Bash) with `openssl ecparam -name prime256v1 -genkey -noout`, and paste it into `.env` in double quotes so the line breaks are kept:

```sh
JWT_PRIVATE_KEY="-----BEGIN EC PRIVATE KEY-----
...
-----END EC PRIVATE KEY-----"
```

Run with hot reload (settings in `.air.toml`):

```sh
cd backend
go tool air
```

Run once without hot reload:

```sh
cd backend
go run ./cmd
```

Tests that need Postgres (e.g. listing bookings) skip unless `DATABASE_URL` is set, and the seat-hold tests skip unless `REDIS_ADDRESS` is; CI runs them against Postgres 18 and Redis 8. They roll back or delete what they add, but point them at a dev database anyway:

```sh
cd backend
DATABASE_URL=postgres://booking:booking@localhost:5432/booking REDIS_ADDRESS=localhost:6379 go test ./...
```

### Docker

`backend/Dockerfile` and `frontend/Dockerfile` build the server and an nginx image that serves the app and forwards API paths to the backend. The nginx config also sets the page's security headers, including a CSP that names every origin the page loads from (Stripe, Google Fonts, TMDB, YouTube); add to it when the page starts loading from a new one. To run the whole stack, put `JWT_PRIVATE_KEY` (and any optional keys) in `backend/.env`, then:

```sh
docker compose --profile app up -d --build
```

and open http://localhost:8081. Compose points the backend at its own Postgres, Redis and Kafka, so the connection settings in `.env` are overridden. It waits for Postgres to be healthy before starting the backend, and restarts the backend if it exits, and loads the seed as above.

### Payments

Checkout takes card payments through [Stripe](https://stripe.com), in test mode during development (free, no real money). Put the test keys from the Stripe dashboard in `backend/.env`. The checkout page gets the publishable key from the backend, so the frontend needs no setting. To receive webhooks locally, run the [Stripe CLI](https://stripe.com/docs/stripe-cli), which prints the `STRIPE_WEBHOOK_SECRET` to use:

```sh
stripe listen --events payment_intent.succeeded,charge.refunded --forward-to localhost:8080/payments/webhook   # or localhost:8081 for the Docker stack
```

Pay with the test card `4242 4242 4242 4242`, any future expiry and any CVC. In production, add the webhook endpoint in the dashboard instead, with both events. A payment refunded in full in the dashboard cancels its booking and frees the seats; a partial refund leaves the booking. Payments this app didn't start (no showing in their metadata) are left alone.

### Staff

Staff run the site from `/admin` (an **Admin** link appears in the header): films and showings, prices, cinemas and their screens, and who else is staff. A role change reaches someone's token at their next sign in or refresh, within 15 minutes, and staff can't remove themselves, so someone always can. Make the first account staff with SQL:

```sh
docker compose exec postgres psql -U booking -d booking -c "UPDATE users SET user_role = 'admin' WHERE email = 'you@example.com'"
```

Each cinema has an address and position (customers see cinemas nearest first), a time zone, weekly opening hours, special hours for holidays, and its own price for any format, e.g. IMAX dearer in the city; a format without one costs its usual price. Standard, 3D, IMAX and 4D are built in: their usual prices can change, but they can't be renamed or deleted. Each screen lists the formats it can show, and a showing can only be in one of them. A new cinema has no hours, so it's closed until it's given some. A new screen starts as a grid of standard seats; its seat editor places premium seats, wheelchair spaces, companion seats and gaps for aisles (a whole column or row in one click), which show as gaps on the seat map. Seats are numbered from the left of each row, skipping aisles, so adding an aisle moves seats along without renumbering them as long as the row keeps its seats. A seat that has ever been sold can't be removed, and a screen that has had showings can't be deleted. Changing a seat's type or surcharge reprices bookings from then on; bookings keep what they paid.

**Ticket types** (Adult, Child and so on) each take a fixed amount off a seat's price, but never below Stripe's 50c minimum. The migration adds four with sample discounts; change them under **Ticket types** in `/admin`. Types marked for under-18s, like Child, aren't sold for 18+ films (a rating with `18+` in it, however it's spaced). Nothing online checks that someone qualifies for a discount, so the booking found at the door lists its ticket types for staff to check against ID. Bookings keep the name and price they were sold at.

A showing can't start while its screen is showing another film, and must start and finish within its cinema's hours (`cinema_hours`, overridden for a date by `cinema_hour_exceptions`), and a film's runtime can't change to one its upcoming showings no longer fit. Schedule changes take one lock, so two staff can't each pass the check and clash with each other. Once a showing has sold seats it can't be changed; deleting it cancels it, refunding each booking and emailing its buyer.

At the door, **Check in** on the admin page finds a booking by the reference on the customer's ticket and checks it in, once.

**Times are on each cinema's clock.** Showings are stored as instants, and every cinema has an IANA `time_zone`. The site shows each session's time on its cinema's clock wherever the viewer is, emails do the same, and staff enter showing times in the cinema's local time.

### IP country database

Login alerts fire when a user logs in from a new browser, or from an IP that's on a new network and in a new country for them. The country data comes from the free [DB-IP Lite](https://db-ip.com/db/download/ip-to-country-lite) database, which is gitignored. Download it (Git Bash), and again each month for updates:

```sh
cd backend
mkdir -p data
curl -fsSL "https://download.db-ip.com/free/dbip-country-lite-$(date +%Y-%m).mmdb.gz" | gunzip > data/dbip-country-lite.mmdb.tmp
mv data/dbip-country-lite.mmdb.tmp data/dbip-country-lite.mmdb
```

Stop the server before replacing the file, and start it again afterwards. Set `GEOIP_DB_PATH` to keep the file somewhere else. Without the file, the server logs a warning and only compares IP ranges.

### At the door

Each ticket, on the site and in the confirmation email, has a QR code of its booking reference. Staff open `/admin` on a phone, tap **Scan tickets** and point the camera at it; typing the reference works too. That shows who booked, the session, the seats and the ticket types, and a button to check everyone in. A booking is checked in once, so a copied or reused ticket comes up as already used.

Browsers only give a page the camera over HTTPS (or on `localhost`). `GET /bookings/{ref}/qr` draws the code, and is public so email apps can load it; it doesn't say whether a booking exists. Emails link to it at `ALLOWED_ORIGINS`, so the picture only loads once that's an address the reader can reach. There's no door-only role: whoever scans can use all of `/admin`.

### Design decisions

**Seat holds live in Redis, and booking keeps working when Redis is down.** Reaching checkout holds the chosen seats in Redis for 10 minutes, one key per seat, while the user pays (`PUT /events/{id}/hold`; going back releases them with `DELETE`). Seats someone else holds show as taken on the seat map. A user holds one checkout's seats at a time: holding others releases the ones held before, so one account can't make showings look sold out. A `bookings` row is only written once payment succeeds, so every row is a paid booking. If Redis is unreachable, booking skips the hold instead of failing: two users can then both reach checkout and pay for the same seat. Postgres still allows only one of them to keep it (`booking_seats` is unique on `(event_id, seat_id)`), so the second payment's insert fails and that payment is refunded. We accept the occasional refund during a Redis outage over having booking go down with Redis.

**A payment is booked by whichever arrives first: the checkout page or Stripe's webhook.** `POST /events/{id}/payment` starts a Stripe PaymentIntent for exactly the chosen seats and their ticket types, which go in its metadata. Once Stripe takes the payment, the page calls `POST /events/{id}/bookings`, and Stripe also sends `payment_intent.succeeded`, so a buyer who closes the tab straight after paying still gets their booking. Both look the payment up at Stripe and make the booking from its metadata, and `bookings.payment_intent_id` is unique, so the second one finds the booking already made. If the booking can't be made (a seat sold meanwhile, the showing started or was cancelled, the price changed), the payment is refunded, and a refunded payment is never booked later. When the page and the webhook arrive together, the second finds the first's booking rather than refunding it.

**Bookings can be cancelled up to an hour before the showing, for a full refund.** `DELETE /bookings/{id}` locks the booking, refunds it at Stripe, then deletes it, which frees its seats; if the refund fails, the booking stays.

**Login, sign-up and reset emails have their own rate limit.** On top of the app-wide limit, `POST /auth/login`, `POST /auth/register` and `POST /auth/password/forgot` allow 5 tries per IP, refilled one a minute. While Redis is down, each server process counts both limits itself, so they still hold, per instance. Sign-up says when an email already has an account, so the limit is what keeps that from being used to list accounts. **Reset tokens are made when the email is sent**, in the notification consumer, so the raw token never sits in the outbox or Kafka. A link works once, for an hour, and using it signs out every session. **A refresh token works once, and a second use signs out everywhere.** Refreshing swaps it for a new one; if a swapped token comes back more than 30 seconds later, someone else has a copy, so every session the user has is revoked. The 30 seconds let two tabs refresh at once.

**Sign-up doesn't sign you in; the emailed link does.** Registering queues a verification email (`/#verify=<token>`, made in the consumer like reset tokens). Opening it and clicking the button calls `POST /auth/email/verify`, which marks the email verified and sets the auth cookies. A link works once, for 24 hours, and only for the address it was sent to. Login refuses an unverified email with a 403 and sends a fresh link, which is the only resend. **Changing the email waits for the new address's link**: `POST /auth/email` only saves it as `pending_email` and sends it a link, so the user keeps signing in (and getting resets) at the old address until they open it, and a typo can't lock them out. Opening the link makes the swap, tells the old address, and fails with a 409 if another account took the address in the meantime. Asking again replaces the pending address, and its earlier links stop working. Accounts from before verification count as verified, and without email (`RESEND_API_KEY` unset) nobody can verify, so the check is skipped.

## Frontend

In dev, Vite forwards `/auth`, `/user`, `/movies`, `/events`, `/ticket-types`, `/bookings`, `/payments` and `/admin` to the backend on `localhost:8080` (see `vite.config.ts`), so the page and API share an origin and the auth cookies need no CORS. Add each new API path prefix there. `src/lib/api.ts` wraps `fetch`: when the 15-minute access token has expired it calls `/auth/refresh` once and retries.

```sh
cd frontend
npm install
npm run dev      # dev server
npm run build    # type-check and production build
npm run lint
npm test         # vitest
npm run e2e      # end-to-end tests
```

The end-to-end tests (`e2e/`) book seats in a real browser, pay, then scan the ticket at the door, against the real backend and the built site. They need Go, plus Postgres and Redis (`docker compose up -d postgres redis`), and once, `npx playwright install chromium`. They run on their own ports, and each run deletes and remakes a `booking_e2e` database next to the one in `DATABASE_URL`, so the dev database isn't touched. Stripe is a fake (`e2e/stripe.ts`), so they don't cover its real card form; no emails are sent. A failure leaves a trace in `e2e/.out/results` and the backend's log beside it.

On Windows, run the tests from a path with an upper-case drive letter (`C:\...`, as PowerShell gives). Vitest loads itself twice from a lower-case `c:\...` path, as some editor terminals give, and every test file then fails in `describe`.

The privacy policy (`/privacy`) and terms (`/terms`) describe what the code does: what's stored and for how long, which companies see it, the cookies, the 10-minute seat hold and the refund rules. Change them along with the code. The business details in `src/lib/business.ts` are placeholders; put the real ones in, and have a lawyer read both pages, before launch.

Signed-in users reach `/account` from their name in the header: their bookings (`GET /bookings`), which they can cancel up to an hour before (`DELETE /bookings/{id}`), their name (`PATCH /user`), their email (`POST /auth/email`, which needs their password and changes nothing until the link sent to the new address is opened, which tells the old one), a password change (`POST /auth/password`), and deleting the account (`DELETE /auth/account`, with their password, once no bookings are upcoming). The confirmation page at `/bookings/{ref}` fetches the booking (`GET /bookings/{ref}`) when it's opened from a link rather than straight after booking.
