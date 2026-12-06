package domain

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	_ "image/gif" // decoders for the accepted icon types
	_ "image/jpeg"
	"image/png"
	"net/http"
	"slices"
	"strconv"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// SiteIcon is the community's own icon: the browser tab's icon, the logo in
// the site's and the admin panel's header and the home-screen icon. The zero
// value is the product's default icon.
type SiteIcon struct {
	// AssetID is the stored icon: a square PNG of SiteIconMaster pixels.
	AssetID int64
	// Version changes with every new icon; addresses carry it to beat caches.
	Version string
}

// Set reports whether the community has its own icon.
func (i SiteIcon) Set() bool { return i.AssetID != 0 }

const (
	// SiteIconMaster is the side of the stored icon; smaller sizes are made from it.
	SiteIconMaster = 512
	// SiteIconMin is the smallest side an uploaded picture may have.
	SiteIconMin = 64
	// siteIconMaxPixels keeps a small file that claims a huge picture from
	// taking the server's memory.
	siteIconMaxPixels = 40_000_000
	// AssetKindSiteIcon is the kind of the stored icon's asset.
	AssetKindSiteIcon = "site_icon"
)

// SiteIconSizes are the sides served: the browser tab (32), the Apple home
// screen (180, on white: iOS shows transparency as black) and the web app
// manifest (192, 512).
var SiteIconSizes = []int{32, 180, 192, 512}

// siteIconOpaque are the sizes drawn on white.
var siteIconOpaque = map[int]bool{180: true}

// iconCache keeps the sizes made from the current icon, by version and side.
type iconCache struct {
	mu sync.Mutex
	m  map[string][]byte
}

var siteIconCache = &iconCache{m: map[string][]byte{}}

func (c *iconCache) get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.m[key]
	return b, ok
}

func (c *iconCache) put(key string, b []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= 4*len(SiteIconSizes) { // only the current icon's sizes are worth keeping
		clear(c.m)
	}
	c.m[key] = b
}

// SiteIcon returns the community's icon; the zero value when it uses the default one.
func (s *CatalogService) SiteIcon(ctx context.Context) (SiteIcon, error) {
	return s.R.Site.Icon(ctx)
}

// SetSiteIcon makes a picture (PNG, JPEG, WebP or GIF, at least 64×64, up to
// 5 MB) the community's icon. A picture that is not square is centred on a
// transparent square, so nothing is cut off. Problems are reported on the
// "file" field.
func (s *CatalogService) SetSiteIcon(ctx context.Context, data []byte, actor Actor) (SiteIcon, error) {
	master, err := siteIconMaster(data)
	if err != nil {
		return SiteIcon{}, err
	}
	sum := sha256.Sum256(master)
	a := Asset{Kind: AssetKindSiteIcon, ContentType: "image/png", Data: master, SHA256: hex.EncodeToString(sum[:]), UploadedAt: s.Now()}
	if actor.UserID != nil {
		a.UploadedBy = *actor.UserID
	}
	var out SiteIcon
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cur, err := s.R.Site.Icon(ctx)
		if err != nil {
			return err
		}
		if err := s.R.Site.PutAsset(ctx, &a); err != nil {
			return err
		}
		out = SiteIcon{AssetID: a.ID, Version: a.SHA256[:12]}
		if err := s.R.Site.SaveIcon(ctx, out); err != nil {
			return err
		}
		if cur.Set() {
			if err := s.R.Site.DeleteAsset(ctx, cur.AssetID); err != nil {
				return err
			}
		}
		return s.audit(ctx, actor, ActSiteIconSet, SiteTarget, map[string]any{"version": out.Version})
	})
	return out, err
}

// SetSiteIconFromAsset makes an uploaded image (see UploadImage) the community's icon.
func (s *CatalogService) SetSiteIconFromAsset(ctx context.Context, assetID int64, actor Actor) (SiteIcon, error) {
	a, err := s.R.Site.GetAsset(ctx, assetID)
	if err != nil {
		return SiteIcon{}, err
	}
	if a.Kind == AssetKindSiteIcon {
		return SiteIcon{}, &ValidationError{Fields: map[string]string{"file": "type"}}
	}
	return s.SetSiteIcon(ctx, a.Data, actor)
}

// ResetSiteIcon goes back to the default icon.
func (s *CatalogService) ResetSiteIcon(ctx context.Context, actor Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cur, err := s.R.Site.Icon(ctx)
		if err != nil || !cur.Set() {
			return err
		}
		if err := s.R.Site.SaveIcon(ctx, SiteIcon{}); err != nil {
			return err
		}
		if err := s.R.Site.DeleteAsset(ctx, cur.AssetID); err != nil {
			return err
		}
		return s.audit(ctx, actor, ActSiteIconReset, SiteTarget, nil)
	})
}

// SiteIconPNG returns the community's icon as a PNG of one of SiteIconSizes,
// and the icon's version; ErrNotFound when it uses the default icon.
func (s *CatalogService) SiteIconPNG(ctx context.Context, size int) ([]byte, string, error) {
	if !slices.Contains(SiteIconSizes, size) {
		return nil, "", ErrNotFound
	}
	icon, err := s.R.Site.Icon(ctx)
	if err != nil {
		return nil, "", err
	}
	if !icon.Set() {
		return nil, "", ErrNotFound
	}
	key := icon.Version + "/" + strconv.Itoa(size)
	if b, ok := siteIconCache.get(key); ok {
		return b, icon.Version, nil
	}
	a, err := s.R.Site.GetAsset(ctx, icon.AssetID)
	if err != nil {
		return nil, "", err
	}
	src, _, err := image.Decode(bytes.NewReader(a.Data))
	if err != nil {
		return nil, "", err
	}
	b, err := encodePNG(scaleIcon(src, size, siteIconOpaque[size]))
	if err != nil {
		return nil, "", err
	}
	siteIconCache.put(key, b)
	return b, icon.Version, nil
}

// siteIconMaster checks an uploaded picture and draws it centred on a
// transparent SiteIconMaster square.
func siteIconMaster(data []byte) ([]byte, error) {
	bad := func(code string) error { return &ValidationError{Fields: map[string]string{"file": code}} }
	if len(data) > maxImageBytes {
		return nil, bad("size")
	}
	if !slices.Contains(dataImageTypes, http.DetectContentType(data)) {
		return nil, bad("type")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, bad("type")
	}
	if cfg.Width < SiteIconMin || cfg.Height < SiteIconMin {
		return nil, bad("too_small")
	}
	if cfg.Width*cfg.Height > siteIconMaxPixels {
		return nil, bad("size")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, bad("type")
	}
	return encodePNG(scaleIcon(src, SiteIconMaster, false))
}

// scaleIcon draws src fitted into a side×side square, centred; on white when
// opaque, else on transparency.
func scaleIcon(src image.Image, side int, opaque bool) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, side, side))
	if opaque {
		draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	}
	b := src.Bounds()
	w, h := side, side
	if b.Dx() > b.Dy() {
		h = max(1, side*b.Dy()/b.Dx())
	} else if b.Dy() > b.Dx() {
		w = max(1, side*b.Dx()/b.Dy())
	}
	x, y := (side-w)/2, (side-h)/2
	draw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, draw.Over, nil)
	return dst
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SiteIconImage returns the community's own icon at SiteIconMaster pixels
// for drawings (reports); nil when it uses the default icon or the icon
// cannot be read, so a drawing falls back to the default one.
func (s *CatalogService) SiteIconImage(ctx context.Context) image.Image {
	b, _, err := s.SiteIconPNG(ctx, SiteIconMaster)
	if err != nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	return img
}
