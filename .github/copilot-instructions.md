# Copilot instructions for Hoops

Read `README.md` first for running, testing, and architecture, then `CONTRIBUTING.md` for the checks to run and the rules the app follows. CI fails if generated code is stale.

- **Work on a branch and open a pull request.** Don't push to `main` unless the person you work for says to.
- **Keep it simple:** server-rendered Go, with Turbo and small Stimulus controllers only where a page needs them. No client-side framework or build step.
- **Many players are kids.** Without the owner's approval, people with an account see only a player's name and the owner's username, and nothing is visible without an account. Showing more takes a deliberate choice, and the privacy policy has to match. Never use a real player's details in tests, issues, or screenshots.
- **Reps, not perfection:** never show a shooting percentage. Every number on an entry is optional, and NULL means "not logged", not 0.
- **Writing:** no em or en dashes in code, docs, or the UI.
