# Gemini CLI, OpenCode, Goose and other ACP agents

Runs assistants installed on this computer that implement the Agent Client Protocol. Computer only.

## Set it up

1. The person installs the program and signs in to it there.
2. A known program found on the path appears on the Connections page, marked Discovered. Among them: Gemini CLI, GitHub Copilot, Cursor, OpenCode, goose, Qwen Code, Kimi Code, Kiro CLI, Mistral Vibe, Cline, Amp.
3. Another program: Add connection, type ACP agent, and choose its Program. It must start the protocol without extra arguments; a known program gets its arguments by itself.
4. In the agent chat (command Open agent chat) choose the connection. Model and reasoning are chosen there or in the setting Agents of Agent Chat.

Claude Code, Codex and Antigravity have plugins of their own.

## What it can do

Numen offers the assistant the tools of the vault and no file access or terminal of Numen. When the assistant asks permission for another tool, Numen rejects it. Tools the program runs without asking are up to the program.

## Limits

A chat session unused for 30 minutes is closed, and at most 8 are kept. Request timeout: empty waits 120 seconds.
