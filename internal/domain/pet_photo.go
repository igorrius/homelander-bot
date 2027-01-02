package domain

import (
	"context"
	"log/slog"
	"time"
)

// petPhotoBig is the size from which a kept photo is surely not a shrunk one.
const petPhotoBig = 600 << 10

// UploadPhoto keeps a photo for a pet or a found animal being written down; nothing shows it until that is saved.
func (s *PetService) UploadPhoto(ctx context.Context, userID int64, f UploadFile) (StoredFile, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return StoredFile{}, err
	}
	return s.Files.UploadPhoto(ctx, FileOwnerPets, userID, f)
}

// ShrinkPhotos makes small copies of the photos kept in full before photos were shrunk, puts them in their place and
// deletes the big ones. It returns how many it replaced.
func (s *PetService) ShrinkPhotos(ctx context.Context) (int, error) {
	if s.Files == nil {
		return 0, nil
	}
	var big []StoredFile
	for seen := 0; ; {
		page, total, err := s.R.Files.OwnerFiles(ctx, FileOwnerPets, 200, seen)
		if err != nil {
			return 0, err
		}
		for _, f := range page {
			// A message about a fresh one may still be on its way.
			if f.Size > petPhotoBig && f.UploadedAt.Before(s.Now().Add(-time.Hour)) {
				big = append(big, f)
			}
		}
		if seen += len(page); len(page) == 0 || seen >= total {
			break
		}
	}
	n := 0
	for _, f := range big {
		if err := ctx.Err(); err != nil {
			return n, err
		}
		_, data, err := s.Files.Read(ctx, f.ID)
		if err != nil {
			return n, err
		}
		small, name := keptPhoto(data, f.FileName)
		if int64(len(small)) >= f.Size {
			continue
		}
		if err := s.replacePhoto(ctx, f, name, small); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (s *PetService) replacePhoto(ctx context.Context, old StoredFile, name string, data []byte) error {
	var by int64
	if old.UploadedBy != nil {
		by = *old.UploadedBy
	}
	f := newFile(FileOwnerPets, by, name, "image/jpeg", data, s.Now(), true)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := putFile(ctx, s.R.Files, s.Files.Store, &f, data); err != nil {
			return err
		}
		if err := s.R.Pets.ReplacePhoto(ctx, old.ID, f.ID); err != nil {
			return err
		}
		s.dropPhotos(ctx, old.ID)
		return nil
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Files.Store.Remove(f.StoredName)
		}
		return err
	}
	s.Files.Attached()
	return nil
}

// shrinkOnce replaces the photos kept in full, once after a start.
func (s *PetService) shrinkOnce(ctx context.Context, log *slog.Logger) {
	if n, err := s.ShrinkPhotos(ctx); err != nil && ctx.Err() == nil {
		log.Warn("pet photos not shrunk", "err", err)
	} else if n > 0 {
		log.Info("pet photos shrunk", "count", n)
	}
}
