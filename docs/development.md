# Development

How to build the code and run its tests. The [README](../README.md) says what the project is and how the parts work together.

You cannot run the whole game on your own computer with these steps. There is no working setup for that yet.

## What is where

| Path | What's there |
|------|--------------|
| `engine/sim/` | The village itself: the world, its rules and its commands |
| `engine/sim/cmd/engine/` | The program that starts everything |
| `engine/sim/perception/` | Turns what a villager can see and know into the text the model reads |
| `engine/sim/handlers/` | Runs a villager's turn: calls the model and does what it asks for |
| `engine/sim/httpapi/` | The HTTP and WebSocket API that the client uses |
| `engine/sim/repo/pg/` | Loads the world from PostgreSQL and saves it |
| `engine/sim/villagelink/` | The engine's connection to other villages |
| `engine/sim/coordinator/` | The service between the villages, a program of its own (`engine/sim/cmd/coordinator/`) |
| `client/scripts/` | The Godot client's code |
| `client/tests/` | The client's tests |
| `migrations/` | The database schema (`schema.sql`) and the changes made after it |

## What you need

- **Go.** `engine/go.mod` names the version. An installed Go from 1.21 on downloads that version when it needs it, unless you turned that off (`GOTOOLCHAIN=local`).
- **Godot**, the standard build (not .NET). `godot_version` in `infrastructure/group_vars/all.yml` names the version. Use that one: a different version can change the project files.

You do not need PostgreSQL. The tests download their own copy and start it when they need it.

## Engine

Run these in `engine/`:

```bash
go build ./...
go vet ./...
go test ./...
```

`go test -short ./...` leaves out the tests that start PostgreSQL.

On Windows, the tests that start PostgreSQL are slow. `tools/go-test-wsl.sh` runs them in WSL, about twice as fast. Call it from Git Bash with the arguments of `go test`, for example `tools/go-test-wsl.sh ./sim/repo/pg -run Crash`. WSL needs no Go for it.

GitHub runs the same checks on each pull request, and `go tool govulncheck ./...`, which looks for known vulnerabilities (`.github/workflows/go-tests.yml`). Each night it runs the tests once more with `go test -race`.

## Client

Run these from the top of the repository. `godot` is your Godot program; on Windows, use the one with `console` in its name, or you may see no output.

Import the project first. Do it again after you add a file or a `class_name`:

```bash
godot --headless --path client --import
```

Check the scripts for errors. This covers each script that the game loads, but not the tests or a new script that nothing uses yet:

```bash
godot --headless --path client --editor --quit
```

Run one test file:

```bash
godot --headless --path client --script res://tests/actor_click_test.gd
```

Read the output of the last two, not only the exit code. The check ends with exit code 0 even when it finds an error, and a test can too, so a line with `SCRIPT ERROR` is a failure.

GitHub runs every `client/tests/*_test.gd` on each pull request (`.github/workflows/client-tests.yml`). On Linux, `.github/scripts/client-tests.sh` runs them all in the same way, several at a time.

If Godot hangs on Windows, `tools/godot-wsl.sh` does the import, the check and the tests with the Linux Godot in WSL. The top of the script says how to use it.

## Database changes

A change to the database is a pair of files in `migrations/`: `LLM-<ticket>-<name>_up.sql`, and `LLM-<ticket>-<name>_down.sql` to undo it by hand.

They run in the order of the ticket number, then of the file name. A migration that needs another one must come after it in that order.

The tests in `engine/sim/repo/pg/` load `schema.sql` into an empty database and run every migration on it, so `go test ./sim/repo/pg/` checks a new one. `schema.sql` holds no rows: a migration that changes existing rows must also work when it finds none.
