# Connect an external app over MCP

The plugin Model Context Protocol Server lets another AI app on this computer use the vault that is open in Numen. It runs on the computer only.

## Connect

The person does these steps.

1. Keep the plugin enabled and a vault open.
2. Open the plugin's page in the settings. It has Port (default 3333) and Token. The app made the token.
3. In the other app, add an MCP server with the Streamable HTTP transport, the address http://127.0.0.1:3333/mcp (with the chosen port) and the header Authorization with the value Bearer, a space, and the token copied from the setting.

A common shape of the configuration:

```json
{
  "mcpServers": {
    "numen": {
      "type": "http",
      "url": "http://127.0.0.1:3333/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

The person replaces <token> in that file themselves. Never ask for the token, never read it, never write it into a note or the chat.

## What the app gets

The tools of the enabled plugins, on the open vault: reading, searching and changing. Every program that has the token gets all of them.

## Stop access or change the token

Type another value into Token; clients with the old one are rejected at once. An empty Token rejects every request. Disabling the plugin closes the port.

## Limits

- Only this computer can connect; not the phone, not another computer.
- A request from a web page of another site is rejected.
- 401: the token is missing or wrong. No connection: Numen is closed, the plugin is disabled, or the port differs.
