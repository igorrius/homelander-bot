package domain

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"path"
	"strings"
	"sync"

	"golang.org/x/image/draw"
)

// Photos people only need to recognise are kept small: enough to know an animal on a phone or a computer, quick to open,
// and without what the phone wrote into them (where the photo was taken). Documents, scans and any picture where text may
// have to be read are never shrunk: they go through FileService.Upload.

// recognisedPhotos are the owners of such photos in the file store. Their lists show small copies.
var recognisedPhotos = map[string]bool{FileOwnerPets: true}

// RecognisedPhoto reports whether a file is such a photo.
func RecognisedPhoto(f StoredFile) bool { return recognisedPhotos[f.Owner] }

const (
	// PhotoSide is the longer side of a photo as it is kept, in pixels.
	PhotoSide = 1280
	// PhotoSmallSide is the longer side of the small copy lists show.
	PhotoSmallSide = 320
	photoQuality   = 80
	// photoMaxPixels keeps a file that claims a huge picture from taking the server's memory.
	photoMaxPixels = 64_000_000
)

// photoWork lets one photo be unpacked at a time: a big one takes up to some hundred megabytes of memory.
var photoWork sync.Mutex

// ShrinkPhoto returns a picture (JPEG, PNG, WebP) as a JPEG whose longer side is at most side, upright and without
// metadata; ok is false for one that can't be read. A JPEG already like that comes back as it is.
func ShrinkPhoto(data []byte, side int) (out []byte, ok bool) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > photoMaxPixels/cfg.Height {
		return nil, false
	}
	turn, meta := 1, false
	if kind == "jpeg" {
		turn, meta = jpegMeta(data)
		if !meta && max(cfg.Width, cfg.Height) <= side {
			return data, true
		}
	}
	photoWork.Lock()
	defer photoWork.Unlock()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, upright(scaleDown(src, side), turn), &jpeg.Options{Quality: photoQuality}); err != nil {
		return nil, false
	}
	return b.Bytes(), true
}

