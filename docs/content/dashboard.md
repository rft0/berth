The dashboard shows the processor and memory use of the server and of every app, live logs, and all deployments with a way back. You can change variables, domains and settings there, and deploy images from a registry.

```sh
sudo berth dashboard on berth.example.com
sudo berth dashboard off
```

Run these on the server. The dashboard takes about 15 to 20 MB of memory while it is on. `berth login` needs it, so leave it on if you deploy from your PC.

The charts go back 24 hours. They are kept in memory and start again when the dashboard restarts.

## Accounts

Everybody has their own username and password, for the browser and for `berth login`. Admins add people on the Accounts page or with a command:

```sh
berth account add ayse
berth account add mehmet --admin
```

| | Member | Admin |
|---|---|---|
| Deploy, change and delete every app | yes | yes |
| Change their own password | yes | yes |
| Add and remove accounts, set passwords | no | yes |
| Edit the Caddy config | no | yes |

Everybody with an account can run any code on the server in a container. Only give one to people you trust.

## Passwords

A password needs at least 12 characters. After five wrong ones, an address has to wait 15 minutes.

```sh
berth account password ayse
berth account rm ayse
```

Both log the person out everywhere at once. If you forgot your own password, run the first one with `sudo` on the server.

## On your PC

`berth login` keeps you logged in for 90 days. Your PC stores a token, never the password, and `berth logout` ends it.
