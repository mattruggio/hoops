# Hoops

Every shot counts. Create players, log how many shots they made, and watch the trends. A mobile-first web app: one Go binary that renders pages on the server, with Turbo and a few Stimulus controllers on top, backed by Postgres.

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

- `internal/store`: every query, plus [goose](https://github.com/pressly/goose) migrations in `migrations/`, applied at boot. Queries on players and shots take the user's id, so nobody can reach rows they shouldn't.
- `internal/stats`: turns shot entries into totals, trends, streaks, and badges, and finds what to celebrate about a new entry.
- `internal/web`: routes, forms, and sessions. Pages are [templ](https://templ.guide) components in `views/`; the charts are plain SVG.
- `internal/avatar`: crops and shrinks uploaded photos of users and players. They are stored in Postgres, so the droplet's nightly database backups include them.

Rules worth knowing:

- **Times** are stored in UTC and shown in the user's time zone. A "day" on the dashboard is a day in that zone. Entry lists roll up by it: a day with several entries shows their totals and opens to show each one.
- **Shooting pace:** the logged-day average counts only days with shots made recorded. The calendar-day pace divides recorded makes by every day in the last 3, 6, 9, or 12 months, or all time, including today and rest days but not days before the player's first entry.
- **Usernames and player names** follow one rule: up to 30 letters and numbers, with single hyphens or underscores between them. Case does not make a name different. Usernames are unique, and player names are unique per user, so `username/player` identifies a player. That is how other people see and search for them.
- **No email address** is collected, so a forgotten password cannot be reset from the site.
- **Passwords** are hashed with bcrypt, which salts each one.
- **Nothing is public.** People with an account can search for a player on the Find page (at least two letters, no browsing) and see only the player's name and their owner's username, which together are unique. Everything else, including the photo, takes the owner's approval, for each person and each player, and the owner can remove a follower at any time. Approved followers see everything the owner does except teams, and can change nothing. A follow without `approved_at` is an unanswered request.
- **Contact messages** are saved, not emailed. Staff read them at `/messages`, linked from their account page. To make someone staff: `UPDATE users SET staff = true WHERE lower(username) = 'their-name';`
- **The privacy policy** (`internal/web/views/site.templ`) describes what the code does. Change them together.
- **The Players page** ranks your own players with the ones you follow, by shots made, push-ups, or time in wall sits.
- **Badges** (`internal/stats/badges.go`) are worked out from the shot log, never stored, so correcting an entry corrects them. Days are the owner's days. Daily streaks stop at 30 because players need rest; longer consistency is rewarded by the week.
- **Reps, not perfection:** the app never shows a shooting percentage. Shots made is the only shooting number; shots taken are not tracked. Every number is optional: shots made, push-ups, and wall sits (stored in seconds). An entry needs only one. Any of them counts toward streaks. A blank is stored as NULL, "not logged", never as 0.

## Deploy

[hoops.rugg.io](https://hoops.rugg.io) runs as one container on the shared DigitalOcean droplet, deployed with [Kamal](https://kamal-deploy.org) (`config/deploy.yml`). Postgres and nightly backups live in [mattruggio/droplet](https://github.com/mattruggio/droplet); Hoops has its own database there and applies its migrations at boot.

Every push to `main` that passes CI deploys, or run it by hand with Actions > Deploy > Run workflow. Deploys are skipped until `DROPLET_HOST` is set.

### First time

1. Add a DNS A record for `hoops.rugg.io` pointing at the droplet. Do this first: the first HTTPS visit requests a certificate, which fails without it.
2. Create the database, from a checkout of the droplet repo with its environment set up (see its README). This prints a `DATABASE_URL`:

   ```sh
   bin/create-app-db hoops
   ```

3. Add the secrets. The last two are the same values `retro_live_go` uses:

   ```sh
   gh secret set HOOPS_DATABASE_URL -R mattruggio/hoops   # from step 2, with &pool_max_conns=10 on the end
   gh secret set DEPLOY_SSH_KEY -R mattruggio/hoops < path/to/private_key
   gh secret set DEPLOY_KNOWN_HOSTS -R mattruggio/hoops < path/to/known_hosts
   ```

4. Turn deploys on, and start one:

   ```sh
   gh variable set DROPLET_HOST -R mattruggio/hoops --body <droplet IP>
   gh workflow run Deploy -R mattruggio/hoops
   ```

5. Sign up on the site, then let yourself read contact messages:

   ```sh
   ssh root@<droplet IP> "docker exec droplet-db psql -U postgres hoops -c \"UPDATE users SET staff = true WHERE lower(username) = 'your-name'\""
   ```
