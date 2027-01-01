# Deploying

[hoops.rugg.io](https://hoops.rugg.io) runs as one container on a DigitalOcean droplet it shares with other apps, deployed with [Kamal](https://kamal-deploy.org) (`config/deploy.yml`). Postgres runs on the same droplet with nightly backups, and is set up outside this repo. Hoops has its own database there and applies its migrations when it starts.

Every push to `main` that passes CI deploys, or run it by hand with Actions > Deploy > Run workflow. Deploys are skipped until `DROPLET_HOST` is set.

## Hosting your own copy

The app itself needs only a Postgres database and something in front of it that handles HTTPS. Before you put a copy online:

- Rewrite the About page and the privacy policy in `internal/web/views/site.templ`. They describe hoops.rugg.io, the person who runs it, and where its data is stored.
- To deploy with Kamal, change the host, image, and registry username in `config/deploy.yml`.

## First time

1. Add a DNS A record for the site pointing at the droplet. Do this first: the first HTTPS visit requests a certificate, which fails without it.
2. Create an empty database for Hoops, owned by its own user.
3. Create a `production` environment that only `main` can deploy to, in the repo's Settings > Environments, and add its secrets:

   ```sh
   gh secret set HOOPS_DATABASE_URL --env production   # with pool_max_conns=10 as a parameter
   gh secret set DEPLOY_SSH_KEY --env production < path/to/private_key
   gh secret set DEPLOY_KNOWN_HOSTS --env production < path/to/known_hosts
   ```

   Use an SSH key made for this repo and nothing else, so that it can be revoked on its own.

4. Turn deploys on, and start one:

   ```sh
   gh variable set DROPLET_HOST --body <droplet IP>
   gh workflow run Deploy
   ```

5. Sign up on the site, then let yourself read contact messages by running this on the database. There is no page for it:

   ```sql
   UPDATE users SET staff = true WHERE lower(username) = 'your-name';
   ```
