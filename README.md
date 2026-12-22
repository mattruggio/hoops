# Hoops

Track every shot. Create players, log how many shots they took and made, and watch the trends. A mobile-first web app: one Go binary that renders pages on the server, with Turbo and a few Stimulus controllers on top, backed by Postgres.

## Develop

```sh
go run ./cmd/devdb                              # local Postgres 17, no Docker
DATABASE_URL=<printed url> go run ./cmd/hoops   # http://localhost:8080
go test ./...
```

After editing a `.templ` file run `go tool templ generate` and commit the result.

Tests start their own Postgres. PostgreSQL refuses to run as root, so inside a container point `TEST_DATABASE_URL` at a running server instead (and use one for `DATABASE_URL` too):

```sh
docker run -d -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:54330:5432 postgres:17
export TEST_DATABASE_URL='postgres://postgres:postgres@localhost:54330/postgres?sslmode=disable'
```

## How it fits together

- `internal/store`: every query, plus [goose](https://github.com/pressly/goose) migrations in `migrations/`, applied at boot. Queries on players and shots take the user's id, so nobody can reach another user's rows.
- `internal/stats`: turns shot entries into totals, trends, streaks, and milestones, and finds what to celebrate about a new entry.
- `internal/web`: routes, forms, and sessions. Pages are [templ](https://templ.guide) components in `views/`; the charts are plain SVG.
- `internal/avatar`: crops and shrinks uploaded photos of users and players. They are stored in Postgres, so the droplet's nightly database backups include them.

Rules worth knowing:

- **Times** are stored in UTC and shown in the user's time zone. A "day" on the dashboard is a day in that zone.
- **Usernames** follow GitHub's rules: up to 30 letters, numbers, and single hyphens. They are unique whatever their case. There is no email address, so a forgotten password cannot be reset from the site.
- **Passwords** are hashed with bcrypt, which salts each one.
- **Sharing:** a shared player (the default) is on the public leaderboard. People with an account can also open their profile, find them by search, and follow them. Teams and the exact times of workouts are only ever shown to the owner.
- **Following:** everyone always follows their own players. A follow is kept but hidden while a player is unshared.
- **Contact messages** are saved, not emailed. Staff read them at `/messages`, linked from their account page. To make someone staff: `UPDATE users SET staff = true WHERE lower(username) = 'their-name';`
- **The privacy policy** (`internal/web/views/site.templ`) describes what the code does. Change them together.
- **The leaderboard** is public and lists every player whose "Share stats" box is checked (the default). Visitors who are not logged in do not get photos, since many players are kids, and `robots.txt` keeps search engines off the page. It ranks shots made, shots taken, or FG%, which takes at least 50 shots.

## Deploy

The app runs as one container on the shared DigitalOcean droplet, deployed with [Kamal](https://kamal-deploy.org). Postgres and backups live in [mattruggio/droplet](https://github.com/mattruggio/droplet); Hoops gets its own database there.

1. From the droplet repo, run `bin/create-app-db hoops`. It prints a `DATABASE_URL`.
2. Point the domain's DNS at the droplet.
3. In this repo's Actions settings, add:
   - Variables `DROPLET_HOST` (the droplet's IP) and `HOOPS_HOST` (the domain).
   - Secrets `HOOPS_DATABASE_URL` (from step 1, with `&pool_max_conns=10` appended), `DEPLOY_SSH_KEY`, and `DEPLOY_KNOWN_HOSTS` (the last two as in `retro_live_go`).

After that, every push to `main` that passes CI deploys. Nothing deploys until both variables are set, so add the secrets first.
