Test keys only; nothing real is signed with them.

- `test-diia.p12`: UAPKI's public test container (`library/test/data`), DSTU 4145 keys without certificates, password
  `testpassword`. Its certificates (expired in 2024) are in `internal/kep/testdata/certs`.
- `ecdsa-with-cert.p12`: made with OpenSSL for these tests, a P-256 key with a certificate of an invented CA and an
  invented person, password `тест123`.
