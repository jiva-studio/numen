# Connect OpenRouter, OpenAI, Ollama or LM Studio

Connections are on the Connections page of the settings, on the computer. One connection serves every plugin that uses models; the model is chosen where it is used.

The person enters the key in the app. Never ask for a key in the chat, never read one, never repeat one.

## Add

1. Open Settings, Connections, and choose Add connection.
2. Choose the type:
   - OpenRouter: API key.
   - OpenAI: API key.
   - OpenAI-compatible server (Ollama, LM Studio and others): Address, for example http://localhost:11434/v1; the API key is optional.
3. Save. Then choose the connection and a model where it is wanted; the agent chat lists its models for the Numen agent.

The list of models comes from the service; a model name that is not listed can be typed. Reasoning (low, medium, high) applies to OpenRouter and to reasoning models of OpenAI.

## Keys

A key is kept on the device, not shown again, and plugins never see it. Changing the address removes the stored key: enter it again. Deleting a connection removes its key. A key is sent over http only to this computer; another computer needs https.

## Limits

- OpenAI connections cannot rerank.
- The service bills the requests; check its prices and set a spending limit there.
- Parallel requests sets how many run at once.
- The setting Request timeout: empty waits 120 seconds, 60 for embeddings.
