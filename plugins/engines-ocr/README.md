# Document OCR

Recognizes text in scanned PDFs and images on your computer so their contents can be searched, read by the agent, and highlighted when opened from search results or links.

<!-- more -->

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/recognise-dark.webp">
  <img alt="The window with a scanned book open and the commands offering to recognise its text" src="screenshots/recognise-light.webp">
</picture>

## What You Can Do

- **Make scans searchable**: Run **Recognize text** from a PDF or image file's right-click menu in the file tree, or choose an **Automatic recognition** mode for new and changed files.
- **Open matched passages on scanned pages**: Stores each recognized line with its page number and bounding box in a `recognition` text version, so search results and agent links open a scanned PDF at that page and highlight the passage on the page.
- **Resume after closing**: Saves progress every eight pages while a document is processed, so an interrupted run continues from the last saved batch.
- **Ask the agent to recognize a scan**: The agent in the chat panel can start the recognition of a scan with the tool `recognition_create` and read the text once it is recognized.

## Settings

- **Model**: Choose the recognition model that matches your documents (`PP-OCRv6 tiny`, `PP-OCRv6 small`, `PP-OCRv5 Latin`, `PP-OCRv5 East Slavic`, `PP-OCRv5 Cyrillic`, `PP-OCRv5 Devanagari`, or `PP-OCRv5 Greek`), or choose **Custom model** to use your own ONNX **Model file** and **Character dictionary**.
- **Scan resolution**: Resolution a page is rendered at before recognition (`150 dpi`, `200 dpi`, `300 dpi` by default, `400 dpi`, or `600 dpi`).
- **Automatic recognition**: Choose `off` (default), `whenNoTextLayer` for images and PDFs without text on any page, or `always` for all supported files. A manual request works in every mode.
