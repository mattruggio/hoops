# Copilot instructions for Hoops

Read `README.md` first: it covers running, testing, architecture, and the rules the app follows.

- **Commit and push finished work to `main` by default**, unless told otherwise, then check that CI passes.
- **Before committing:** `go tool templ generate`, `gofmt -l .` prints nothing, `go vet ./...`, and `go test -race ./...`. CI fails if generated code is stale.
- **Keep it simple:** server-rendered Go, with Turbo and small Stimulus controllers only where a page needs them. No client-side framework or build step.
- **Phones first.** Check new pages at 360 to 390 pixels wide.
- **Schema changes** are new numbered goose migrations in `internal/store/migrations`. Never edit one that has been committed.
- **Times** are stored in UTC and shown in the user's time zone.
- **Reps, not perfection:** never show a shooting percentage. Shots taken and shots made are each optional, and NULL means "not logged", not 0.
- **Many players are kids.** Without the owner's approval, people with an account see only a player's name and the owner's username, and nothing is visible without an account. Showing more takes a deliberate choice, and the privacy policy has to match.
- **Writing:** no em or en dashes in code, docs, or the UI.
