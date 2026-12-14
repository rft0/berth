Start with these two. The first shows why a deployment failed, the second what the app printed:

```sh
berth deployments blog
berth logs blog --deployment 12
```

## The app was not healthy

It started, but did not answer within 90 seconds. Check that

- it listens on `0.0.0.0` and not on `localhost` or `127.0.0.1`,
- it listens on the port that berth names in the message,
- the path you set with `--health` answers with success.

## The app exited

Often a variable is missing that your PC has in its `.env` file. `berth env ls blog` shows what the app gets on the server.

## The app ran out of memory

```sh
berth info
berth set blog --memory 1g
```

Look at the free memory first. During a deployment two copies run, so there has to be room for both.

## The domain does not work

Check the DNS record. It has to show the address of your server:

```sh
nslookup blog.example.com
```

A new domain can take a minute until its certificate is there. If it still fails, ports 80 and 443 may be closed, on the server or in the firewall of your provider:

```sh
sudo ufw allow 80,443/tcp
```

Error 525 comes from Cloudflare. Set the record to ["DNS only"](/docs/domains/#cloudflare).

## A page of a static site is missing

The address has to match a file. See [a folder of files](/docs/deploying/#a-folder-of-files).

## You are not logged in

A login lasts 90 days, and ends when the password changes. Run `berth login` again.
