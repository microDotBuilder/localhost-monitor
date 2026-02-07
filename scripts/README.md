# scripts/

## Install / update helper

Use `scripts/update-localhost-killer.sh` to install/update `localhost-killer`.

What it does:

- Builds the binary (unless `--no-build`)
- Installs to `~/.local/bin/localhost-killer`
- Updates `~/.zshrc` in a small managed block (creates a timestamped backup like `~/.zshrc.bak.YYYYmmdd-HHMMSS`)

Run (from repo root):

```bash
./scripts/update-localhost-killer.sh
source ~/.zshrc
localhost-killer
```

If you already built `./localhost-killer` in the repo root:

```bash
./scripts/update-localhost-killer.sh --no-build
```

Help:

```bash
./scripts/update-localhost-killer.sh --help
```

Uninstall:

- Delete `~/.local/bin/localhost-killer`
- Remove the block between `# >>> localhost-killer >>>` and `# <<< localhost-killer <<<` from `~/.zshrc`
