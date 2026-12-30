# cofiswarm-launcher

Part of [Cofiswarm](https://keepdevops.github.io/cofiswarm-desktop/).

Go module with two binaries: a Docker Compose profile launcher for the Cofiswarm stack, and an HTTP/NATS configure service that starts and stops host-side llama-server / MLX inference processes.

Author: Bret Kuhne, Coficube LLC. Licensed under Apache-2.0 (see `LICENSE`).

## What it does

This repository is a self-supporting Go module of the larger Cofiswarm application. It ships:

1. **`cofiswarm-launcher`** — thin CLI over `docker compose`. It merges `compose/docker-compose.yml` with an optional `compose/profiles/<profile>.yml` overlay and runs `up` / `down` / `config` for RAM profiles `8gb`, `16gb`, or `32gb`.
2. **`cofiswarm-configure`** — configure API (default HTTP listen `:8017`, or NATS bus mode with `-bus`). Accepts an agent roster, maps agents onto inference port groups, spawns `llama-server` or `mlx_lm.server` on the host, waits for health, and can shut those processes down again.

Compose brings up containerized control-plane pieces (always the NATS broker on every profile; observer, dispatch, mode services, and related containers on `16gb` / `32gb`). Host inference is intentionally outside Compose: configure spawns Metal/host model servers that the rest of the stack talks to.

Legacy C++ references for the old `posix_spawn` configure path live under `legacy/cpp/`.

## Requirements

- Go **1.25** (see `go.mod`)
- **Docker** with the `docker compose` plugin — required for live `cofiswarm-launcher` `up` / `down` / `config` (not needed for `-dry-run`)
- For `cofiswarm-configure` to actually start llama groups: `MATRIX_LLAMA_SERVER` pointing at a `llama-server` binary
- For MLX groups: a Python with `mlx_lm` (`MATRIX_MLX_PYTHON`, else `~/miniforge3/envs/mlx-env/bin/python`, else `python3`/`python` on `PATH`)
- Models catalog and infer roster (see Configuration) before `POST /api/configure` can select which servers to start
- Sibling Cofiswarm repos next to this tree are required for Compose **builds** of observer/dispatch/modes/etc. (paths like `../../cofiswarm-observer` in `compose/docker-compose.yml`)

## Install / build

```bash
git clone https://github.com/keepdevops/cofiswarm-launcher.git
cd cofiswarm-launcher
make build
```

`make build` produces:

- `bin/cofiswarm-launcher`
- `bin/cofiswarm-configure`

Verified here with `make build` and `make test` (unit tests, standalone layout check, and configure `/healthz` + `/api/configure/status` gate).

## Usage

### `cofiswarm-launcher`

```text
usage: cofiswarm-launcher profile up|down|config <8gb|16gb|32gb>
```

Flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `-compose-dir` | `$COFISWARM_LAUNCHER_COMPOSE_DIR`, else `<exe>/../compose` | Directory containing `docker-compose.yml` |
| `-dry-run` | off | Print the `docker …` command; do not run it |

Examples (dry-run — verified in this environment; Docker was not available for a live `up`):

```bash
./bin/cofiswarm-launcher -compose-dir compose -dry-run profile up 8gb
# docker compose -f compose/docker-compose.yml -f compose/profiles/8gb.yml --profile 8gb up -d

./bin/cofiswarm-launcher -compose-dir compose -dry-run profile up 16gb
./bin/cofiswarm-launcher -compose-dir compose -dry-run profile up 32gb
./bin/cofiswarm-launcher -compose-dir compose -dry-run profile down 8gb
./bin/cofiswarm-launcher -compose-dir compose -dry-run profile config 8gb
```

| Subcommand | Action |
|------------|--------|
| `profile up <p>` | `docker compose … --profile <p> up -d` |
| `profile down <p>` | `docker compose … --profile <p> down` |
| `profile config <p>` | `docker compose … --profile <p> config` (validate merged compose) |

Profile behavior (from the Compose files):

- **`8gb`** — base file starts **nats** only (`4222` client, `8222` monitoring). Overlay `profiles/8gb.yml` adds no extra services. RAG is not a container (sqlite-vec on host); model servers are host-side via configure / deploy infer profiles.
- **`16gb` / `32gb`** — same NATS broker, plus build-from-sibling-repo services: zmq-bridge, observer, agent-registry, kvpool, slot-manager, dispatch, mode-{flat,pipeline,cascade,router}, and matching responders. Overlays mainly re-assert the nats profile tag.

### `cofiswarm-configure`

HTTP mode (default):

```bash
./bin/cofiswarm-configure -listen :8017
```

Verified smoke:

```bash
curl -sS http://127.0.0.1:8017/healthz          # → ok
curl -sS http://127.0.0.1:8017/api/configure/status
# → {"active":false,"ports":{},"running":false}
```

| Method | Route | Behavior |
|--------|-------|----------|
| `GET` | `/healthz` | Liveness (`ok`) |
| `GET` | `/api/configure/status` | `{active, running, ports}` configure progress |
| `POST` | `/api/configure` | Body `{"agents":[…]}` — group by port/model/backend, filter by infer roster, spawn llama/MLX, wait for `/health` or `/v1/models` |
| `POST` | `/api/configure/shutdown` | Stop inference processes (pidfiles + catalog/swarm ports); `409` if configure is in progress |

Bus mode (instead of HTTP):

```bash
./bin/cofiswarm-configure -bus -nats nats://127.0.0.1:4222
```

Publishes handlers on `.launcher.configure`, `.launcher.status`, and `.launcher.shutdown` via `cofiswarm-observer-sdk` (configure is accepted asynchronously; poll status for per-port outcome).

In HTTP mode, if `COFISWARM_BRIDGE_URL` is set, the process also advertises carrier presence as `"launcher"` on the observer bridge.

## Configuration

### Environment

| Variable | Used by | Purpose |
|----------|---------|---------|
| `COFISWARM_LAUNCHER_COMPOSE_DIR` | launcher | Compose directory when `-compose-dir` is omitted |
| `COFISWARM_LAUNCHER_STATE` | configure | State dir (default `$XDG_DATA_HOME/cofiswarm/launcher` or `~/.local/share/cofiswarm/launcher`) — holds `active-config.json` and `pids/` |
| `COFISWARM_COORDINATOR_CONFIG` | configure | Coordinator JSON merged into `active-config.json` (default `$XDG_CONFIG_HOME/cofiswarm/config/coordinator.json`) |
| `COFISWARM_CONFIGURE_HEALTH_SECS` | configure | Per-port health wait (default `120`) |
| `COFISWARM_ACTIVE_SERVER_GROUPS` | configure | Required comma-separated infer roster (catalog `server_group` names). Unset → configure fails |
| `COFISWARM_MODELS_MANIFEST` | configure | Models catalog JSON (default `$XDG_CONFIG_HOME/cofiswarm/models/manifest.json`) |
| `COFISWARM_SWARM_CONFIG` | configure | Swarm agents JSON for shutdown port discovery fallback |
| `MATRIX_LLAMA_SERVER` | configure | Path to `llama-server` (required to spawn llama groups; HTTP path also rejects any non-empty spawn set if unset) |
| `MATRIX_MLX_PYTHON` | configure | Python for `python -m mlx_lm.server` |
| `COFISWARM_SLOTS_DIR` | configure | llama `--slot-save-path` (default `$XDG_DATA_HOME/cofiswarm/models/llama/slots`) |
| `COFISWARM_BRIDGE_URL` | configure (HTTP) | Optional observer bridge for presence |
| `XDG_CONFIG_HOME` / `XDG_DATA_HOME` / `XDG_STATE_HOME` | both | Path roots (`…/cofiswarm/…`); defaults `~/.config`, `~/.local/share`, `~/.local/state` |

Logs for spawned servers go under `$XDG_STATE_HOME/cofiswarm/launcher/` (`llama-<port>.log` / `mlx-<port>.log`).

### Agent POST body (configure)

Each agent needs at least `name`, `model`, and `port`. `backend` / `engine` of `llama` (default) or `mlx` are spawned; other backends are skipped. Optional fields include context, GPU layers, parallel slots, flash-attn / KV / RoPE tuning, and `extra_args`. Catalog `server_groups` overlay parallel/context/KV settings by port when the models manifest is present.

## Status / limitations

- **No live Compose verification here** — this environment has no Docker; launcher was exercised with `-dry-run` only. Live `up`/`down`/`config` need a working Docker Compose install and, for `16gb`/`32gb` image builds, the sibling repos at the relative paths in `compose/docker-compose.yml`.
- **`scripts/brewctl`** — compatibility wrapper only. The old Python `orchestration.*` package (lifecycle + pgvector RAG) is not in this tree; `brewctl` now delegates `up`/`down`/`launch`/`shutdown` to `cofiswarm-launcher profile …`, and `rag`/`agents` exit with a migration hint toward `cofiswarm-deploy` / `cofiswarm-rag` / agent-registry. Prefer the Go binaries directly.
- **HTTP configure vs MLX-only** — if any port groups remain after roster filtering, HTTP configure requires `MATRIX_LLAMA_SERVER` even when those groups are all `mlx` (`server.go`). Bus mode does not apply that same pre-check.
- **Configure needs deploy wiring** — without `COFISWARM_ACTIVE_SERVER_GROUPS` and a readable models catalog, `POST /api/configure` returns an error rather than guessing which servers to start.
- **Profile overlays are thin** — `8gb`/`16gb`/`32gb` YAML files mostly document intent; service membership is driven by `profiles:` tags on services in the base compose file.
- **Only the `profile` subcommand** is implemented on the launcher; anything else exits with usage/error.
- Unit and gate tests pass (`make test`). Spawning real llama/MLX servers was not exercised in this environment (no model binary / Metal stack).

## License

Apache License 2.0. Copyright 2026 Bret Kuhne, Coficube LLC. See `LICENSE`.
