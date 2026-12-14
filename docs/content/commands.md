`berth <command> --help` shows every option.

## Apps

| Command | |
|---|---|
| `berth deploy blog` | build the current folder and put it online |
| `berth ls` | all apps, with state and memory use |
| `berth logs blog` | the last lines of output |
| `berth tail blog` | follow the output live |
| `berth deployments blog` | the history |
| `berth rollback blog` | go back to the version before |
| `berth restart blog` | restart without downtime |
| `berth stop blog` | take it offline and free its memory |
| `berth start blog` | start it again |
| `berth rm blog` | delete it, but keep its volumes |

## Configuration

| Command | |
|---|---|
| `berth set blog --memory 256m` | memory, processor, port or health check |
| `berth env set blog KEY=value` | set a variable; also `ls` and `rm` |
| `berth env import blog .env.production` | store a file as secrets |
| `berth secret put blog KEY` | set a secret; also `ls` and `rm` |
| `berth domain add blog www.example.com` | connect a domain; also `rm` |
| `berth volume add blog /data` | keep a folder; also `ls` and `rm` |

## Server

| Command | |
|---|---|
| `berth login berth.example.com` | connect your PC with your account |
| `berth logout` | end that |
| `berth info` | free memory and disk |
| `berth account add ayse` | add a person; also `ls`, `password` and `rm` |
| `berth caddy show` | print the web server config |
| `berth caddy edit` | change your part of it |
| `berth server ls` | your servers; also `add`, `use` and `rm` |

With several servers, `--server name` picks another one for a single command.

These need the server itself or an SSH connection:

| Command | |
|---|---|
| `berth setup root@203.0.113.10` | prepare a new server from your PC |
| `berth upgrade` | update berth on the server to the version on your PC |
| `berth dashboard on berth.example.com` | turn on the dashboard; also `off` |

## Over SSH

Everything also works over SSH, without the dashboard and without an account. You need a key for root, or for a user with passwordless sudo:

```sh
berth server add my-server root@203.0.113.10
```
