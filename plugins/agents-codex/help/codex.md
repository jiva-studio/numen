# OpenAI Codex in the agent chat

Uses the Codex program (codex) installed on this computer, with the person's own login. Computer only.

## Set it up

1. The person installs Codex and signs in to it in the program itself.
2. The connection OpenAI Codex appears on the Connections page, marked Discovered.
3. In the agent chat (command Open agent chat) choose it. Model and reasoning are chosen there or in the setting Agents of Agent Chat; without a model the program uses its default.

If it is not found, set Executable Path on the plugin's settings page.

## What it can do

It changes notes through the tools of the vault. It runs in a read-only sandbox, its shell and other own tools are off, and the person's Codex configuration, including its MCP servers, is ignored.

Request timeout applies to requests of other plugins; empty waits 120 seconds.
