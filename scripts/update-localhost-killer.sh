#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: scripts/update-localhost-killer.sh [--no-build] [--help]

Builds localhost-killer (unless --no-build), installs it to ~/.local/bin,
and updates ~/.zshrc in a small managed block so `localhost-killer` runs
the installed build.

Options:
  --no-build   Skip `go build` (expects ./localhost-killer already built in repo root)
  --help       Show this help
EOF
}

NO_BUILD=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-build) NO_BUILD=1; shift ;;
    --help|-h) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd -- "$script_dir/.." && pwd)"

install_dir="$HOME/.local/bin"
install_path="$install_dir/localhost-killer"
src_bin="$repo_root/localhost-killer"

begin_marker='# >>> localhost-killer >>>'
end_marker='# <<< localhost-killer <<<'

ensure_install_dir() {
  mkdir -p "$install_dir"
}

build_localhost_killer() {
  (cd "$repo_root" && go build -o "localhost-killer" .)
}

install_binary() {
  if [[ ! -f "$src_bin" ]]; then
    echo "Expected built binary at: $src_bin" >&2
    echo "Run without --no-build, or build manually:" >&2
    echo "  (cd \"$repo_root\" && go build -o localhost-killer .)" >&2
    exit 1
  fi

  ensure_install_dir
  cp -f "$src_bin" "$install_path"
  chmod +x "$install_path"
}

write_zshrc_block_file() {
  local blockfile="$1"
  cat >"$blockfile" <<'EOF'
# >>> localhost-killer >>>
# Auto-managed by scripts/update-localhost-killer.sh
# Ensures `localhost-killer` runs the installed build.
alias localhost-killer='"$HOME/.local/bin/localhost-killer"'
# <<< localhost-killer <<<
EOF
}

update_zshrc() {
  local zshrc="$HOME/.zshrc"
  local ts backup tmp blockfile

  ts="$(date +%Y%m%d-%H%M%S)"
  backup="${zshrc}.bak.${ts}"

  if [[ -f "$zshrc" ]]; then
    cp -f "$zshrc" "$backup"
  fi

  tmp="$(mktemp)"
  blockfile="$(mktemp)"
  # NOTE: Update the trap with *expanded* file paths so it doesn't
  # reference local variables at exit time (we run with `set -u`).
  trap "rm -f '$tmp' '$blockfile'" EXIT

  write_zshrc_block_file "$blockfile"

  if [[ ! -f "$zshrc" ]]; then
    cat "$blockfile" >"$tmp"
    mv -f "$tmp" "$zshrc"
    return 0
  fi

  awk -v begin="$begin_marker" -v end="$end_marker" -v blockfile="$blockfile" '
    function print_block(  line) {
      while ((getline line < blockfile) > 0) print line
      close(blockfile)
    }
    BEGIN { inblock=0; replaced=0 }
    {
      if ($0 == begin) {
        if (!replaced) { print_block(); replaced=1 }
        inblock=1
        next
      }
      if (inblock) {
        if ($0 == end) { inblock=0 }
        next
      }
      print
    }
    END {
      if (!replaced) {
        print ""
        print_block()
      }
    }
  ' "$zshrc" >"$tmp"

  mv -f "$tmp" "$zshrc"
}

main() {
  if [[ "$NO_BUILD" -eq 0 ]]; then
    build_localhost_killer
  fi

  install_binary
  update_zshrc

  echo "Installed: $install_path"
  echo "Updated: $HOME/.zshrc"
  echo "Next: open a new terminal, or run: source \"$HOME/.zshrc\""
}

main
