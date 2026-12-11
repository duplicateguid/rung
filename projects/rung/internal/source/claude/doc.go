// Package claude reads Claude Code session transcripts into the audit's source-neutral records.
//
// A coordinator is a transcript, <projects>/<project>/<session-id>.jsonl. Its spawns are the Agent tool calls
// (in-process sub-agents, whose transcripts are under <session-id>/subagents/) and the Claude desktop start_session
// calls (child sessions with transcripts of their own).
//
// A start_session result names the child by its desktop id (local_<uuid>), which is not the transcript's file name.
// The desktop app's session metadata, <sessions>/*/*/local_<uuid>.json, maps one to the other. Without that file the
// child cannot be identified and its usage is reported as missing: transcripts are never matched by title or time.
//
// All of these formats are internal to Claude Code and undocumented, so the reader takes only the fields it needs and
// skips lines it cannot parse.
package claude
