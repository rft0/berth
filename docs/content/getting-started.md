You need a server with Debian or Ubuntu, a domain, and Docker on your PC. About ten minutes later your first app is online.

## Prepare the server

Log in to the server and run:

```sh
curl -fsSL https://berth.rafet.dev/install.sh | sudo sh
```

This downloads berth, checks the file and installs Docker and Caddy if they are missing. It then asks for the username and password of your admin account.

If Caddy already serves sites on this server, berth imports its Caddyfile and keeps them online. If another web server such as nginx uses port 80, the setup stops and changes nothing.

## Point your domain at it

Create two DNS records at the company that manages your domain, both with the IP address of the server:

| Type | Name | For |
|---|---|---|
| `A` | `berth` | the dashboard, at `berth.example.com` |
| `A` | `*` | every app, so that you never have to add a record again |

With Cloudflare, set both to "DNS only". [Domains](/docs/domains/#cloudflare) explains why.

## Turn on the dashboard

On the server:

```sh
sudo berth dashboard on berth.example.com
```

Open `https://berth.example.com` and log in with your admin account. The first visit can take a minute, because Caddy has to get the certificate.

## Install berth on your PC

**Windows:** download [berth.exe](https://github.com/rft0/berth/releases/latest/download/berth.exe) and put it into a folder that is on your `PATH`.

**Linux:**

```sh
sudo curl -fL -o /usr/local/bin/berth https://github.com/rft0/berth/releases/latest/download/berth-linux-amd64
sudo chmod +x /usr/local/bin/berth
```

**macOS:** there is no download yet. With Go installed, you can build it:

```sh
git clone https://github.com/rft0/berth
cd berth
go build ./cmd/berth
```

Then log in with the same account:

```sh
berth login berth.example.com
```

## Deploy something

In a project with a `Dockerfile`:

```sh
berth deploy blog --domain blog.example.com
```

`blog` is the name of the app. berth remembers the domain and all other settings, so from now on this is enough:

```sh
berth deploy blog
```

No `Dockerfile` yet? Copy one from the [examples](/docs/dockerfiles/), or deploy a [folder of files](/docs/deploying/#a-folder-of-files) without one.

## Update berth

Run the install command on the server again. Your apps stay online, and accounts and settings are kept. Then replace berth on your PC in the same way as you installed it.
