package entities

import "time"

type InternshipChapter struct {
	ID    string `json:"id" binding:"required,max=64"`
	Title string `json:"title" binding:"required,max=255"`
}

type InternshipLessonInput struct {
	ID        string   `json:"id" binding:"required,max=64"`
	ChapterID string   `json:"chapter_id,omitempty" binding:"max=64"`
	Title     string   `json:"title" binding:"required,max=255"`
	Caption   string   `json:"caption,omitempty" binding:"max=5000"`
	Body      string   `json:"body,omitempty" binding:"max=30000"`
	Links     []string `json:"links" binding:"max=30,dive,max=2048,url"`
}

type InternshipResource struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind" enums:"video,pdf,document,image,subtitle"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Caption     string `json:"caption,omitempty"`
}

type InternshipLesson struct {
	InternshipLessonInput
	Resources []InternshipResource `json:"resources"`
	// Set only for the requesting intern.
	ReadAt *time.Time `json:"read_at,omitempty"`
}

type InternshipAnnouncementInput struct {
	ID    string `json:"id" binding:"required,max=64"`
	Title string `json:"title" binding:"required,max=255"`
	Body  string `json:"body" binding:"required,max=10000"`
}

type InternshipAnnouncement struct {
	InternshipAnnouncementInput
	AuthorID  uint64    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type InternshipLearning struct {
	PostingID     uint64                   `json:"posting_id"`
	Revision      uint64                   `json:"revision"`
	Chapters      []InternshipChapter      `json:"chapters"`
	Lessons       []InternshipLesson       `json:"lessons"`
	Announcements []InternshipAnnouncement `json:"announcements"`
}

type InternshipLearningInput struct {
	// Use revision zero for a new course.
	Revision      uint64                        `json:"revision"`
	Chapters      []InternshipChapter           `json:"chapters" binding:"max=50,dive"`
	Lessons       []InternshipLessonInput       `json:"lessons" binding:"max=200,dive"`
	Announcements []InternshipAnnouncementInput `json:"announcements" binding:"max=100,dive"`
}
