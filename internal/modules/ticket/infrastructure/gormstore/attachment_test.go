package gormstore

import (
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/stretchr/testify/require"
)

func checkAttachments(t *testing.T, s *Store) {
	row := testTicket(71, 9)
	require.NoError(t, s.CreateTicket(&row))
	info := func(id uint) domain.Attachment {
		return domain.Attachment{AttachmentInfo: domain.AttachmentInfo{ID: id, MIME: "image/png", Size: 3, Width: 100, Height: 200}, Data: []byte{255, 0, 117}}
	}
	// Public image order follows upload order, not the random ID order.
	require.NoError(t, s.WithinTransaction(func(tx contract.Store) error {
		if err := tx.AddAttachments(row.ID, 1, 0, []domain.Attachment{info(300), info(100)}); err != nil {
			return err
		}
		return tx.AddAttachments(row.ID, 0, 1, []domain.Attachment{info(200)})
	}))
	messages, err := s.MessageImages(row.ID, 1, 1)
	require.NoError(t, err)
	require.Equal(t, []domain.AttachmentInfo{info(300).AttachmentInfo, info(100).AttachmentInfo}, messages[1])
	notes, err := s.NoteImages(row.ID)
	require.NoError(t, err)
	require.Equal(t, []domain.AttachmentInfo{info(200).AttachmentInfo}, notes[1])
	img, err := s.Attachment(row.ID, 200, false)
	require.NoError(t, err)
	require.Nil(t, img)
	img, err = s.Attachment(row.ID, 200, true)
	require.NoError(t, err)
	require.Equal(t, info(200).Data, img.Data)
	img, err = s.Attachment(row.ID+1, 200, true)
	require.NoError(t, err)
	require.Nil(t, img)
	rollback := errors.New("test rollback")
	err = s.WithinTransaction(func(tx contract.Store) error {
		if e := tx.AddAttachments(row.ID, 2, 0, []domain.Attachment{info(400)}); e != nil {
			return e
		}
		return rollback
	})
	require.ErrorIs(t, err, rollback)
	img, err = s.Attachment(row.ID, 400, true)
	require.NoError(t, err)
	require.Nil(t, img)
	now := time.Now().UTC().Truncate(time.Second)
	row.Status, row.ClosedAt = domain.StatusClosed, &now
	require.NoError(t, s.UpdateTicket(&row))
	require.NoError(t, s.PurgeClosedImages("main", now.Add(-time.Second)))
	require.NoError(t, s.PurgeClosedImages("another", now))
	img, err = s.Attachment(row.ID, 300, false)
	require.NoError(t, err)
	require.NotNil(t, img)
	require.NoError(t, s.PurgeClosedImages("main", now))
	img, err = s.Attachment(row.ID, 300, false)
	require.NoError(t, err)
	require.Nil(t, img)
}
