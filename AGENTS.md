# InfraLink

InfraLink is a standalone multi-tenant SaaS for building automation planning. The target stack is Go, PostgreSQL and SvelteKit 5. This repository starts with agent tooling and design guidance.

## Working on changes

- Read the affected code and the nearest repository instructions. Use the manifests and executable configuration for build and test commands once those files exist.
- Keep Go domain rules independent of transport and storage. Keep handlers thin and put client data access behind the feature's data layer. Edit contract and SQL sources before regenerating artifacts.
- Scope each server read, write, job and live subscription to the authenticated tenant and its current project permissions. A selected tenant in the browser is UI state. Include cross-tenant denial and permission revocation in checks for changes to access.
- Preserve local edits during live updates. Store acknowledged changes with actor, time and before/after values. Record restores as new changes. Test reconnects and concurrent edits in two sessions when changing this behavior.
- Use synthetic data for development and checks. Keep credentials, customer records and production configuration outside Git. Obtain explicit authorization for production data, infrastructure and access-boundary changes.

## Task-specific guidance

- **Web UI or interaction** — Read [Stille UI and UX](docs/ui-ux.md). Consult `modern-web-guidance` before choosing an HTML, CSS or browser JavaScript pattern.
- **Svelte component or rune module** — Use `svelte-code-writer` and `svelte-core-bestpractices`. Look up relevant Svelte 5 docs and run the autofixer on the changed Svelte files. Use `$derived` for computed values and `$effect` for DOM or external integration.
- **Go implementation or review** — Use `go` for package design, errors, concurrency and tests. Use `go-spec-reviewer` for a design review and `fileflow-pathologize` for uploads, exports or file paths built from external input. Skills provide guidance. Choose dependencies based on the feature and the repository's conventions.
- **Verification** — Run the relevant available checks. For UI work, exercise keyboard and touch, narrow and wide layouts, and loading, empty, error and read-only states where applicable. Report what you verified and what remains unverified.

Codex, Claude Code and Gemini CLI use the same rules. See [agent setup](README.md#agent-setup) for tool discovery and upstream sources.
