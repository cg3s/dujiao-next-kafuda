package contract

import (
	"time"

	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type AttachmentStore interface {
	AddAttachments(ticketID, messageSeq, noteID uint, images []domain.Attachment) error
	MessageImages(ticketID, firstSeq, lastSeq uint) (map[uint][]domain.AttachmentInfo, error)
	NoteImages(ticketID uint) (map[uint][]domain.AttachmentInfo, error)
	Attachment(ticketID, attachmentID uint, staff bool) (*domain.Attachment, error)
	PurgeClosedImages(site string, cutoff time.Time) error
}
