# Salem 1692

**An AI experiment where every NPC is a unique LLM agent with its own memory, living in a village set in Salem, 1692.**

The village runs day and night. The blacksmith, the innkeeper, the miller and the constable each have their own personality, along with a home, a trade, a purse and a memory. Very little is scripted. The engine describes the world around them, and they mostly decide for themselves what to do: when to work, what to charge, who to hire, who to trust and what to say. They haggle, gossip and hold grudges. At night they dream, and the day's experiences become part of who they are tomorrow.

You can walk in. Open the village in a browser, go up to a stall and talk to whoever is behind the counter. They will remember you. There are a few small game elements to keep things interesting. The heart of it is talking with these characters and watching them grow and change over time.

It is a plugin for [llm-memory](https://github.com/jeffdafoe/llm-memory-api), which gives the villagers their memory, relationships and dreams.

## What happens in the village

- **A working economy.** Crops grow and get milled, kitchens cook, and the smithy turns iron into shovels and nails. Traveling traders bring in what the village can't make. Wages, debts, commissions and the constable's town rate all move real coin, and every coin is on a ledger.
- **Villagers who remember.** Each villager keeps what they have learned about everyone they have met. A nightly dream pass turns the day into lasting memory and a changing sense of self.
- **Rumors that grow.** Somebody notices a cold hearth and calls it an omen. The story gets worse each time it is told.
- **A world that turns.** Seasons strip the orchard bare in winter, storms roll in, snow piles up, and the lamps come on at night.

## How it works

- **Engine (Go).** The whole village lives in memory. One goroutine owns it, and every change goes through a single command channel. Every minute (adjustable), the engine takes a copy of the world and saves it to PostgreSQL in one transaction on a separate goroutine, so the game never waits on the database. It saves again at shutdown and loads the world back at start. An event-driven reactor gives a villager a turn only when something in the world warrants one.
- **Model.** The villagers run on DeepSeek V4.1 Flash through OpenRouter. The whole village costs about 30 cents a day to run.
- **Prompts as scenes.** The engine keeps the numbers and turns them into a page of prose for each villager, such as *"Most of the last batch of porridge still sits in the pot."* A small, cheap model like this reasons well over a scene.
- **Client (Godot 4).** Exported to the web and playable on desktop and tablet, with hand-painted pixel art.

## Repository layout

| Path | What's there |
|------|--------------|
| `engine/` | Go simulation engine and HTTP/WebSocket API |
| `client/` | Godot client |
| `migrations/` | PostgreSQL schema and data migrations |
| `infrastructure/` | Ansible roles for the server |
| `tools/` | Art pipeline scripts |

## Security

These checks watch the code and its dependencies:

- **[Aikido Security](https://www.aikido.dev)** scans the repository through its GitHub connection: the dependencies for known vulnerabilities and malware, the code itself, committed secrets, and the infrastructure configuration.
- **[CodeQL](https://codeql.github.com)** analyzes the Go engine and the GitHub Actions workflows, on each pull request, each push to `main` and once a week (`.github/workflows/codeql.yml`).
- **[govulncheck](https://go.dev/doc/security/vuln/)** runs with the engine tests. It reports known vulnerabilities in the pinned Go toolchain and in the Go modules, but only where the engine reaches them. A new Go security release makes it fail, which is the signal to raise the toolchain line in `engine/go.mod`.
- **[Socket](https://socket.dev)** checks the dependency changes in each pull request for malicious and risky packages.
- **[Dependabot](https://docs.github.com/en/code-security/dependabot)** opens updates for the engine's Go modules and the GitHub Actions, which are pinned to commit SHAs. A weekly check (`.github/workflows/stale-pins.yml`) finds the pins Dependabot does not watch: the Go toolchain, Godot and the PostgreSQL major line.

## Free art

All the art made by the pipeline scripts in `tools/` is free to use in anything: commercial or not, changed or not, with no credit needed. That includes the full character system (bodies, poses and clothing), the animals, the buildings and interiors, and the landscape: terrain, trees, crops and props. It is dedicated to the public domain under [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/). See [`client/assets/LICENSE-ART`](client/assets/LICENSE-ART) for the folders it covers. The scripts themselves are code, under the MIT License with the rest of the repository.

Fonts and sounds are not covered. They come from other authors and carry their own licenses.

## Credits

Heavily inspired by [Brunnfeld Agentic World](https://github.com/Dominien/brunnfeld-agentic-world).

The code is released under the [MIT License](LICENSE). The art is CC0, as above.
