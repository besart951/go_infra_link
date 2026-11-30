# InfraLink

Standalone multi-tenant workspace for building automation planning. The Go API and SvelteKit client use PostgreSQL and OpenID Connect.

## Development plan

See the [rebuild master plan](docs/master-plan.md) for the architecture, PR sequence and cutover checks.

## Local quality checks

Install [Vite+](https://viteplus.dev/guide/) and run from the repository root.

```sh
vp install --frozen-lockfile
vp run quality
```

Run `vp fmt` to apply formatting. GitHub Actions uses the same install and quality commands.
The quality task builds the API and web client and runs Go and Svelte checks.

## Local development

On Linux or WSL, install the Go version declared in `backend/go.mod` or newer, Docker, Bash, setsid (util-linux), OpenSSL, curl and Vite+. After the frozen install run `vp run dev`. Open the printed loopback URL. Each start creates a disposable PostgreSQL database, migrates it, seeds a synthetic project and launches the API and SvelteKit. Stopping the command discards that database. Set `INFRALINK_API_PORT` and `INFRALINK_WEB_PORT` to choose different local ports.

For real-database and browser verification install Chromium once with `pnpm --filter @infralink/web exec playwright install --with-deps chromium`, then run `vp run smoke`. CI uses the same command. The public preview route is enabled only in the explicit development fixture mode.

See [sign-in and project access](docs/identity.md) for the local test accounts, session contract and provider configuration.

The [worker and recovery guide](docs/operations.md) covers workbook transfer, handoff reports, operational signals and the fresh-database restore check.

## Agent setup

Open the repository root in your coding agent. Review and approve its project configuration when prompted. Each agent uses [AGENTS.md](AGENTS.md) and the official [Svelte MCP](https://svelte.dev/docs/ai/mcp).

| Agent       | Instructions                         | MCP                     | Skills                                        |
| ----------- | ------------------------------------ | ----------------------- | --------------------------------------------- |
| Codex       | `AGENTS.md`                          | `.codex/config.toml`    | `.agents/skills/`                             |
| Claude Code | `CLAUDE.md` imports `AGENTS.md`      | `.mcp.json`             | `.claude/skills/` points to the shared skills |
| Gemini CLI  | `context.fileName` loads `AGENTS.md` | `.gemini/settings.json` | `.agents/skills/`                             |

The MCP endpoint uses HTTP and requires no project secret. Node.js and npm are needed for the CLI helpers used by the Svelte and Chrome skills. For local analysis, use `npx --yes @sveltejs/mcp svelte-autofixer <path>`. Start a fresh session after pulling changes to agent setup.

## Skill sources

The checked-in skills are pinned to upstream revisions. Update the shared copies and record the new revisions when refreshing them.

| Skills                                         | Upstream revision                                                                                                                                                | License                                                |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| Modern Web Guidance                            | [GoogleChrome/modern-web-guidance](https://github.com/GoogleChrome/modern-web-guidance/tree/2b4aa13a72dd47cd135b06ce5abfccd92e19b24f/skills/modern-web-guidance) | [Apache 2.0](.agents/licenses/modern-web-guidance.txt) |
| Svelte code writer and core best practices     | [sveltejs/ai-tools](https://github.com/sveltejs/ai-tools/tree/5c3ad9bac30f332e3e539d0a36a2c7822c44def2/tools/skills)                                             | [MIT](.agents/licenses/svelte-ai-tools.txt)            |
| Go, Go spec reviewer and filesystem operations | [spf13/go-skills](https://github.com/spf13/go-skills/tree/383c2f8916313b7f1260a6d15d92a468e4ecc89e)                                                              | [MIT](.agents/licenses/go-skills.txt)                  |

UI work follows the [Stille-based UI and UX rules](docs/ui-ux.md).

For a persistent pilot alongside other applications on a VM, use the [isolated SSH pilot](deploy/pilot/README.md).
