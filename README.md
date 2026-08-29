# trackd

<img title="" src="assets/trackd-logo.png" alt="Trackd logo" width="151" data-align="center">

**trackd is a small, private workspace for a single code project.** It gives you and your AI coding agents one local place to keep issues, decisions, handoffs, research, and small text files—without sending that work to GitHub Issues, Jira, or a hosted service.

It is for developers who run several agents against a project and want the useful context to stay beside that project.

## What you get

- A friendly local web portal for issues, scratchpad notes, and Markdown/text files.
- Stable issue keys such as `TRK-42`, comments from you or an agent, and safe versioned updates.
- Full-text, typo-tolerant, and local semantic search across everything you save.
- An MCP server at `/mcp` so agents can create, read, search, and update project knowledge.
- One SQLite database per project. Copy or back up `.trackd/` to keep everything.

## Quick start

You need Go 1.26.5 or newer and Node.js 22 or newer for development.

```powershell
# terminal 1: start the local backend and portal API
# data is written to .trackd/ in this repository
go run ./cmd/trackd
```

```powershell
# terminal 2: start the React portal with hot reload
Set-Location web
npm install
npm run dev
```

Open `http://127.0.0.1:5173`. For a released binary, open `http://127.0.0.1:9483` instead.

On its first start, trackd downloads the Jina embedding model (about 130 MB) into `.trackd/models/`. The binary never contains model weights. The portal works immediately; semantic search becomes ready after the local runtime is warmed and existing data has been indexed.

## Use it with an agent

The default MCP URL is:

```text
http://127.0.0.1:9483/mcp
```

Add it to an MCP-capable agent/client using its normal HTTP MCP configuration. It exposes issue, comment, scratchpad, file, and search tools, plus MCP resources and prompts that explain the workflow. Start by asking an agent to search first, then create or update a `TRK-*` issue and leave a comment when it reaches a useful checkpoint.

## Docker

The Docker image contains the compiled portal and binary only—no SQLite database and no embedding model. A mounted volume receives both on first use.

```powershell
docker compose up --build
```

Then open `http://127.0.0.1:9483`. The Compose file deliberately binds to `127.0.0.1`, so the portal and MCP endpoint stay on your computer. The container enables remote peers only because Docker's internal bridge makes host connections appear non-loopback; do not publish this port to an untrusted network.

To use a different persistent host folder instead of the named volume:

```powershell
docker run --rm -p 127.0.0.1:9483:9483 -v ${PWD}/trackd-data:/data trackd:local
```

## Build a standalone binary

```powershell
Set-Location web
npm ci
npm run build
Set-Location ..
go build -trimpath -ldflags="-s -w" -o .\bin\trackd.exe .\cmd\trackd
```

The frontend is embedded into the resulting binary. Node.js is not needed to run it.

## Configuration

Optional configuration belongs in `.trackd.env` (copy `.trackd.env.example`):

```dotenv
TRACKD_MODEL_DIR=C:\path\to\trackd-models
TRACKD_MODEL_DOWNLOAD=true
```

Use `--data-dir` when you explicitly want the project database somewhere else. `--listen` changes the server address. `--mcp-allow-remote` is only for a carefully network-isolated deployment such as the provided Docker Compose setup.

## CI and releases

GitHub Actions runs Go tests, builds the portal, validates the Docker image, and uploads native binaries for Linux x64, Windows x64, and macOS ARM64. Push a tag such as `v0.1.0` to create a GitHub Release containing those binaries and publish `07prajwal2000/trackd:v0.1.0` plus `07prajwal2000/trackd:latest` to Docker Hub.
## Installation

### Docker Hub

Every version tag publishes two Docker Hub tags: the exact version and `latest`.

```powershell
docker pull 07prajwal2000/trackd:latest
docker run --rm -p 127.0.0.1:9483:9483 -v trackd-data:/data 07prajwal2000/trackd:latest
```

### GitHub release binaries

A version tag creates a GitHub Release with self-contained binaries—the portal is already embedded, so Node.js is not required to run one.

- **Windows x64:** download `trackd-windows-amd64.exe`, then run it from PowerShell.
- **Linux x64:** download `trackd-linux-amd64`, run `chmod +x trackd-linux-amd64`, then `./trackd-linux-amd64`.
- **macOS Apple Silicon:** download `trackd-darwin-arm64`, run `chmod +x trackd-darwin-arm64`, then `./trackd-darwin-arm64`.

Each binary opens the portal at `http://127.0.0.1:9483` and creates `.trackd/` in the directory where it starts. That folder contains the SQLite database and the first-run semantic-search model download.