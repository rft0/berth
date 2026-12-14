Variables live on the server, not in your project. An app gets them as normal environment variables.

## From a .env file

```sh
berth deploy blog --env-file .env.production
berth env import blog .env.production
```

The first command sends the variables along with a deployment, the second one when only the variables changed. berth stores all of them as secrets. Variables that are not in the file stay as they are.

Keep a separate file for production. A value such as `DATABASE_URL=...@localhost` points at your PC and does not work on the server.

## One at a time

```sh
berth env set blog LOG_LEVEL=info
berth secret put blog API_KEY
berth env ls blog
berth env rm blog LOG_LEVEL
```

`berth secret put` asks for the value, so it does not end up in the history of your terminal, and berth never shows it again.

## Good to know

- A change restarts the app right away, without downtime. `--no-restart` only saves it.
- A `$` is taken literally. `${OTHER}` is not replaced.
- Variables that a build needs, such as `NEXT_PUBLIC_API`, have to be there while the image is built: `berth deploy blog --build-arg NEXT_PUBLIC_API=https://api.example.com`. Everybody who has the image can read them.
- Secrets are stored unencrypted in `/var/lib/berth/berth.db`, which only root can read.
