import re,subprocess,sys
def pdf_doc(text):
    objs=[]
    content=("BT /F1 18 Tf 72 720 Td (%s) Tj ET"%text).encode()
    objs.append(b"<< /Type /Catalog /Pages 2 0 R >>")
    objs.append(b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
    objs.append(b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
    objs.append(b"<< /Length %d >>\nstream\n"%len(content)+content+b"\nendstream")
    objs.append(b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
    out=b"%PDF-1.7\n%\xe2\xe3\xcf\xd3\n"; offs=[]
    for i,o in enumerate(objs,1):
        offs.append(len(out)); out+=b"%d 0 obj\n"%i+o+b"\nendobj\n"
    x=len(out)
    out+=b"xref\n0 %d\n0000000000 65535 f \n"%(len(objs)+1)
    for o in offs: out+=b"%010d 00000 n \n"%o
    out+=b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n"%(len(objs)+1,x)
    return out, x
def sign(doc, prev, page_override=None, extra_annot=False):
    base=len(doc); upd=b""; offs={}
    def add(n,body):
        nonlocal upd
        offs[n]=base+len(upd); upd+=b"%d 0 obj\n"%n+body+b"\nendobj\n"
    add(1,b"<< /Type /Catalog /Pages 2 0 R /AcroForm 7 0 R >>")
    annots=b"[6 0 R 9 0 R]" if extra_annot else b"[6 0 R]"
    contents=b"10 0 R" if page_override else b"4 0 R"
    add(3,b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents "+contents+b" /Annots "+annots+b" >>")
    add(6,b"<< /Type /Annot /Subtype /Widget /FT /Sig /T (Signature1) /F 132 /Rect [0 0 0 0] /P 3 0 R /V 8 0 R >>")
    add(7,b"<< /Fields [6 0 R] /SigFlags 3 >>")
    ph=b"0"*16384
    add(8,b"<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /ETSI.CAdES.detached /ByteRange [0 ########## ########## ##########] /Contents <"+ph+b"> /M (D:20261218120000Z) >>")
    if extra_annot:
        add(9,b"<< /Type /Annot /Subtype /FreeText /Rect [72 600 400 640] /Contents (Paid in full) /DA (/Helv 12 Tf 0 g) >>")
    if page_override:
        c=("BT /F1 18 Tf 72 720 Td (%s) Tj ET"%page_override).encode()
        add(10,b"<< /Length %d >>\nstream\n"%len(c)+c+b"\nendstream")
    x=base+len(upd)
    nums=sorted(offs)
    upd+=b"xref\n0 1\n0000000000 65535 f \n"
    for n in nums: upd+=b"%d 1\n%010d 00000 n \n"%(n,offs[n])
    upd+=b"trailer\n<< /Size %d /Root 1 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n"%(max(nums)+1,prev,x)
    full=doc+upd
    i=full.index(b"/Contents <"+ph[:10])+len(b"/Contents ")
    b=i; c=i+len(ph)+2; d=len(full)-c
    br=b"0 %010d %010d %010d"%(b,c,d)
    full=full.replace(b"0 ########## ########## ##########",br)
    signed=full[:b]+full[c:]
    open("tosign.bin","wb").write(signed)
    subprocess.check_call(["openssl","cms","-sign","-binary","-in","tosign.bin","-signer","cert.pem","-inkey","key.pem","-outform","DER","-out","sig.der","-cades","-nosmimecap"])
    sig=open("sig.der","rb").read().hex().encode()
    full=full[:b+1]+sig+full[b+1+len(sig):]
    return full
doc,x=pdf_doc("The quick brown fox jumps over the lazy dog")
open("out/document.pdf","wb").write(doc)
open("out/signed.pdf","wb").write(sign(doc,x))
open("out/signed-changed-text.pdf","wb").write(sign(doc,x,page_override="The quick brown fox paid nothing"))
open("out/signed-extra-note.pdf","wb").write(sign(doc,x,extra_annot=True))
other,x2=pdf_doc("Another document")
open("out/signed-other.pdf","wb").write(sign(other,x2))
