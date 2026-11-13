# majour

Interactive setup and scheduling for [topgrade](https://github.com/topgrade-rs/topgrade), on macOS and Linux.

topgrade already knows how to update mise, uv, bun, pnpm, npm, Homebrew, shell plugin managers and many more, and it detects which tool manages which. Left to its defaults it also runs everything it finds, including a full operating system update. `majour` adds what topgrade leaves to you:

- a first-run assistant that shows what topgrade detected, with the exact commands, and lets you pick the steps;
- a shell alias with the name you choose (zsh, bash, fish);
- a reminder when you open a terminal and the last update is getting old;
- a background job (planned).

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

### Package manager

When more than one of bun, pnpm and npm is installed, `majour init` asks which one updates should go through. The choice applies where a tool lets majour decide:

- mise `npm:` tools: `majour run` sets `MISE_NPM_PACKAGE_MANAGER` for that run. Your mise settings are not changed, and a value you exported yourself wins.
- the `skills` step, when the `skills` CLI is not installed: `bunx`, `pnpx` or `npx`.

Each manager still updates its own global packages through its own step (`bun_packages`, `pnpm`, `node`).

## Alias and reminder

`majour init` also asks for an alias name and how old the last update may get before you are reminded. Both come from one line in your shell startup file:

```sh
# zsh (~/.zshrc); bash is the same with "bash"
command -v majour >/dev/null 2>&1 && eval "$(majour shell zsh --alias up --remind 7)"
```

```fish
# fish (~/.config/fish/conf.d/majour.fish)
command -q majour; and majour shell fish --alias up --remind 7 | source
```

`init` prints the line and asks before adding it. If you accept, it goes in a block between `# >>> majour >>>` and `# <<< majour <<<`; nothing else in the file changes, and the next `init` replaces that block. Delete the block to remove the alias and the reminder.

The reminder is one line, shown by interactive shells only and at most once every 12 hours. It never starts an update. A run counts as an update when topgrade exits successfully and was not a dry run; a failed run keeps the reminder coming. The dates are kept in `$XDG_STATE_HOME/majour` (`~/.local/state/majour` by default).

`majour` has to be on your `PATH` for the line to do anything; without it the line is skipped silently.

## Planned

1. Background job, with a separate unattended config (no prompts, no password steps).
2. Check-only mode: list what is outdated without installing.

## Build

```sh
go build ./cmd/majour
go test ./...
```

## License

MIT
