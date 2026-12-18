Synthetic PAdES samples for `pades_test.go`, made by `gen.py` (OpenSSL 3 `cms -sign -cades`, a throwaway
self-signed P-256 key that is not kept): `document.pdf` and incremental updates of it signed the way pyHanko and
Вчасно sign (an invisible `/FT /Sig` widget, `/SubFilter /ETSI.CAdES.detached`).

- `signed.pdf`: only the signature added: must be taken as a signature of `document.pdf`.
- `signed-changed-text.pdf`: the update also swaps the page's content stream.
- `signed-extra-note.pdf`: the update also adds a FreeText annotation over the page.
- `signed-other.pdf`: a signature of another document.