// scaleDown draws src on white with its longer side at most side. Whole blocks of pixels are averaged first, a band of
// rows at a time, so that a big photo takes little more memory than it does unpacked.
func scaleDown(src image.Image, side int) *image.RGBA {
	b := src.Bounds()
	k := max(1, max(b.Dx(), b.Dy())/side)
	// A very narrow picture keeps at least a pixel.
	kx, ky := min(k, b.Dx()), min(k, b.Dy())
	mid := image.NewRGBA(image.Rect(0, 0, b.Dx()/kx, b.Dy()/ky))
	band := image.NewRGBA(image.Rect(0, 0, b.Dx(), ky))
	n := kx * ky
	for y := range mid.Rect.Dy() {
		draw.Draw(band, band.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(band, band.Rect, src, image.Pt(b.Min.X, b.Min.Y+y*ky), draw.Over)
		for x := range mid.Rect.Dx() {
			var sum [3]int
			for dy := range ky {
				row := band.Pix[dy*band.Stride+x*kx*4:]
				for dx := range kx {
					sum[0] += int(row[dx*4])
					sum[1] += int(row[dx*4+1])
					sum[2] += int(row[dx*4+2])
				}
			}
			p := mid.Pix[y*mid.Stride+x*4:]
			p[0], p[1], p[2], p[3] = uint8(sum[0]/n), uint8(sum[1]/n), uint8(sum[2]/n), 255 //nolint:gosec // averages of bytes
		}
	}
	w, h := mid.Rect.Dx(), mid.Rect.Dy()
	long := max(w, h)
	if long <= side {
		return mid
	}
	out := image.NewRGBA(image.Rect(0, 0, max(1, w*side/long), max(1, h*side/long)))
	draw.ApproxBiLinear.Scale(out, out.Rect, mid, mid.Rect, draw.Src, nil)
	return out
}

// upright turns a picture as the EXIF orientation (1 to 8) says it was taken.
func upright(src *image.RGBA, turn int) *image.RGBA {
	if turn < 2 || turn > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if turn >= 5 {
		out = image.NewRGBA(image.Rect(0, 0, h, w))
	}
	for y := range h {
		for x := range w {
			var tx, ty int
			switch turn {
			case 2:
				tx, ty = w-1-x, y
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				tx, ty = x, h-1-y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			out.SetRGBA(tx, ty, src.RGBAAt(x, y))
		}
	}
	return out
}

// jpegMeta reads a JPEG's EXIF orientation (1 without one), and whether it carries metadata at all.
func jpegMeta(data []byte) (turn int, meta bool) {
	turn = 1
	for at := 2; at+4 <= len(data) && data[at] == 0xFF; {
		marker, size := data[at+1], int(binary.BigEndian.Uint16(data[at+2:]))
		if marker == 0xDA || size < 2 || at+2+size > len(data) {
			break
		}
		// APP1 (EXIF, XMP) to APP15 and comments; APP0 is JFIF, APP2 the colours, APP14 how they are coded.
		if marker > 0xE0 && marker <= 0xEF && marker != 0xE2 && marker != 0xEE || marker == 0xFE {
			meta = true
		}
		if seg := data[at+4 : at+2+size]; marker == 0xE1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
			if t := exifTurn(seg[6:]); t > 0 {
				turn = t
			}
		}
		at += 2 + size
	}
	return turn, meta
}

// exifTurn finds the orientation in the first directory of a TIFF block; 0 without one.
func exifTurn(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var o binary.ByteOrder = binary.BigEndian
	if t[0] == 'I' {
		o = binary.LittleEndian
	}
	dir := int64(o.Uint32(t[4:]))
	if dir+2 > int64(len(t)) {
		return 0
	}
	for i := range int64(o.Uint16(t[dir:])) {
		e := dir + 2 + i*12
		if e+12 > int64(len(t)) {
			return 0
		}
		if o.Uint16(t[e:]) == 0x0112 {
			return int(o.Uint16(t[e+8:]))
		}
	}
	return 0
}

// UploadPhoto is Upload for a photo people only need to recognise: it is kept small. One that can't be unpacked is kept
// as it came.
func (s *FileService) UploadPhoto(ctx context.Context, owner string, userID int64, in UploadFile) (StoredFile, error) {
	if t, ok := SniffDocument(in.Data); ok && strings.HasPrefix(t, "image/") && len(in.Data) <= MaxDocumentSize {
		in.Data, in.Name = keptPhoto(in.Data, in.Name)
	}
	return s.Upload(ctx, owner, userID, in, []string{FileKindImage}, FileUsage{})
}

func keptPhoto(data []byte, name string) ([]byte, string) {
	small, ok := ShrinkPhoto(data, PhotoSide)
	if !ok {
		return data, name
	}
	return small, strings.TrimSuffix(name, path.Ext(name)) + ".jpg"
}

// smallPhotos remembers the small copies made since the start, by file id: a file's bytes never change.
type smallPhotos struct {
	mu sync.Mutex
	m  map[int64][]byte
}

// smallPhotosMax is how many are remembered, some 20 KB each.
const smallPhotosMax = 300

func (s *FileService) smallPhoto(ctx context.Context, f StoredFile) ([]byte, bool) {
	s.small.mu.Lock()
	data, ok := s.small.m[f.ID]
	s.small.mu.Unlock()
	if ok {
		return data, true
	}
	_, data, err := s.Read(ctx, f.ID)
	if err != nil {
		return nil, false
	}
	if data, ok = ShrinkPhoto(data, PhotoSmallSide); !ok {
		return nil, false
	}
	s.small.mu.Lock()
	defer s.small.mu.Unlock()
	if s.small.m == nil || len(s.small.m) >= smallPhotosMax {
		s.small.m = map[int64][]byte{}
	}
	s.small.m[f.ID] = data
	return data, true
}
