-- Simple pages (module "pages"): Markdown pages in our own design, each with
-- drafts and numbered editions; at most one edition of a page is published.

CREATE TABLE simple_pages (
    id         INTEGER PRIMARY KEY,
    slug       TEXT NOT NULL UNIQUE, -- frozen after first publish; stays taken after a soft delete
    visibility TEXT NOT NULL CHECK (visibility IN ('public', 'residents', 'admins')),
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT
) STRICT;

CREATE TABLE simple_page_versions (
    id             INTEGER PRIMARY KEY,
    page_id        INTEGER NOT NULL REFERENCES simple_pages(id),
    status         TEXT NOT NULL CHECK (status IN ('draft', 'published', 'archived')),
    edition        INTEGER,                 -- given on first publish, kept on republish
    title          TEXT NOT NULL,           -- JSON {"uk": "...", "en": "..."}
    body           TEXT NOT NULL,           -- JSON of Markdown sources per locale
    note           TEXT NOT NULL DEFAULT '',
    created_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_via    TEXT NOT NULL DEFAULT '',
    updated_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    published_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    published_at   TEXT,                    -- first publication
    publish_locale TEXT NOT NULL DEFAULT '', -- the default locale at first publication
    UNIQUE (page_id, edition)
) STRICT;
CREATE UNIQUE INDEX simple_page_versions_one_published
    ON simple_page_versions(page_id) WHERE status = 'published';
CREATE INDEX simple_page_versions_page ON simple_page_versions(page_id, id);
