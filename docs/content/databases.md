A database is an app like any other, only without a web port.

## Postgres

Put the password into a file, for example `.env.db`:

```text
POSTGRES_PASSWORD=a-long-random-password
```

Start the database, and give it a volume before it holds any data:

```sh
berth deploy db --image postgres:17-alpine --worker --env-file .env.db
berth volume add db /var/lib/postgresql/data
```

Other apps on the server reach it by its name, `db`:

```text
DATABASE_URL=postgres://postgres:a-long-random-password@db:5432/postgres
```

It cannot be reached from the internet.

## Volumes

A volume is a folder that stays when a new version is deployed.

```sh
berth volume add blog /data
berth volume ls blog
berth volume rm blog /data
```

`berth volume rm` only detaches the folder, and the data stays on the server. `berth rm blog` keeps the volumes too, unless you pass `--volumes`.

If the app does not run as root, create the folder in the Dockerfile, or the app may not write to it:

```dockerfile
RUN mkdir /data && chown node /data
USER node
```

## SQLite

Keep the file in a volume, such as `/data/app.db`. Turn on WAL mode, because two copies of the app share the file for a few seconds during a deployment.

## Backups

berth makes no backups. For Postgres, run this on the server, for example once a day with cron:

```sh
sudo docker exec $(sudo docker ps -qf label=berth.app=db) pg_dump -U postgres postgres > db.sql
```

Copy the file to another machine, or it is lost together with the server.
