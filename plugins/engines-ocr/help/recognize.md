# Recognize text (OCR)

Right-click a PDF or image in the file tree and choose **Recognize text**. Files: PDF, PNG, JPEG, GIF, WebP. It runs on this computer. The agent uses the tool `recognition_create`.

Recognition is slow, up to an hour for a book. The result is a text of the file: search finds it, the agent reads it, and a search result opens a scanned PDF at the page with the passage highlighted.

## Settings of Document OCR

- **Model**: `PP-OCRv6 tiny` (default) and `PP-OCRv6 small` for Chinese, English and Latin-script languages (small also Japanese); `PP-OCRv5 Latin`, `PP-OCRv5 East Slavic` (Russian, Ukrainian, Belarusian, English), `PP-OCRv5 Cyrillic`, `PP-OCRv5 Devanagari`, `PP-OCRv5 Greek`; **Custom model** with your own ONNX **Model file** and **Character dictionary**. Pick the model of the language of the document.
- **Scan resolution**: 150 to 600 dpi, 300 by default.
- **Automatic recognition**: **Off** (default), **Images and PDFs without a text layer**, or **All images and PDFs**.

## Limits

- A model is downloaded when first used, so the first run needs the internet.
- Encrypted, damaged or empty files cannot be recognized.
- A file that is already recognized is not recognized again by `recognition_create`.
- An interrupted recognition continues from the last saved pages when run again.
- To fix recognition errors, use **Proofread text**.
