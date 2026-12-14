# berth

Deploy many apps to one small server, each on its own domain with HTTPS. Like
Coolify, but as a command line tool that uses no memory while you are not
deploying, with a small web dashboard if you want one.

- **No config file in your projects.** Settings live on the server and change
  with commands.
- **No downtime.** Traffic moves only after the new version answers. If it does
  not, the old one stays online.
- **Builds run on your PC**, so a build never takes memory from your apps.

Docker and Caddy idle at about 170 MB together on a fresh Debian 12.

## Install

On a Debian or Ubuntu server:

```sh
curl -fsSL https://berth.rafet.dev/install.sh | sudo sh
```

That downloads berth, checks the file and runs `berth setup`, which installs the
rest and asks for the username and password of your admin account. Run it again to
update berth. Then point a DNS record at the server and turn on the
[dashboard](#dashboard) there:

```sh
sudo berth dashboard on berth.example.com
```

On your PC, download the files of the
[latest release](https://github.com/rft0/berth/releases/latest) into one folder
and add it to your `PATH`. You also need Docker Desktop for builds. Then log in
with your account:

```powershell
berth login berth.example.com
```

Your PC keeps a login for 90 days, never the password. `berth logout` ends it.

### Over SSH

Everything also works over SSH, without the dashboard. That needs SSH key access
as root, or as a user with passwordless sudo:

```powershell
berth server add my-server root@203.0.113.10   # berth is already installed there
berth setup root@203.0.113.10                  # or prepare a new server from your PC
```

`berth setup`, `berth upgrade` and `berth dashboard` need SSH or the server itself.
The `berth-linux-*` files of a release are what the first two install on servers.

Setup installs Docker and Caddy if they are missing. If Caddy already serves
sites on that server, berth imports its Caddyfile and keeps them online. A server
where nginx or Apache uses port 80 is refused and left as it is.

## Deploy

Point the DNS record of the domain at the server, then, in a folder with a
`Dockerfile`:

```powershell
berth deploy blog --domain blog.example.com
```

That creates the app. Next time `berth deploy blog` is enough.

```powershell
berth deploy docs --static --dir ./dist --domain docs.example.com   # files only, no container
berth deploy cache --image redis:7-alpine --worker                  # ready-made image, no web port
```

The port is `--port`, or the app's own `PORT` variable, or `EXPOSE` in the
Dockerfile. Apps get it as `PORT` and have to listen on `0.0.0.0`. Apps reach each other by name, so here
`redis://cache:6379` works from every app.

### .env files

A `.env` file stays on your PC. berth sends its variables to the server, stores
them as secrets and passes them to the app as normal environment variables.

```powershell
berth deploy blog --env-file .env.production     # with the deployment, for example the first one
berth env import blog .env.production            # later, when only the variables changed
```

Variables that are not in the file stay as they are; `berth env rm` removes one.

- Keep a separate file for production. Values such as
  `DATABASE_URL=...@localhost` point at your PC and do not work on the server.
- Put `.env` in `.dockerignore`, or `COPY . .` bakes your secrets into the image.
  berth warns about this.
- Variables that a build needs, such as `NEXT_PUBLIC_...`, go in with
  `--build-arg`.
- A `$` is taken literally; `${OTHER}` is not expanded.

## Dashboard

```powershell
berth dashboard on berth.example.com
```

That starts the dashboard on this domain, and asks for an admin account if there
is none yet. It shows the processor and memory use of the server and of every app,
live logs, all deployments with a way back, variables, settings and the Caddy
config, and it can deploy images from a registry. Folders are still deployed with
`berth deploy`.

The charts go back 24 hours. They are kept in memory, so they start again when the
dashboard restarts, for example after `berth upgrade`.

It is off by default, and while it is on it takes about 15 to 20 MB of memory.
`berth dashboard off` turns it off again and keeps the accounts. `berth login` needs
it to be on.

With Cloudflare, set the DNS record of the dashboard to "DNS only". Otherwise all
visitors share the addresses of Cloudflare, and wrong passwords of a stranger can
lock you out for a while.

### Accounts

Everybody logs in with their own username and password, in the browser and with
`berth login`. Admins add more people on
the Accounts page or with a command:

```powershell
berth account add ayse
berth account add mehmet --admin
```

| | Member | Admin |
|---|---|---|
| Deploy, change and delete every app | yes | yes |
| Change their own password | yes | yes |
| Add and remove accounts, set passwords | no | yes |
| Edit the Caddy config | no | yes |

`berth account password ayse` sets a new password, also for an admin who forgot
theirs. That and `berth account rm` log the person out at once. The last admin
cannot be removed.

Everybody with an account controls every app on the server, so passwords need at
least 12 characters. After 5 wrong ones an address has to wait 15 minutes.

## Commands

| | |
|---|---|
| `berth ls` | apps, state and memory |
| `berth logs blog`, `berth tail blog` | output, once or live |
| `berth deployments blog` | history |
| `berth rollback blog [id]` | go back; the last 3 versions are kept |
| `berth restart`, `stop`, `start`, `rm` | |
| `berth set blog --memory 128m --cpus 0.5 --health /health` | limits and health check |
| `berth domain add blog www.example.com` | |
| `berth env set blog KEY=value` | |
| `berth env import blog .env.production` | |
| `berth secret put blog KEY` | asks for the value and never shows it again |
| `berth volume add blog /data` | keep a folder across deployments |
| `berth caddy show` | the complete Caddyfile |
| `berth caddy edit` | your own extra sites |
| `berth caddy edit blog` | extra directives for one app |
| `berth caddy edit --global` | global options, such as `email you@example.com` |
| `berth dashboard on berth.example.com`, `off` | the web dashboard |
| `berth account add ayse`, `ls`, `password`, `rm` | who can log in to it |
| `berth info` | free memory and disk of the server |
| `berth upgrade` | update berth on the server |
| `berth login berth.example.com`, `berth logout` | connect this PC with your account |
| `berth server add`, `ls`, `use`, `rm` | several servers; `--server name` for one command |

Changes to settings, variables and volumes restart the app right away, also
without downtime. Caddy checks every edit and keeps its old config if there is a
mistake.

## Good to know

- **Memory.** New apps get a limit of 512 MB. Two copies of an app run for a few
  seconds during a deployment, so leave room for the largest one.
- **Databases.** Those two copies also share their volumes. Run a database as its
  own `--worker` app: the old copy of a worker stops before the new one starts.
- **Files that are not in a volume are lost** on every deployment.
- **Secrets** are stored unencrypted in `/var/lib/berth/berth.db`, readable by
  root only.
- **`berth rm`** keeps the data in volumes unless you pass `--volumes`.
- **On the server** `sudo berth` works too, also `deploy`. It then builds there,
  which can take more memory than a small server has.
- **Uploads** contain the whole image, so use small base images such as `alpine`.

## How it works

The same program runs on both sides. After `berth login`, your PC sends each
command to the dashboard over HTTPS as one JSON request and reads JSON lines back.
Uploads go ahead in parts of 8 MB, so limits of proxies do not matter, and wait on
the disk of the server until the deployment has read them.

Over SSH, your PC starts `berth agent` on the server instead, which answers one
request in the same way and exits.

```
cmd/berth         entry point
internal/cli      commands: parse, ask, print
internal/remote   runs requests on the server through the dashboard or ssh
internal/proto    the messages between both sides
internal/web      the dashboard: login, API and the built site
internal/agent    maps requests to core functions
internal/core     deploy, rollback, settings: all logic, never prints
internal/docker   small Docker API client
internal/caddy    writes and reloads the Caddyfile
internal/store    SQLite
internal/dotenv   reads .env files
web               the dashboard, in SvelteKit
docs              the website with the documentation, in SvelteKit
```

The dashboard is prerendered to plain files that are part of the berth binary, so
the server needs no Node. Its API calls the same functions as the command line.

Caddy runs as its own system service and not inside berth. Your sites stay online
while berth is updated or if it crashes, and Caddy gets its own security updates
from apt.

## Development

With Go, Node and PowerShell, `./build.ps1` fills `dist` with everything that a
release contains. A version tag makes GitHub build and publish a release:

```powershell
git tag v0.1.0
git push origin v0.1.0
```

To work on the dashboard, turn it on for a test server and run:

```powershell
ssh -N -L 7420:127.0.0.1:7420 root@203.0.113.10
```

```powershell
npm run dev --prefix web
```

```powershell
go test ./...
```

The website is in `docs`, and its text in `docs/content`. The Go tests check every
command in it and in this README. It also serves `install.sh`, so deploy it again
after a change to that file:

```powershell
npm run dev --prefix docs
```
