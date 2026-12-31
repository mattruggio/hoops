# Hoops

Every shot counts. Create players, log how many shots they made, and watch the work add up. It's live at [hoops.rugg.io](https://hoops.rugg.io).

<img src="docs/screenshot.png" alt="A player's page on a phone, with their next milestone and the badges they have earned" width="300">

Hoops is a mobile-first web app: one Go binary that renders pages on the server, with [Turbo](https://turbo.hotwired.dev) and a few [Stimulus](https://stimulus.hotwired.dev) controllers on top, backed by Postgres. There is no JavaScript build step.

## Run it

You need [Go](https://go.dev/dl/), on macOS, Linux, or WSL.

```sh
go run ./cmd/devdb                              # local Postgres 17, no Docker
DATABASE_URL=<printed url> go run ./cmd/hoops   # in another terminal: http://localhost:8080
go test ./...                                   # starts its own Postgres
```

| Setting | |
| --- | --- |
| `DATABASE_URL` | Required. The Postgres database to use. Migrations are applied when the app starts. |
| `PORT` | The port to listen on, 8080 by default. |
| `TEST_DATABASE_URL` | A running Postgres server for the tests to use instead of starting one. |

PostgreSQL refuses to run as root, so inside a container run a server separately and use it for both URLs:

```sh
docker run -d -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:54330:5432 postgres:17
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:54330/postgres?sslmode=disable'
```

## How it fits together

- `internal/store`: every query, plus [goose](https://github.com/pressly/goose) migrations in `migrations/`. Queries on players and shots take the user's id, so nobody can reach rows they shouldn't.
- `internal/stats`: turns shot entries into totals, trends, streaks, and badges, and finds what to celebrate about a new entry.
- `internal/web`: routes, forms, and sessions. Pages are [templ](https://templ.guide) components in `views/`; the charts are plain SVG.
- `internal/avatar`: crops and shrinks uploaded photos of users and players, which are stored in Postgres.

## More

- [CONTRIBUTING.md](CONTRIBUTING.md): how to propose a change, and the rules the app follows.
- [SECURITY.md](SECURITY.md): how to report a vulnerability.
- [docs/deploy.md](docs/deploy.md): how hoops.rugg.io is deployed, and what to change before hosting a copy.

Hoops is under the [MIT License](LICENSE). [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES) covers the libraries copied into it.
