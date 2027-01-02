package domain_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// halves is a JPEG with a red left half and a blue right one, and the EXIF orientation when turn is not 0.
func halves(t *testing.T, w, h, turn int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{R: 255, A: 255}
			if x >= w/2 {
				c = color.RGBA{B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	if turn == 0 {
		return b.Bytes()
	}
	exif := append([]byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00"), byte(turn), 0, 0, 0, 0, 0, 0, 0)
	exif = append(exif, "GPS 50.45"...)
	n := len(exif) + 2
	out := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, byte(n >> 8), byte(n)}, exif...)
	return append(out, b.Bytes()[2:]...)
}

func TestShrinkPhoto(t *testing.T) {
	open := func(data []byte) image.Image {
		img, kind, err := image.Decode(bytes.NewReader(data))
		if err != nil || kind != "jpeg" {
			t.Fatalf("%s %v", kind, err)
		}
		return img
	}
	red := func(c color.Color) bool { r, _, b, _ := c.RGBA(); return r > 0xC000 && b < 0x4000 }
	// Turned a quarter clockwise: what was on the left is on top.
	small, ok := domain.ShrinkPhoto(halves(t, 3000, 2000, 6), 1280)
	if !ok || bytes.Contains(small, []byte("GPS")) {
		t.Fatal("not shrunk, or the metadata is kept")
	}
	img := open(small)
	if b := img.Bounds(); b.Dx() != 853 || b.Dy() != 1280 || !red(img.At(400, 100)) || red(img.At(400, 1200)) {
		t.Fatalf("%v, top %v, bottom %v", b, img.At(400, 100), img.At(400, 1200))
	}
	// A small one is rewritten only to drop its metadata, and is never made bigger.
	plain := halves(t, 400, 300, 0)
	if same, _ := domain.ShrinkPhoto(plain, 1280); !bytes.Equal(same, plain) {
		t.Fatal("a small photo was changed")
	}
	if clean, _ := domain.ShrinkPhoto(halves(t, 400, 300, 1), 1280); bytes.Contains(clean, []byte("GPS")) || open(clean).Bounds().Dx() != 400 {
		t.Fatal("metadata or size")
	}
	// Transparent turns white, and a very long picture keeps its width.
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3, 5000))); err != nil {
		t.Fatal(err)
	}
	small, ok = domain.ShrinkPhoto(b.Bytes(), 320)
	if r, _, _, _ := open(small).At(0, 10).RGBA(); !ok || r < 0xF000 {
		t.Fatalf("background %x", r)
	}
	if _, ok := domain.ShrinkPhoto([]byte("\xFF\xD8\xFF\xE1"), 320); ok {
		t.Fatal("a broken photo passed")
	}
}

// Photos kept in full before are replaced by small ones, in the pet and in the call; the big files go.
func TestPetPhotosShrunk(t *testing.T) {
	p := newPetEnv(t)
	noise := image.NewRGBA(image.Rect(0, 0, 2000, 1500))
	for i := range noise.Pix {
		noise.Pix[i] = byte(i * i >> 7)
	}
	var big bytes.Buffer
	p.must(jpeg.Encode(&big, noise, &jpeg.Options{Quality: 98}))
	old := func(u domain.User) int64 { // as it was kept before
		f, err := p.svc.Files.Upload(ctx, domain.FileOwnerPets, u.ID, domain.UploadFile{Name: "lara.png", Data: big.Bytes()}, nil, domain.FileUsage{})
		p.must(err)
		return f.ID
	}
	pet := p.add(p.a, domain.PetInput{Kind: "other", About: "Kesha", PhotoID: old(p.a)})
	call := p.found(p.c, domain.FoundInput{Kind: "dog", PhotoID: old(p.c)})
	if n, err := p.svc.ShrinkPhotos(ctx); err != nil || n != 0 {
		t.Fatalf("fresh ones = %d %v", n, err)
	}
	p.clock.t = p.clock.t.Add(2 * time.Hour)
	if n, err := p.svc.ShrinkPhotos(ctx); err != nil || n != 2 {
		t.Fatalf("shrunk = %d %v", n, err)
	}
	got, err := p.r.Pets.Get(ctx, pet.ID)
	p.must(err)
	c, err := p.r.PetCalls.Get(ctx, call.ID)
	p.must(err)
	for was, now := range map[int64]int64{*pet.PhotoID: *got.PhotoID, *call.PhotoID: *c.PhotoID} {
		f, data, err := p.svc.Files.Read(ctx, now)
		p.must(err)
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		p.must(err)
		if now == was || cfg.Width != 1280 || f.Size >= int64(big.Len()) || !strings.HasSuffix(f.FileName, ".jpg") || f.AttachedAt == nil {
			t.Fatalf("%d → %d: %+v %+v", was, now, cfg, f)
		}
		if _, _, err := p.svc.Files.Read(ctx, was); err == nil {
			t.Fatal("the big one is still there")
		}
	}
	// A new upload is small at once.
	f, err := p.svc.UploadPhoto(ctx, p.a.ID, domain.UploadFile{Name: "IMG.JPG", Data: big.Bytes()})
	p.must(err)
	if f.Size > int64(big.Len())/2 {
		t.Fatalf("kept %d of %d bytes", f.Size, big.Len())
	}
}

func BenchmarkShrinkPhoto12MP(b *testing.B) {
	img := image.NewYCbCr(image.Rect(0, 0, 4000, 3000), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = byte(i >> 5)
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, nil)
	b.ReportAllocs()
	for b.Loop() {
		domain.ShrinkPhoto(buf.Bytes(), 1280)
	}
}
