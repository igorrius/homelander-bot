# Documents module — design

- **Date:** 2026-12-30
- **Status:** Agreed with the owner (2026-12-30): PDF, photos, Word and Excel.

## Why

A community wants a page with its charter, budgets, minutes and reports, some of them open to anyone. Until now the site took no PDF,
data-space assets are pictures only, and the shared file store served nothing without a session.

## Decisions

- A built-in module `documents`, off by default, permission `documents.manage`. General: no community's list of sections is built in.
- **Files stay in the shared store** (`FileService`: disk or S3, encryption, backups) under the owner `documents`. The bucket stays
  private; Homelander serves public files itself, so access can be taken back at any time.
- **Visibility per document:** `public`, `residents` (default) or `admins`, held only in `community_documents.visibility`.
- **A permanent link per document**, `/documents/<code>`, that survives a new file, a rename and a change of visibility. The server
  answers it for public documents. For the rest it returns the web app: the session cookie is `SameSite=Strict`, so only a request the app
  makes itself carries it when the link comes from a messenger or the sandboxed site.
- **Editions:** the current one is the published edition with the latest `published_at`; `NULL` is an agent's, waiting. There is no
  separate "current" flag. Earlier ones are visible to admins and can be deleted.
- **A link instead of a file** for papers kept on other sites.
- **Types** by content: PDF, JPEG, PNG, WebP, `.docx`, `.xlsx`, up to 25 MB for the whole store's reads. Files with macros are
  refused; Office files are always sent as attachments.
- **Site data:** two tables, `documents.list` (public) and `documents.residents`, because a data item has one visibility.
- **Agents (MCP):** residents' and admins' documents change at once; whatever everyone would see, and deleting, is a proposal bound
  to the exact edition. Big files go through a one-time upload link.
- Public answers carry `X-Robots-Tag: noindex` and `Cache-Control: no-cache` with an ETag.

## Not now

Nested addresses such as `/building/documents`; publishing a meeting's minutes or a signed document by reference; previews of Office files.
