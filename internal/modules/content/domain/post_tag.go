package domain

import (
	"github.com/dujiao-next/internal/shared/jsonmap"
	"time"
)

// PostTag 合并后保留旧 slug 作为别名，始终直接指向最终标签。
type PostTag struct {
	ID           uint         `gorm:"primaryKey" json:"id"`
	Slug         string       `gorm:"uniqueIndex;not null" json:"slug"`
	NameJSON     jsonmap.JSON `gorm:"type:json;not null" json:"name"`
	SortOrder    int          `gorm:"not null" json:"sort_order"`
	IsActive     bool         `gorm:"not null" json:"is_active"`
	MergedIntoID *uint        `gorm:"index" json:"-"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
	DeletedAt    *time.Time   `gorm:"index" json:"-"`

	PostCount int64    `gorm:"-" json:"post_count"`
	Aliases   []string `gorm:"-" json:"aliases"`
}

type PostTagLink struct {
	PostID uint `gorm:"primaryKey;autoIncrement:false;index:idx_tag_post,priority:2"`
	TagID  uint `gorm:"primaryKey;autoIncrement:false;index:idx_tag_post,priority:1"`
}
