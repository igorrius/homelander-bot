# Documents for signature

The **Signatures** module collects qualified electronic signatures (КЕП, Diia.Signature) under a PDF. An
administrator uploads the document and chooses who signs it; each signer downloads the PDF, signs it with their own
key and uploads the signature in the cabinet; the system checks every signature itself and marks the document
**Signed** when everyone has signed. It is off by default; turn it on in **Modules and integrations → Modules**.

::: info Being built
This is the first stage. Signing in the browser with a file key and a "Sign in Diia" button come later; modules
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

In the cabinet, **Signatures** lists the person's documents. The document's page has the PDF and three steps:

1. Download the PDF.
2. Sign it with Diia.Signature or any КЕП, for example in the
   [Diia signing service](https://diia.gov.ua/services/pidpisannya-dokumentiv). Keep the signature as a separate
   `.p7s` file, or one file with the document inside.
3. Upload the `.p7s` file.

## The check {#check}

The system checks each signature itself, with the state trusted list of qualified providers:

- the signature is for **this** PDF, byte for byte;
- the certificate is qualified, valid at signing time and not revoked;
- the taxpayer number in the certificate belongs to the signer (see [Identity](#identity)).

A signature that fails is **Rejected** with the reason in words (another document, not qualified, revoked, another
person…), and the signer may upload a new one. When a provider's servers do not answer, the check is repeated every
15 minutes for a day before it gives up.

## Identity {#identity}

The certificate names its holder by taxpayer number (РНОКПП). The system never stores the number itself, only a
keyed hash of it. A person's **first** signature waits for an administrator: the page shows the certificate's name
and the person's name, and **Confirm** binds that certificate holder to the person. Every later signature of theirs
is matched automatically; a certificate bound to someone else is rejected. Nobody can confirm their own signature.
**Forget identity** on the person removes the binding.

## The signed set {#bundle}

When everyone has signed, the document is **Signed** and its creator and signers hear about it. **Download set**
gives a ZIP with the PDF, every signature (`document.pdf.N.p7s`) and the verification report. A document may be
**Cancelled** at any time before that; checks still waiting are then rejected.

## Personal data {#privacy}

The module records the certificate's name, the hash of the taxpayer number and the signature files, for the purpose
**Qualified signatures**. Erasing a person removes their identity binding; documents and signatures stay as the record
of what was signed.
