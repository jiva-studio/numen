# Claude Code in the agent chat

Uses the Claude Code program (claude) installed on this computer, with the person's own login. Computer only.

## Set it up

1. The person installs Claude Code and signs in to it in the program itself.
2. The connection Claude Code appears on the Connections page, marked Discovered.
3. In the agent chat (command Open agent chat) choose it. Model and reasoning are chosen there or in the setting Agents of Agent Chat; without a model the program uses its default.

If it is not found, set Executable Path on the plugin's settings page.

## What it can do

It uses the tools of the vault and web search, and no file or command tools of the program. It also gets every tool of the MCP servers in the person's own Claude Code user configuration.

## Settings

- Hooks & skills, off by default: lets Claude Code use the person's own hooks, skills, CLAUDE.md and plugins. A hook runs shell commands by itself. Settings of a vault are never read.
- Request timeout: for requests of other plugins; empty waits 120 seconds.
