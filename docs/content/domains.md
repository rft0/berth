An app can have as many domains as you like. Caddy gets a certificate for each one and renews it by itself.

```sh
berth deploy blog --domain blog.example.com
berth domain add blog www.example.com
berth domain rm blog www.example.com
```

## DNS

Every domain needs a record that points at the server. With a wildcard you do this once:

| Type | Name | Content |
|---|---|---|
| `A` | `*` | the IP address of your server |

- It covers one level: `blog.example.com`, but not `api.blog.example.com`.
- It does not cover `example.com` itself. That needs its own record, with the name `@`.
- A more specific record always wins, so single names can still point somewhere else.

## Cloudflare

Set the records to "DNS only", with the grey cloud. With the orange cloud:

- Caddy can have trouble getting and renewing certificates.
- The dashboard sees the addresses of Cloudflare instead of those of your visitors. After five wrong passwords from a stranger, it could then lock you out too, for 15 minutes.

## Your own Caddy config

```sh
berth caddy show
berth caddy edit blog
berth caddy edit
berth caddy edit --global
```

`show` prints the complete config. The others open an editor: for extra directives in the site of one app, for whole sites that berth does not run, and for the global options.

Caddy checks every change first. If there is a mistake, it keeps the old config and berth tells you the line.

For example, this in `berth caddy edit blog` puts a password in front of an app:

```text
basic_auth {
	admin $2a$14$...
}
```

Run `caddy hash-password` on the server to get the second part.
