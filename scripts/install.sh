#!/bin/sh
# Install a built rung binary to ~/bin and set up the shell: PATH and bash completion in ~/.bashrc.
#
# Usage: install.sh <path to the built binary>
#
# Everything is relative to $HOME, and running it twice changes nothing the second time. A copy of rung elsewhere
# on PATH is reported and left alone.
set -eu

BINARY="${1:?usage: install.sh <built binary>}"
NAME=rung
INSTALL_DIR="$HOME/bin"
TARGET="$INSTALL_DIR/$NAME"
CONFIG_DIR="$HOME/.config/$NAME"
COMPLETION_FILE="$CONFIG_DIR/$NAME.completion"
BASHRC="$HOME/.bashrc"
PATH_MARKER="# Add ~/bin to PATH for $NAME"
COMPLETION_MARKER="# Source $NAME bash completion"
COMPLETION_LINE='[ -f "$HOME/.config/rung/rung.completion" ] && . "$HOME/.config/rung/rung.completion"'

if [ ! -x "$BINARY" ]; then
  echo "error: $BINARY is not built; run 'task build' (or 'task dev') first" >&2
  exit 1
fi

# Report every other copy on PATH. A copy ahead of ~/bin shadows the one installed here. Never remove it: it may
# belong to a package manager, and removing it needs privileges this task does not ask for.
warn_shadowing() {
  resolved_target="$(readlink -f "$TARGET" 2>/dev/null || echo "$TARGET")"
  seen=""
  old_ifs="$IFS"
  IFS=:
  for dir in $PATH; do
    candidate="$dir/$NAME"
    [ -n "$dir" ] && [ -x "$candidate" ] && [ ! -d "$candidate" ] || continue
    resolved="$(readlink -f "$candidate" 2>/dev/null || echo "$candidate")"
    [ "$resolved" = "$resolved_target" ] && continue
    case "
$seen
" in
      *"
$resolved
"*) continue ;;
    esac
    seen="$seen
$resolved"
    echo "WARNING: another $NAME is on PATH at $resolved and may shadow $TARGET" >&2
    echo "         it was left in place; remove it yourself if you no longer want it" >&2
  done
  IFS="$old_ifs"
}

# The copy goes through a temp file in the same directory and is renamed into place. The rename is atomic, so an
# interrupted install never leaves a missing or partial binary, and it replaces a running executable without
# writing into it.
install_binary() {
  mkdir -p "$INSTALL_DIR"
  tmp="$TARGET.new.$$"
  trap 'rm -f "$tmp"' EXIT
  cp "$BINARY" "$tmp"
  chmod +x "$tmp"
  mv -f "$tmp" "$TARGET"
  trap - EXIT
  echo "Installed $TARGET"
}

on_path() {
  case ":$PATH:" in
    *":$INSTALL_DIR:"*) return 0 ;;
  esac
  return 1
}

# Add ~/bin to PATH in ~/.bashrc when the current PATH lacks it, and ~/.bashrc has not been given the line before.
ensure_path() {
  on_path && return 0
  if [ -f "$BASHRC" ] && grep -qF "$PATH_MARKER" "$BASHRC"; then
    return 0
  fi
  {
    echo ""
    echo "$PATH_MARKER"
    echo 'export PATH="$HOME/bin:$PATH"'
  } >> "$BASHRC"
  echo "Added $INSTALL_DIR to PATH in $BASHRC"
}

# Write the completion script, and source it from ~/.bashrc once.
ensure_completion() {
  mkdir -p "$CONFIG_DIR"
  if ! "$TARGET" completion bash > "$COMPLETION_FILE.new.$$" 2>/dev/null; then
    rm -f "$COMPLETION_FILE.new.$$"
    echo "WARNING: could not generate bash completion; skipped" >&2
    return 0
  fi
  mv -f "$COMPLETION_FILE.new.$$" "$COMPLETION_FILE"
  echo "Wrote $COMPLETION_FILE"
  if [ -f "$BASHRC" ] && grep -qF "$COMPLETION_MARKER" "$BASHRC"; then
    return 0
  fi
  {
    echo ""
    echo "$COMPLETION_MARKER"
    echo "$COMPLETION_LINE"
  } >> "$BASHRC"
  echo "Added completion sourcing to $BASHRC"
}

install_binary
warn_shadowing
ensure_path
ensure_completion
echo "Done. Run 'source $BASHRC' or open a new shell for PATH and completion."
