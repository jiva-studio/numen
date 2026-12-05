# ACP messages of real agents calling a numen tool

Each file holds, one JSON-RPC message per line, what an agent sends during one turn in which it calls the numen tool `note_read`: its `session/update` and `session/request_permission` messages, then the answer to `session/prompt`. `TestSessionReadsTheNumenToolNamesOfRecordedAgents` replays every file through a session and checks the tool name the client reads from each message. A new file needs a row in that test.

All files share the session ID `5c0f7e2a-91d4-4b6e-8a3f-2d7c1e9b4f60`, the note `Garden/Tomato seedlings.md` and the MCP server name `numen`. Tool call IDs and timestamps are invented in the format each agent uses.

| File | Agent | Source the messages follow |
| --- | --- | --- |
| `claude-code/claude-agent-acp-0.115.0.jsonl` | Claude Code through `@agentclientprotocol/claude-agent-acp` 0.115.0 | The adapter's own recording `src/tests/acp-scenarios/origin-main/plain/mcp-tool.jsonl` at tag `v0.115.0`, with the server `docs` and the tool `search` renamed to `numen` and `note_read`; the title `numen: note_read` follows `src/tool-calls/reporters/interaction.ts` of the same tag. The usage updates are left out. |
| `codex-acp/codex-acp-0.16.0.jsonl` | `zed-industries/codex-acp` 0.16.0 | `start_mcp_tool_call` and `end_mcp_tool_call` in `src/thread.rs` at tag `v0.16.0`. The MCP approval it routes through `session/request_permission` only for an elicitation is not recorded. |
| `gemini-cli/gemini-cli-0.72.0.jsonl` | `google-gemini/gemini-cli` 0.72.0 | `packages/cli/src/acp/acpSession.ts` (the tool call and the permission request of a tool that asks for confirmation) and `packages/cli/src/acp/acpUtils.ts` (the options of an MCP tool) at tag `v0.72.0`; the title follows `formatToolDisplayTitle` in `packages/core/src/tools/mcp-tool.ts`. |
| `goose/goose-1.62.0.jsonl` | `aaif-goose/goose` 1.62.0 | `build_initial_tool_call` and `build_permission_tool_call_update` in `crates/goose/src/acp/server/tool_calls/conversion.rs` and `handle_tool_permission_request` in `crates/goose/src/acp/server.rs` at tag `v1.62.0`. |
| `qwen-code/qwen-code-0.29.4.jsonl` | `QwenLM/qwen-code` 0.29.4 | `createTranscriptToolCallStartUpdate` and `createTranscriptToolCallResultUpdate` in `packages/acp-bridge/src/transcript-replay.ts`, the permission request in `packages/cli/src/acp-integration/session/acp-tool-batch.ts` and its options in `permissionUtils.ts` at tag `v0.29.4`. |

Only the Claude Code file starts from a recording; the others are written from the source named above. To refresh a file, run the agent with numen's MCP server, log the lines it writes to standard output during a turn that calls `note_read`, and replace the note text and IDs with invented ones.
