-- The number a module shows on its own page's menu item (pages.badge): one for everyone who may open the page. A page
-- with no row shows none. Additive only.
CREATE TABLE module_page_badges (
    module     TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    page       TEXT    NOT NULL,
    count      INTEGER NOT NULL CHECK (count > 0),
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (module, page)
) STRICT;
