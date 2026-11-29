# InfraLink

Standalone multi-tenant workspace for building automation planning. Development starts with the shared agent setup.

## Development plan

See the [rebuild master plan](docs/master-plan.md) for the architecture, PR sequence and cutover checks.

## Local quality checks

Install [Vite+](https://viteplus.dev/guide/) and run from the repository root.

```sh
vp install --frozen-lockfile
vp run quality
```

Run `vp fmt` to apply formatting. GitHub Actions uses the same install and quality commands.
The application PRs will extend the quality task as build and test targets become available.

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
