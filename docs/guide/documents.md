# Documents

The **Documents** module keeps the community's papers in one place: the charter, budgets, reports, contracts and forms. For each
one an admin chooses who sees it. A document for everyone opens by its link with no sign-in, so the link works on your site, in a
chat and in a letter. The module is off by default; turn it on in **Modules and integrations → Modules**.

To have people *sign* a paper, use [Documents for signature](signatures.md) instead.

## In the panel {#in-the-panel}

**Community affairs → Documents** lists everything by section, with a search and a filter by who sees it. It is for people whose
role has the **Documents** permission. To add one, press **Add a document**:

1. Choose a file: PDF, a JPEG, PNG or WebP photo, Word (`.docx`) or Excel (`.xlsx`), up to 25 MB. Or switch to **Link** and give the
   address of a paper that lives on another site.
2. Give it a name and, if you like, a section, the paper's own date and a line of description. A new section name makes a new section.
3. Choose [who sees it](#who).

A file with macros is refused, and the type is checked by the file's content, not by its name. Word and Excel files are only
downloaded, never shown in the browser.

**Sections** sets the names and the order people see. Removing a section keeps its documents: they move to **Other documents**.

## Who sees it {#who}

| Choice | Who opens it |
|---|---|
| **Everyone** | anyone with the link, with no sign-in |
| **Residents** (the default) | residents who signed in, and admins |
| **Admins** | only people with the **Documents** permission |

Before you choose **Everyone**, look through the file: minutes and contracts often have surnames, phone numbers, flat numbers and
signatures. You can take the access back at any time, and the link closes at once. A copy somebody already downloaded stays with them.

Search engines are asked not to index documents.

## The permanent link {#link}

Every document has a link of its own, `https://<your address>/documents/<code>`. Copy it from the document's menu. It stays the same
when you replace the file, rename the document or change who sees it. A residents' document opened by the link asks a guest to sign in
first and then opens.

## A new edition {#editions}

When a paper changes, open **Edit** and press **Replace**: the link now opens the new file. **File history** keeps the earlier ones for
admins, and there you can delete an earlier file for good.

**Delete** takes the document out of every list and its link stops working. The audit log keeps who added, changed or deleted what.

## Where people see them {#where}

- **In the cabinet:** the **Documents** section, with everything the person may open.
- **On the site:** a ready page at `/documents`. A guest sees the public documents, a signed-in resident sees theirs too. If your own site
  already has a page with this name, yours is shown.
- **On your own site's pages:** the lists are in the [data space](site.md#module-data) as `documents.list` (for everyone) and
  `documents.residents` (for residents), with the columns `section`, `title`, `description`, `date`, `type`, `size` (bytes) and `url`.

## Where the files are kept {#storage}

In the same store as every other private file: in your S3 bucket when [S3 storage](../backups.md#s3-storage) is on, otherwise on the
server's volume, encrypted when encryption is on. The bucket stays closed; Homelander itself serves each file after checking who may
see it. New files go to the [backups](../backups.md) by themselves.

## AI agents {#mcp}

An agent connected through [MCP](../mcp.md) adds and changes documents for residents and admins at once. Whatever everyone would see, a
document opened to everyone or a new file of a public one, waits for an admin as a [proposal](../mcp.md#proposals), and so does deleting.
The proposal has a button that opens the very file. For a big file the agent takes a one-time upload link instead of sending
the file through the conversation.
