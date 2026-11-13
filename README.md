# majour

Interactive setup and scheduling for [topgrade](https://github.com/topgrade-rs/topgrade), on macOS and Linux.

topgrade already knows how to update mise, uv, bun, pnpm, npm, Homebrew, shell plugin managers and many more, and it detects which tool manages which. Left to its defaults it also runs everything it finds, including a full operating system update. `majour` adds what topgrade leaves to you:

- a first-run assistant that shows what topgrade detected, with the exact commands, and lets you pick the steps;
- a shell alias with the name you choose (planned);
- scheduling: a reminder when you open a shell, or a background job (planned).

## Requirements

topgrade must be installed, for example with `brew install topgrade`. Tested with topgrade 17.16.0 on macOS.

## Usage

```sh
majour init            # detect, pick the steps, write the config
majour run             # update now
majour run --dry-run   # show the commands without running them
majour detect          # print what topgrade would update; changes nothing
```

`majour init` asks topgrade for a dry run of each step it knows, so nothing is updated while detecting. The operating system update and the container step start unticked. `majour init --yes` keeps the suggested selection without asking.

The config goes to `$XDG_CONFIG_HOME/majour/topgrade.toml` (`~/.config/majour/topgrade.toml` by default) and is passed to topgrade with `--config`. Your own `topgrade.toml` is never read or changed. Running `init` again starts from your previous selection and keeps the old file next to the new one.

Only the steps you picked run. A tool installed later is not updated until you run `majour init` again.

## Planned

1. Alias and shell reminder.
2. Background job, with a separate unattended config (no prompts, no password steps).
3. Check-only mode: list what is outdated without installing.

## Build

```sh
go build ./cmd/majour
go test ./...
```

## License

MIT
