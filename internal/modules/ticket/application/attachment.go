package application

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/domain"
)

var ErrAttachmentInvalid = errors.New("invalid ticket image")

const (
	MaxAttachments     = 3
	MaxAttachmentBytes = 5 << 20
	maxImageEdge       = 8192
	maxImagePixels     = 8 << 20
)

// ExecuteWithImages authenticates the order and conversation before reading
// the upload. The write path rechecks ownership, version and state inside
// the same transaction as the message, images and idempotency record.
func (s *Service) ExecuteWithImages(a Actor, ref Ref, op string, read func() (Command, [][]byte, error)) (Result, error) {
	x, err := s.authorize(a)
	if err != nil {
		return Result{}, err
	}
	if x.cfg.Mode == "off" || !x.cfg.AttachmentsEnabled {
		return Result{}, ErrUnavailable
	}
	switch op {
	case "create":
		if a.AdminID != 0 || (x.order == nil && !x.memberIntake().hasServices()) || (x.order != nil && len(x.available(x.order.target("order", 0))) == 0) {
			return Result{}, ErrUnavailable
		}
	case "messages", "notes":
		if op == "notes" && a.AdminID == 0 {
			return Result{}, ErrMissing
		}
		ticket, e := x.lookup(s.Store, ref)
		if e != nil {
			return Result{}, e
		}
		if op == "messages" && a.AdminID != 0 && ticket.AssigneeID != 0 && ticket.AssigneeID != a.AdminID {
			return Result{}, ErrOwner
		}
	default:
		return Result{}, ErrInvalid
	}
	cmd, images, err := read()
	if err != nil {
		return Result{}, err
	}
	if len(images) == 0 || len(images) > MaxAttachments {
		return Result{}, ErrAttachmentInvalid
	}
	for _, b := range images {
		if len(b) == 0 || len(b) > MaxAttachmentBytes {
			return Result{}, ErrAttachmentInvalid
		}
	}
	return s.execute(x, ref, op, cmd, images)
}

// Preserve pre-attachment request hashes and bind uploaded content (including
// its ordering) to the request key without hashing multipart boundaries.
func commandHash(c Command, raw [][]byte) string {
	if len(raw) == 0 {
		return digest(c)
	}
	hashes := make([][sha256.Size]byte, len(raw))
	for i, b := range raw {
		hashes[i] = sha256.Sum256(b)
	}
	return digest([]any{c, hashes})
}

func prepareImages(images [][]byte) ([]domain.Attachment, error) {
	out := make([]domain.Attachment, 0, len(images))
	for _, raw := range images {
		img, err := prepareImage(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// Enforce limits before allocating decoded pixels, then re-encode from pixels
// alone to discard EXIF, text chunks, original filenames and trailing data.
func prepareImage(raw []byte) (domain.Attachment, error) {
	var result domain.Attachment
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 ||
		cfg.Width > maxImageEdge || cfg.Height > maxImageEdge || cfg.Width*cfg.Height > maxImagePixels {
		return result, ErrAttachmentInvalid
	}
	decoded, kind, err := image.Decode(bytes.NewReader(raw))
	if err != nil || kind != format || decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height {
		return result, ErrAttachmentInvalid
	}
	var clean encodedImage
	if format == "jpeg" {
		err = jpeg.Encode(&clean, decoded, &jpeg.Options{Quality: 90})
	} else {
		err = png.Encode(&clean, decoded)
	}
	if err != nil {
		return result, ErrAttachmentInvalid
	}

	// Random identifiers avoid leaking private note activity through gaps
	// in a public sequence. Stay within JavaScript's safe integer range.
	var id uint
	for id == 0 {
		var b [8]byte
		if _, err = rand.Read(b[:]); err != nil {
			return result, err
		}
		id = uint(binary.BigEndian.Uint64(b[:]) >> 11)
	}
	result.AttachmentInfo = domain.AttachmentInfo{ID: id, MIME: "image/" + format, Size: clean.Len(), Width: cfg.Width, Height: cfg.Height}
	result.Data = clean.Bytes()
	return result, nil
}

type encodedImage struct{ bytes.Buffer }

func (w *encodedImage) Write(data []byte) (int, error) {
	if len(data) > MaxAttachmentBytes-w.Len() {
		return 0, ErrAttachmentInvalid
	}
	return w.Buffer.Write(data)
}

func (s *Service) Attachment(a Actor, ref Ref, id uint) (*domain.Attachment, error) {
	x, err := s.authorize(a)
	if err != nil {
		return nil, err
	}
	t, err := x.lookup(s.Store, ref)
	if err != nil {
		return nil, err
	}
	if imagesExpired(t, x.cfg, s.now()) {
		return nil, ErrMissing
	}
	image, err := s.Store.Attachment(t.ID, id, a.AdminID != 0)
	if err != nil {
		return nil, err
	}
	if image == nil {
		return nil, ErrMissing
	}
	return image, nil
}

func imagesExpired(t *domain.Ticket, cfg Config, now time.Time) bool {
	days := cfg.AttachmentRetentionDays
	return days > 0 && t.Status == domain.StatusClosed && t.ClosedAt != nil && !t.ClosedAt.After(now.UTC().AddDate(0, 0, -days))
}

func (s *Service) CleanupAttachments(days int) error {
	if days <= 0 {
		return nil
	}
	return s.Store.PurgeClosedImages(site, s.now().UTC().AddDate(0, 0, -days))
}
