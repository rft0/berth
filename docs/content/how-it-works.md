berth is one program. On your PC it is the command line, on the server it does the work. It uses Docker to run the apps and Caddy to connect them to the internet.

## What happens when you deploy

1. Docker on your PC builds the image for the processor of the server.
2. berth sends it to the server over HTTPS, in parts of 8 MB. If the connection drops, it sends the last part again.
3. The server starts the new version next to the old one.
4. Once it answers, Caddy sends all new requests to it, and the old version stops.

## What runs on the server

- **Docker and Caddy**, which idle at about 170 MB of memory together on a fresh Debian 12.
- **The dashboard**, at 15 to 20 MB, if it is on.
- **Your apps.** berth itself runs nothing else in the background.

Caddy is its own service and not a part of berth, so your sites stay online while berth is updated.

## Security

- Only Caddy can be reached from the internet. Every app listens on `127.0.0.1`, and databases have no open port at all.
- Apps run in containers with a limit on memory and on the number of processes, and cannot gain more rights.
- berth runs as root, because it controls Docker and Caddy. Treat every account like a key to the server.
- Passwords are stored as hashes. Variables and secrets are not encrypted, but only root can read them.

## What berth does not do

- It runs on one server at a time. It does not spread an app over several.
- It does not deploy by itself when you push to GitHub.
- It makes no backups.
- It does not build on the server when you deploy from your PC. That is on purpose: a build can take more memory than a small server has.
