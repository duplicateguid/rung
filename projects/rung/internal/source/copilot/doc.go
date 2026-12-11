// Package copilot reads GitHub Copilot sessions for the spawn audit. It implements audit.Reader over two local
// sources, both opened read-only:
//
//   - the session-state directory (<id>/events.jsonl and <id>/workspace.yaml), the primary source for spawns and
//     usage;
//   - the session store (a SQLite database), a fallback that may be missing, partial or stale.
package copilot
