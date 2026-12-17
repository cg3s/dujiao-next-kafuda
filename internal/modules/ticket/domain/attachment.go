package domain

// AttachmentInfo is the only attachment data embedded in conversation
// responses. The original filename, upload headers and image metadata are
// never persisted.
type AttachmentInfo struct {
	ID     uint   `gorm:"primaryKey;autoIncrement:false" json:"id"`
	MIME   string `gorm:"size:16;not null" json:"mime"`
	Size   int    `gorm:"not null" json:"size"`
	Width  int    `gorm:"not null" json:"width"`
	Height int    `gorm:"not null" json:"height"`
}

// Attachment belongs to one public message or one private note, never both.
// Data contains only the re-encoded image and is loaded on authorized GETs.
type Attachment struct {
	AttachmentInfo `gorm:"embedded"`
	TicketID       uint   `gorm:"not null;uniqueIndex:uidx_st_attachment_slot" json:"-"`
	MessageSeq     uint   `gorm:"not null;uniqueIndex:uidx_st_attachment_slot" json:"-"`
	NoteID         uint   `gorm:"not null;uniqueIndex:uidx_st_attachment_slot" json:"-"`
	Position       int    `gorm:"not null;uniqueIndex:uidx_st_attachment_slot" json:"-"`
	Data           []byte `gorm:"not null" json:"-"`
}

func (Attachment) TableName() string { return "support_ticket_attachments" }
