package models

import "gorm.io/gorm"

type Album struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Title       string         `gorm:"not null" json:"title"`
	Description string         `json:"description"`
	CoverPath   string         `json:"cover_path"`
	CreatedAt   int64          `json:"created_at"`
	UpdatedAt   int64          `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
	Chapters    []Chapter      `gorm:"foreignKey:AlbumID" json:"chapters,omitempty"`
}

type Chapter struct {
	ID            uint           `gorm:"primaryKey" json:"id"`
	AlbumID       uint           `gorm:"not null;index" json:"album_id"`
	Title         string         `gorm:"not null" json:"title"`
	FilePath      string         `gorm:"not null" json:"file_path"`
	FilePathCamel string         `gorm:"-" json:"filePath"`
	Duration      int            `json:"duration"`
	SortOrder     int            `gorm:"default:0" json:"sort_order"`
	CreatedAt     int64          `json:"created_at"`
	UpdatedAt     int64          `json:"updated_at"`
	DeletedAt     gorm.DeletedAt `gorm:"index" json:"-"`
	Album         Album          `gorm:"foreignKey:AlbumID" json:"album,omitempty"`
	Progress      *PlayProgress  `gorm:"foreignKey:ChapterID" json:"progress,omitempty"`
}

type PlayProgress struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	ChapterID uint           `gorm:"not null;uniqueIndex" json:"chapter_id"`
	Progress  int            `json:"progress"`
	CreatedAt int64          `json:"created_at"`
	UpdatedAt int64          `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
	Chapter   Chapter        `gorm:"foreignKey:ChapterID" json:"chapter,omitempty"`
}

type TTSTask struct {
	ID               uint    `gorm:"primaryKey" json:"id"`
	Title            string  `gorm:"not null" json:"title"`
	Text             string  `gorm:"type:text" json:"text"`
	AlbumID          uint    `json:"album_id"`
	NewAlbum         string  `json:"new_album"`
	Speed            float64 `json:"speed"`
	Voice            string  `json:"voice"`
	Model            string  `json:"model"`
	StyleInstruction string  `gorm:"type:text" json:"style_instruction"`
	Status           string  `gorm:"default:pending" json:"status"`
	Progress         int     `gorm:"default:0" json:"progress"`
	TotalChunks      int     `json:"total_chunks"`
	ChapterID        uint    `json:"chapter_id"`
	Error            string  `json:"error"`
	Log              string  `gorm:"type:text" json:"log"`
	CreatedAt        int64   `json:"created_at"`
	UpdatedAt        int64   `json:"updated_at"`
}
