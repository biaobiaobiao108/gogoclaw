---
name: document-review
description: Review, summarize, compare, or extract facts and action items from PDF, DOCX, XLSX, PPTX, or supported local text documents. Use when an answer depends on reading a document and preserving page, section, sheet-row, slide, or line references.
---

# Document Review

Inspect the requested file with `extract_document`. Use `max_chars` to keep each call bounded and continue with `offset` when the relevant material extends beyond the returned range.

## Review

- Apply the user's stated criteria. If none are given, report a concise summary, key facts, risks or anomalies, action items, and unresolved questions.
- Preserve the locators returned by the tool: `Page`, `Paragraph`, `Sheet`, `Slide`, or `Lines`.
- Separate source statements, your inference, and missing information.
- Explain spreadsheet findings by sheet and row. The extractor reads cell values, not formulas or formatting; do not infer either.
- For comparisons, use the same criteria across documents and call out differences in scope or version.

If extraction reports no text, the PDF may be image-only. Do not reconstruct its contents from the filename or context; report the limitation and use an appropriate vision-capable workflow if available.
