package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"gorm.io/gorm"
)

func (s *Store) AddAttachments(ticketID, messageSeq, noteID uint, images []domain.Attachment) error {
	if !s.inTx || ticketID == 0 || (messageSeq == 0) == (noteID == 0) {
		return contract.ErrScope
	}
	for i := range images {
		row := &images[i]
		row.TicketID = ticketID
		row.MessageSeq = messageSeq
		row.NoteID = noteID
		row.Position = i
		if err := s.db.Create(row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) MessageImages(ticketID, firstSeq, lastSeq uint) (map[uint][]domain.AttachmentInfo, error) {
	q := s.db.Where("ticket_id = ? AND note_id = 0 AND message_seq BETWEEN ? AND ?", ticketID, firstSeq, lastSeq)
	return imageMetadata(q)
}
func (s *Store) NoteImages(ticketID uint) (map[uint][]domain.AttachmentInfo, error) {
	return imageMetadata(s.db.Where("ticket_id = ? AND note_id > 0 AND message_seq = 0", ticketID))
}

// Message and note metadata are loaded in separate queries. Neither query
// scans image bytes, even when the full note history is requested.
func imageMetadata(q *gorm.DB) (map[uint][]domain.AttachmentInfo, error) {
	var rows []domain.Attachment
	if err := q.Select("id", "mime", "size", "width", "height", "message_seq", "note_id").Order("position ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	grouped := make(map[uint][]domain.AttachmentInfo)
	for _, row := range rows {
		key := row.MessageSeq
		if row.NoteID != 0 {
			key = row.NoteID
		}
		grouped[key] = append(grouped[key], row.AttachmentInfo)
	}
	return grouped, nil
}

func (s *Store) Attachment(ticketID, attachmentID uint, staff bool) (*domain.Attachment, error) {
	q := s.db.Where("ticket_id = ? AND id = ?", ticketID, attachmentID)
	if !staff {
		q = q.Where("note_id = 0 AND message_seq > 0")
	}
	return one[domain.Attachment](q)
}

// Keep deletion batches small so an old backlog cannot monopolize SQLite's
// single writer. Read access already checks the deadline before cleanup.
func (s *Store) PurgeClosedImages(site string, cutoff time.Time) error {
	var ids []uint
	err := s.db.Model(&domain.Attachment{}).
		Joins("JOIN support_tickets t ON t.id = support_ticket_attachments.ticket_id").
		Where("t.site = ? AND t.status = ? AND t.closed_at <= ?", site, domain.StatusClosed, cutoff.UTC()).
		Order("t.closed_at ASC").Limit(16).Pluck("support_ticket_attachments.id", &ids).Error
	if err != nil || len(ids) == 0 {
		return err
	}
	return s.db.Where("id IN ?", ids).Delete(&domain.Attachment{}).Error
}
