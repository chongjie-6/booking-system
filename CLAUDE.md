# Project instructions

## Migrations

Create new migrations with the golang-migrate CLI, never by hand-writing the files or inventing the version number:

```
migrate create -ext sql -dir backend/migrations <snake_case_name>
```

This makes an empty `<UTC timestamp>_<name>.up.sql` and `.down.sql` pair. Fill both in. The backend applies migrations on startup (they are embedded via `backend/migrations/migrations.go`), so don't run `migrate up` by hand.
