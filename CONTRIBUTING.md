# Contributing

Bug fixes and small improvements are welcome as pull requests. For anything bigger, please open an issue first: Hoops is simple on purpose, so some good ideas won't fit.

**Never put a real player's details in an issue, a test, or a screenshot.** Many players are kids. Make up the names and numbers.

## Before you open a pull request

The [README](README.md) covers running the app. CI runs these checks:

```sh
go tool templ generate   # after editing a .templ file; commit the result
gofmt -l .               # should print nothing
go vet ./...
go test -race ./...
```

- Add a test for behavior you add or fix.
- Check pages at 360 to 390 pixels wide. Most people use Hoops on a phone.
- Schema changes are new numbered migrations in `internal/store/migrations`. Never edit one that is already on `main`.
- Keep it server-rendered, with a small Stimulus controller only where a page needs one.
- Don't use em or en dashes in code, docs, or the UI.

## Rules the app follows

- **Reps, not perfection:** the app never shows a shooting percentage. Shots made is the only shooting number; shots taken are not tracked.
- **Every number is optional:** shots made, push-ups, wall sits, and workout time (the last two stored in seconds). An entry needs only one, and any of them counts toward streaks. A blank is stored as NULL, "not logged", never as 0.
- **Nothing is public.** People with an account can search for a player on the Find page (at least two letters, no browsing, 60 searches an hour) and see only the player's name and their owner's username, which together are unique. Everything else, including the photo, takes the owner's approval, for each person and each player, and the owner can remove a follower at any time. Approved followers see everything the owner does except teams, and can change nothing. A follow without `approved_at` is an unanswered request.
- **The privacy policy** (`internal/web/views/site.templ`) describes what the code does. Change them together.
- **Usernames and player names** follow one rule: up to 30 letters and numbers, with single hyphens or underscores between them. Case does not make a name different. Usernames are unique, and player names are unique per user, so `username/player` identifies a player.
- **No email address** is collected at sign-up, so a forgotten password cannot be reset from the site. Passwords are hashed with bcrypt, which salts each one.
- **Times** are stored in UTC and shown in the user's time zone. A "day" on the dashboard is a day in that zone. Entry lists roll up by it: a day with several entries shows their totals and opens to show each one.
- **Shooting pace:** the logged-day average counts only days with shots made recorded. The calendar-day pace divides recorded makes by every day in the last 3, 6, 9, or 12 months, or all time, including today and rest days but not days before the player's first entry.
- **The Players page** ranks your own players with the ones you follow, by shots made, push-ups, time in wall sits, or workout time.
- **Badges** (`internal/stats/badges.go`) are worked out from the shot log, never stored, so correcting an entry corrects them. Days are the owner's days. Daily streaks stop at 30 because players need rest; longer consistency is rewarded by the week.
- **Contact messages** are saved, not emailed. Staff read them at `/messages`, linked from their account page.
