package domain

// Config holds a single main-store bot. Only the admin projection may leave
// the module. A new revision fences off any outstanding poll or worker lease.
type Config struct {
	ID                   uint `gorm:"primaryKey;autoIncrement:false"`
	Version              uint
	Enabled              bool
	SiteURL              string `gorm:"size:512"`
	TokenEncrypted       string `gorm:"type:text" json:"-"`
	BotID                int64
	BotUsername          string `gorm:"size:128"`
	WelcomeSet           bool
	WelcomeCN            string `gorm:"type:text"`
	WelcomeTW            string `gorm:"type:text"`
	WelcomeEN            string `gorm:"type:text"`
	NotificationsEnabled bool
	StaffEnabled         bool
	StaffSkipCreated     bool
	StaffSkipReply       bool
	StaffSkipOverdue     bool
	StaffAttachments     bool
	ActivatedAt          int64
	NextOffset           int64
	LastUpdateAt         int64
	LastSeenAt           int64
	LastError            string `gorm:"size:32"`
	Worker               string `gorm:"size:64"`
	LeaseUntil           int64
}

func (Config) TableName() string { return "shopbot_settings" }

// Fingerprints of recent public states avoid persisting order or message
// contents. A bot change or an account rebind must never inherit consent.
type Subscription struct {
	BotID     int64 `gorm:"primaryKey;autoIncrement:false;index:idx_shopbot_due"`
	ChatID    int64 `gorm:"primaryKey;autoIncrement:false"`
	UserID    uint
	Locale    string `gorm:"size:8"`
	Orders    string `gorm:"size:64"`
	Tickets   string `gorm:"size:64"`
	NextCheck int64  `gorm:"index:idx_shopbot_due"`
}

func (Subscription) TableName() string { return "shopbot_subscriptions" }

type ChatLanguage struct {
	BotID  int64  `gorm:"primaryKey;autoIncrement:false"`
	ChatID int64  `gorm:"primaryKey;autoIncrement:false"`
	Locale string `gorm:"size:8"`
}

func (ChatLanguage) TableName() string { return "shopbot_chat_languages" }
