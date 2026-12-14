`berth deploy` puts a new version of an app online. The app is created the first time.

## A project with a Dockerfile

```sh
berth deploy blog --domain blog.example.com
```

Docker on your PC builds the image, and berth sends it to the server. There it starts next to the old version. Traffic moves over once the new one answers, and only then does the old one stop.

If the new version does not answer within 90 seconds, or exits, it is thrown away. The old one stays online, and berth shows the last lines that the app printed.

## A folder of files

```sh
berth deploy docs --static --dir ./dist --domain docs.example.com
```

This serves the folder as a website, without a Dockerfile and without a container, so the app takes no memory. Add `--spa` if the site does its routing in the browser.

Hidden files such as `.env` and `.git` are left out.

Addresses have to match files: `/about/` needs `about/index.html`. In SvelteKit, set `trailingSlash` in the root `+layout.ts`:

```ts
export const prerender = true;
export const trailingSlash = 'always';
```

## An image from a registry

```sh
berth deploy cache --image redis:7-alpine --worker
```

The server downloads the image itself. `--worker` means that the app has no web port, as with a database, a bot or a queue worker.

## What the app has to do

- **Listen on `0.0.0.0`**, not on `localhost`. This is the most common reason for a failed deployment.
- **Listen on the right port.** berth takes it from `--port`, then from the app's own `PORT` variable, then from `EXPOSE` in the Dockerfile. The app gets it as `PORT`.
- **Stop cleanly on `SIGTERM`.** Two copies run for a few seconds during a deployment.
- **Keep files in a [volume](/docs/databases/#volumes).** All other files are lost with the next version.

## Settings

Pass these to `berth deploy`, or change them later with `berth set`. They stay until you change them again.

| Option | |
|---|---|
| `--memory 256m` | memory limit; a new app gets 512 MB |
| `--cpus 0.5` | processor limit; there is none by default |
| `--health /health` | a path that must answer with success before traffic moves; without it, any answer counts |
| `--port 3000` | the port the app listens on |

```sh
berth set blog --memory 256m --health /health
```

## Go back

```sh
berth deployments blog
berth rollback blog
```

The last three versions stay on the server. `berth rollback blog 12` goes back to a certain one.

## Look inside

```sh
berth ls
berth logs blog
berth tail blog
```

`berth ls` shows all apps with their memory use, and `berth tail` follows the output live. `berth logs blog --deployment 12` shows what a failed deployment printed.
