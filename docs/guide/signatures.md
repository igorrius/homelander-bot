# Documents for signature

The **Signatures** module collects qualified electronic signatures (КЕП, Diia.Signature) under a PDF. An
administrator uploads the document and chooses who signs it; each signer downloads the PDF, signs it with their own
key and uploads the signature in the cabinet; the system checks every signature itself and marks the document
**Signed** when everyone has signed. It is off by default; turn it on in **Modules and integrations → Modules**.

::: info Being built
Signatures can be uploaded or made in the browser with a key file. A "Sign in Diia" button comes later; modules
(board protocols, general meetings) will use the same checks.
:::

## Who does what {#roles}

**Manage documents for signature** (`signatures.manage`, in **Community work**) lets a person upload documents,
choose signers, confirm first signatures and download the signed set. It is [sensitive](people.md#sensitive): such a
person sees whose certificate signed what. Signers need no permission; they only see the documents they are asked to
sign.

## A new document {#new}

**Documents for signature → New** takes a title, an optional note, the PDF (the final text: it never changes after
upload) and the signers: people found by name, or [labels](chats.md#labels), whose active people are added at that
moment. The list is fixed when the document is created. While nobody has signed yet, people may still be added or
removed; after the first signature only removal of those who have not signed is possible.

Signers hear about the document in the bot, with a link to the cabinet.

## Signing {#signing}

In the cabinet, **Signatures** lists the person's documents. The document's page has the PDF and two ways to sign:
with **Diia or another service**, described here, or with a [key file](#key-file) right on the page. With a service:

1. Download the PDF.
2. Sign it with Diia.Signature or any КЕП, for example in the
   [Diia signing service](https://diia.gov.ua/services/pidpisannya-dokumentiv). Any format Diia offers works: its
   default XAdES gives an `.asice` archive (the document with its signature) or a separate `.xml`; CAdES gives a
   `.p7s` (alone or in an `.asics` archive); PAdES gives a signed PDF.
3. Upload the file the service gave: `.asice`, `.asics`, `.xml`, `.p7s`, or the signed PDF (a PDF with the signature
   inside, PAdES, as Vchasno and others do). An archive must hold this very PDF and nothing else to sign; a separate
   `.xml` must name the file it signs, and the system checks it against this PDF.

A signed PDF is taken only if it is **this** PDF with nothing but a signature added: the signing service writes the
signature as an update at the end of the file, and the system checks that the update changes no page's text,
pictures, size or notes. Stamps a service draws on the page **after** signing (Vchasno does) are not covered by the
signature and are ignored. Some services re-save the whole file instead; such a PDF is refused as "another document",
and the signer uploads the separate `.p7s` instead.

## Signing with a key file {#key-file}

![The opened key on the document's page](/screenshots/en/cabinet-sign-key-light.webp){.shot .phone .light-only}
![The opened key on the document's page](/screenshots/en/cabinet-sign-key-dark.webp){.shot .phone .dark-only}

Someone whose key is a file (`.jks`, `.pfx`, `.p12`, `.pk8`, `.zs2`, `Key-6.dat`), as banks, the tax service and other
providers give it, chooses **Key file** on the document's page, picks the file, enters its password and presses
**Open the key**. The page shows whose certificate it is, the provider and until when it is valid; **Sign the
document** makes the signature and sends it. If the key file has no certificate in it (often so with `Key-6.dat`),
the page asks for the certificate file too (`.cer`, `.crt` or `.p7b` from the provider's site).

**The key and its password never leave the device.** The signature is made in the browser by the same engine the
server checks signatures with, in a separate worker that the browser does not let connect anywhere; it is closed,
with the key, once the signature is sent or the page is left. The server gets a `.p7s` file and checks it like any
uploaded one.

Good to know:

- Hardware tokens and cloud keys are not files: sign with their own program or service and upload the result.
- The signature has the device's time and no qualified time-stamp (CAdES-BES). Its check right after signing covers
  the certificate's validity and revocation at that moment.
- An old browser may not be able to run the engine; the page then says so.

## The check {#check}

The system checks each signature itself, with the state trusted list of qualified providers:

- the signature is for **this** PDF, byte for byte;
- the certificate is qualified, valid at signing time and not revoked;
- the taxpayer number in the certificate belongs to the signer (see [Identity](#identity)).

A signature that fails is **Rejected** with the reason in words (another document, not qualified, revoked, another
person…), and the signer may upload a new one. When a provider's servers do not answer, the check is repeated every
15 minutes for a day before it gives up.

Whether the signer's certificate was revoked is asked first from the provider's OCSP service named in the certificate
(a short signed answer). Only when no OCSP service answers is the provider's revocation list (CRL) read: it is walked
once looking for the one certificate, without loading its entries, and its signature is checked. A certificate
revoked after a time-stamp proved the signature existed does not spoil it. When neither answers, the check is tried
again later. The certificates of the provider itself are vouched for by the trusted list.

The signature engine starts on the first check and stops after 10 minutes without checks, giving its memory back.
Revocation lists and the trusted list are kept as files in `kep-cache` next to the documents folder and reused until
the provider's next update: a large provider's full list (Vchasno's is about 18 MB) is downloaded about once a week,
its small update list every couple of hours. The server needs outbound internet access to the providers' addresses
named in the certificates.

### КЕП or УЕП {#kind}

Next to every signature the system shows its kind, read from the certificate:

- **QES (КЕП)**: a qualified signature. The certificate says the key is on a secure device: Diia.Signature, a hardware
  token, a provider's protected storage. By law it equals a handwritten signature.
- **AdES (УЕП)**: an advanced signature on a qualified certificate. The key is not on a secure device, usually a file.

Both are accepted; whether a УЕП is enough for a particular document is for the community to decide. The page for
signing with a key file shows the kind before the person signs.

## Identity {#identity}

The certificate names its holder by taxpayer number (РНОКПП). The system never stores the number itself, only a
keyed hash of it. A person's **first** signature waits for an administrator: the page shows the certificate's name
and the person's name, and **Confirm** binds that certificate holder to the person. Every later signature of theirs
is matched automatically; a certificate bound to someone else is rejected. Nobody can confirm their own signature.
**Forget identity** on the person removes the binding.

## The signed set {#bundle}

When everyone has signed, the document is **Signed** and its creator and signers hear about it. **Download set**
gives a ZIP with the PDF, every signature as it was uploaded (`document.pdf.N.p7s` or `.xml`, `signed.N.pdf` for a
signed PDF, `signed.N.asice` or `.asics` for an archive) and the verification report. A document may be **Cancelled** at any time before that; checks still waiting are then rejected.

## Copy with stamps {#copy}

**Copy with stamps** (on the document's page once someone has signed) opens a PDF for reading and printing: every
page of the document gets a thin line at the bottom ("Signed with QES: 2 of 3", or "Signed electronically" when some are УЕП; the document's number, a short hash and
the page number), and a **verification sheet** follows the last page with one stamp per valid signature: the name
and the taxpayer number (РНОКПП, in full, as a paper stamp shows it) from the certificate, the provider, the
certificate number, the time from the qualified time-stamp, the format and when it was checked. The stamps look the
same whatever the person signed with (Diia, Vchasno, a key file).

The copy is not a signature itself: the original PDF and the signature files in the set are what count, and anyone
can check them without Homelander, for example at [czo.gov.ua/verify](https://czo.gov.ua/verify). The taxpayer
number is read from the signature files each time the copy is made (it is never stored), the copy is never cached,
and every copy made is recorded in the action log.

## Personal data {#privacy}

The module records the certificate's name, the hash of the taxpayer number and the signature files, for the purpose
**Qualified signatures**. Erasing a person removes their identity binding; documents and signatures stay as the record
of what was signed.
