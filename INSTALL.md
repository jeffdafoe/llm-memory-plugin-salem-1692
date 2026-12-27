# Install your own village

This page tells you how to run Salem on your own server. You get a village of your own: the same houses and trades as ours, in other places, with people of its own. The installer draws their names, looks and characters at random, and nobody remembers anything yet.

You run two installers: first the one of [llm-memory-api](https://github.com/jeffdafoe/llm-memory-api), which gives the villagers their memory and calls the AI models for them, and then the one of the village.

> **What was tested** (2026-12-24): every step on this page, on a clean Debian 13 on a PC, with llm-memory-api 1.3.0, both installers held to about 2 GB of memory, and real model calls through OpenRouter. A test server took the place of Let's Encrypt. Not tested yet: a public server with real certificates.

## What you need

- **A server** with Debian 13, amd64 (x86_64), with 2 GB of memory and 10 GB of free disk space. The first installer adds a 2 GB swap file if the server has no swap. The installers are made for a server that does nothing else: they set up PostgreSQL and nginx, and turn off automatic system upgrades, so you install those yourself.
- **A user on it who can use `sudo`, with an SSH key, and SSH on port 22.** The first installer turns off SSH logins with a password and SSH logins as `root`, and its firewall opens only the ports 22, 80 and 443. Before you start, log in with the key in a second window and check that `sudo` works, or you can lock yourself out.
- **Two host names** that point to the server in DNS:
  - one for llm-memory-api, for example `memory.example.com`. `www.memory.example.com` must point to the server too.
  - one for the village, for example `village.example.com`.
- **Ports 80 and 443** open to the internet. Let's Encrypt uses port 80 to check that the host names are yours. If a name has an IPv6 address in DNS, that one must be the server's too.
- **An [OpenAI](https://platform.openai.com) API key.** llm-memory-api uses it to search memories.
- **An [OpenRouter](https://openrouter.ai) API key** with credit. All the villagers use it.

### What it costs

The model calls of our own village cost about $20 in the 30 days to 23 December 2026. Yours can cost more: its Magistrate uses Claude through OpenRouter, so court hearings cost more than other calls. The server and the OpenAI key come on top of that.

The villagers live, and spend, also when nobody plays. Set a credit limit on the OpenRouter key. OpenAI has a limit of its own.

## 1. Install llm-memory-api

Both installers are scripts from the `main` branch on GitHub that run as root. Read them first if you like. On the server:

```bash
sudo apt update
sudo apt install -y curl
curl -fsSL https://raw.githubusercontent.com/jeffdafoe/llm-memory-api/main/install.sh -o /tmp/install-memory.sh
sudo bash /tmp/install-memory.sh
```

It installs the newest release. The village needs `server-v1.3.0` or newer. Its [install page](https://github.com/jeffdafoe/llm-memory-api/blob/main/docs/install.md) explains the questions. Give it an admin username and password: you will log in to the village with them.

When it is done, open `https://<your llm-memory-api host name>/admin/` and check that you can log in.

## 2. Install the village

```bash
curl -fsSL https://raw.githubusercontent.com/jeffdafoe/llm-memory-plugin-salem-1692/main/install.sh -o /tmp/install-salem.sh
sudo bash /tmp/install-salem.sh
```

It asks these questions at the start. Press Enter to accept what is in brackets. The password and the keys do not show while you type.

| Question | What to give |
|---|---|
| Host name of the village | Your host name for the village, without `https://`. |
| Name of the village | What the villagers call the place where they live, without the word "Village": for example Beverly. Press Enter for Salem. At most 40 Latin letters, the first a capital, and not the word "of". Choose it now: the villagers' characters are written with it. |
| Email address for Let's Encrypt certificates | Your email address. |
| PostgreSQL password | Press Enter to get a random one. |
| API key of the salem-engine account | Press Enter to get a new one. |
| Your admin account on llm-memory-api | The admin username from step 1. |
| OpenRouter API key for all the villagers | Your key. It is stored in llm-memory-api, encrypted, and not in the village's files. |

Then it works for some minutes without questions, and ends with "Installation complete!". If it stops with an error, correct what the message says and run the last command again. It keeps the answers that it has stored.

The installer does not check the OpenRouter key. If the villagers stay silent, open the llm-memory-api dashboard and look under Configuration, "Error Log".

## 3. Go in

1. Open `https://<your village host name>/` and log in with the admin username and password from step 1.
2. Make your character and save it.
3. Wait a minute, so that the village stores it. Then make yourself an admin of the village, with the username that you log in with, not the name of your character:

   ```bash
   sudo bash /opt/llm-memory-salem-1692/infrastructure/make-admin.sh YOUR_USERNAME
   ```

   If it says that no player logs in with that name, nothing has changed: wait a little longer and try again. If it works, the village stands still for some seconds. Load the game again in the browser. You can now change the village: open the menu, then "Edit the village".

## Other players

The village has no sign-up page. In the llm-memory-api dashboard, open Configuration, then "Add Actor". Give a name, tick "UI Access" and set a password. That person logs in to the village with that name and password. They can log in to the dashboard too, so give accounts only to people you trust.

## Later

| To | Do this |
|---|---|
| Update the village | `sudo bash /opt/llm-memory-salem-1692/deploy.sh`. It installs the newest version of `main`. The village has no numbered releases. |
| Update llm-memory-api | See [its install page](https://github.com/jeffdafoe/llm-memory-api/blob/main/docs/install.md#deploy-upgrade-and-reinstall). |
| Change the host name, a password or a key | `sudo bash /opt/llm-memory-salem-1692/reinstall.sh`. It asks the questions again, and Enter keeps what is there. A new OpenRouter key goes to all the villagers. |
| Change a villager's model or cost limits | Open the villager under Agents in the llm-memory-api dashboard. An update keeps your changes. |
| Change the name of the village | Better not: the villagers' characters and memories keep the old name. The engine takes a new one from an admin with `POST /api/village/umbilical/settings/set` and `{"key": "village_name", "value": "Beverly"}`. |
| See what the village does | `journalctl -u salem-engine -e` |

Your answers, without the OpenRouter key, are in `/opt/llm-memory-salem-1692/infrastructure/local-secrets.yml`. Keep that file, and keep it secret: it holds a password and a key. Keep `village-people.json` beside it too: it says who the people of your village are, and `reinstall.sh` needs it. Do not change other files under `/opt/llm-memory-salem-1692`: each update overwrites them.

A nightly job of llm-memory-api saves both databases in `/var/backups/postgresql`. The copies are on the same disk, so copy them to another machine too, and keep them as secret as the server. Its [install page](https://github.com/jeffdafoe/llm-memory-api/blob/main/docs/install.md#backups) says when the job runs, how long the copies stay and how to restore one.

## Art that is missing

Some small pictures come from art that we bought and may not give away, such as the paper of the notes on doors. The game draws something plain in their place, or nothing.
