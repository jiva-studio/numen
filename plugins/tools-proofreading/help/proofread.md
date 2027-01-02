# Proofread text

Proofreading makes a corrected copy of the text of a file. Timestamps and page positions are kept, and the earlier text is not overwritten.

1. Add a connection on the **Connections** page of the settings.
2. In the settings of **LLM Proofreading**, choose it under **Connections** with a model.
3. Right-click the recording or recognized PDF in the file tree and choose **Proofread text**.

To go back to the earlier text, run **Delete text** on the file and pick the proofread one.

## Settings

- **Connections**: up to five, tried in order. With none, proofreading is off.
- **Proofread automatically** (off by default): every transcript and recognized text without a proofread version, including existing ones.
- **Batch size** (40 lines), **Overlap** (4), **In-flight requests** (4).
- **Max edit distance** (0.3): a line the model rewrites more than this is not changed.

## Limits

- The text is sent to the service of the connection, which may charge for it.
- It proofreads the text of a file, not Markdown notes. For a note, edit it directly.
