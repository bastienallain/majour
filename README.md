# majour

Interactive setup and scheduling for [topgrade](https://github.com/topgrade-rs/topgrade), on macOS and Linux.

topgrade already knows how to update mise, uv, bun, pnpm, npm, Homebrew, shell plugin managers and many more, and it detects which tool manages which. `majour` adds what topgrade leaves to you:

- a first-run assistant that shows what topgrade detected and lets you pick the steps, then writes the topgrade config;
- a shell alias with the name you choose (zsh, bash, fish);
- scheduling: a reminder when you open a shell, or a background job (launchd, systemd, cron).

## Status

Early scaffold. Only `majour version` and `majour help` exist.

## Planned

1. Assistant: detection through `topgrade --dry-run --show-skipped`, step selection, config generation.
2. Alias and shell reminder.
3. Background job, with a separate unattended config (no prompts, no password steps).
4. Check-only mode: list what is outdated without installing.

## Build

```sh
go build ./cmd/majour
```
