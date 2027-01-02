# Numen agent, on the computer

The built-in agent. It searches and changes the notes of the vault with the tools of the enabled plugins, through a model of a connection.

## Set it up

1. Have a connection that chats: OpenRouter, OpenAI, a local server, or Numen Compute (see the Connections page).
2. The app finds a connection named Numen agent by itself; another can be added with Add connection.
3. Open agent chat (command Open agent chat, Ctrl or Cmd+Shift+A), choose the Numen agent and a model.

The model list shows "connection · model" for every connection that chats. "Choose a model." means none is chosen. When the connection of the model fails, the answer stops with its reason; no other connection takes over.

## Settings

- Temperature: lower is steadier, higher is more varied.
- Max Steps: most model requests one task may make, 25 by default.
- Parallel requests (on the connection): tasks at once, 1 by default.
