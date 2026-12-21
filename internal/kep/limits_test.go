package kep

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"testing"
)

// deflated builds a container whose entries are compressed, so a small upload can claim to unpack to much more.
func deflated(t *testing.T, entries ...zent) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A container unpacks to a bounded size: a signature or manifest part past maxASiCMeta, a document past
// maxASiCEntry and parts that add up past maxASiCTotal are refused, however small the upload.
func TestASiCUnpackLimits(t *testing.T) {
	name, sig := "doc.pdf", []byte("<x/>")
	big := func(n int) []byte { return bytes.Repeat([]byte{' '}, n) }
	for what, b := range map[string][]byte{
		"large signature": deflated(t, zent{"mimetype", []byte(mimeASiCE)}, zent{name, xdoc},
			zent{"META-INF/signatures0.xml", big(maxASiCMeta + 1)}),
		"large manifest": deflated(t, zent{"mimetype", []byte(mimeASiCE)}, zent{name, xdoc},
			zent{"META-INF/manifest.xml", big(maxASiCMeta + 1)}, zent{"META-INF/signatures0.xml", sig}),
		"large document": deflated(t, zent{"mimetype", []byte(mimeASiCE)}, zent{name, big(maxASiCEntry + 1)},
			zent{"META-INF/signatures0.xml", sig}),
		"large in all": deflated(t, zent{"mimetype", []byte(mimeASiCE)}, zent{"META-INF/manifest.xml", big(maxASiCMeta)},
			zent{"META-INF/ASiCManifest.xml", big(maxASiCMeta)}, zent{"META-INF/signatures0.xml", big(maxASiCMeta)},
			zent{"META-INF/signatures1.xml", big(maxASiCMeta)}, zent{"META-INF/signatures2.xml", big(maxASiCMeta)},
			zent{name, xdoc}),
	} {
		if len(b) > 1<<20 {
			t.Fatalf("%s: the test container is %d bytes, not small", what, len(b))
		}
		if _, err := readASiC(b); !errors.Is(err, errXAdES) {
			t.Errorf("%s: %v", what, err)
		}
	}
	ok := deflated(t, zent{"mimetype", []byte(mimeASiCE)}, zent{name, xdoc}, zent{"META-INF/signatures0.xml", sig})
	if c, err := readASiC(ok); err != nil || !bytes.Equal(c.doc, xdoc) || !bytes.Equal(c.sig, sig) {
		t.Fatalf("a small container: %+v, %v", c, err)
	}
}

// A ByteRange whose numbers overflow when added is not a signature (and does not panic).
func TestExtractPAdESByteRangeOverflow(t *testing.T) {
	const huge = 1<<62 + 1<<61
	pdf := []byte(fmt.Sprintf("%%PDF-1.7\n<< /ByteRange [0 20 %d %d] /Contents <3000> >>\n", huge, huge))
	if _, err := extractPAdES(pdf); !errors.Is(err, errNoPAdES) {
		t.Fatalf("got %v", err)
	}
}
