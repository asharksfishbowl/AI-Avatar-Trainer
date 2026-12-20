package learning

import (
	"fmt"
	"strings"
	"time"
)

// Chapter progress statuses.
const (
	ProgressNotStarted = "not_started"
	ProgressInProgress = "in_progress"
	ProgressCompleted  = "completed"
	ProgressPassed     = "passed"
	ProgressRetry      = "needs_retry"

	EnrollmentActive    = "in_progress"
	EnrollmentCompleted = "completed"
)

// Grade is what a grader returns for a checkpoint answer or role-play.
type Grade struct {
	Score    int               `json:"score"`
	Feedback string            `json:"feedback"`
	Criteria []CriterionResult `json:"criteria"`
	Grader   string            `json:"grader"`
}

// Enroll starts (or resumes) a user's run through a course. Preview runs are
// admin test drives and are kept out of reports.
func (db *DB) Enroll(course *Course, user *User, track string, preview bool) (*Enrollment, error) {
	learner := user.Learner()
	learner.Name = strings.TrimSpace(learner.Name)
	learner.Email = strings.ToLower(strings.TrimSpace(learner.Email))
	learner.EmployeeID = strings.TrimSpace(learner.EmployeeID)
	if learner.Name == "" || learner.Email == "" || !strings.Contains(learner.Email, "@") {
		return nil, fmt.Errorf("your name and a valid email are required")
	}
	if len(course.Tracks) > 0 {
		if track == "" {
			track = course.Tracks[0].ID
		}
		if !course.HasTrack(track) {
			return nil, fmt.Errorf("unknown track %q", track)
		}
	} else {
		track = ""
	}
	chapters := course.VisibleChapters(track)
	if len(chapters) == 0 {
		return nil, fmt.Errorf("this course has no chapters yet")
	}

	for _, e := range db.UserEnrollments(user.ID) {
		if e.CourseID == course.ID && e.Status == EnrollmentActive && e.Track == track && e.Preview == preview {
			return e, nil
		}
	}

	now := time.Now().UTC()
	e := &Enrollment{
		ID:            NewID("enr_"),
		OrgID:         course.OrgID,
		CourseID:      course.ID,
		CourseTitle:   course.Title,
		CourseVersion: course.Version,
		UserID:        user.ID,
		Learner:       learner,
		Preview:       preview,
		Track:         track,
		Status:        EnrollmentActive,
		Current:       chapters[0].ID,
		Progress:      map[string]*ChapterProgress{},
		StartedAt:     now,
		UpdatedAt:     now,
		Events:        []Event{{At: now, Type: "enrolled", Detail: fmt.Sprintf("%s <%s> started version %d", learner.Name, learner.Email, course.Version)}},
	}
	for _, ch := range chapters {
		e.Progress[ch.ID] = &ChapterProgress{Status: ProgressNotStarted}
	}
	return db.insertEnrollment(e)
}

// OpenChapter moves the learner to a chapter they have unlocked.
func (db *DB) OpenChapter(course *Course, enrollmentID, chapterID string) (*Enrollment, error) {
	return db.UpdateEnrollment(enrollmentID, func(e *Enrollment) error {
		if err := requireUnlocked(course, e, chapterID); err != nil {
			return err
		}
		p := e.progress(chapterID)
		if p.Status == ProgressNotStarted {
			p.Status = ProgressInProgress
			e.log("chapter_started", chapterID, "")
		}
		e.Current = chapterID
		return nil
	})
}

// CompleteLesson records that a lesson chapter was watched to the end.
func (db *DB) CompleteLesson(course *Course, enrollmentID, chapterID string) (*Enrollment, error) {
	ch, ok := course.Chapter(chapterID)
	if !ok {
		return nil, ErrNotFound
	}
	if ch.Kind != KindLesson {
		return nil, fmt.Errorf("%q is graded; submit an answer instead", ch.Title)
	}
	return db.UpdateEnrollment(enrollmentID, func(e *Enrollment) error {
		if err := requireUnlocked(course, e, chapterID); err != nil {
			return err
		}
		p := e.progress(chapterID)
		if p.Status != ProgressCompleted {
			now := time.Now().UTC()
			p.Status = ProgressCompleted
			p.CompletedAt = &now
			e.log("lesson_completed", chapterID, ch.Title)
		}
		e.advance(course)
		return nil
	})
}

// RecordAttempt stores a graded attempt and advances on a pass.
func (db *DB) RecordAttempt(course *Course, enrollmentID, chapterID string, a Attempt) (*Enrollment, *Attempt, error) {
	ch, ok := course.Chapter(chapterID)
	if !ok {
		return nil, nil, ErrNotFound
	}
	if !ch.Graded() {
		return nil, nil, fmt.Errorf("%q is not graded", ch.Title)
	}
	a.At = time.Now().UTC()
	a.Passed = a.Score >= ch.PassMark(course)
	var saved Attempt
	e, err := db.UpdateEnrollment(enrollmentID, func(e *Enrollment) error {
		if err := requireUnlocked(course, e, chapterID); err != nil {
			return err
		}
		p := e.progress(chapterID)
		p.Attempts = append(p.Attempts, a)
		if a.Score > p.BestScore {
			p.BestScore = a.Score
		}
		if a.Passed {
			if p.Status != ProgressPassed {
				now := time.Now().UTC()
				p.CompletedAt = &now
			}
			p.Status = ProgressPassed
		} else if p.Status != ProgressPassed {
			p.Status = ProgressRetry
		}
		verdict := "not yet"
		if a.Passed {
			verdict = "passed"
		}
		e.log(ch.Kind+"_attempt", chapterID, fmt.Sprintf("score %d (%s, %s)", a.Score, verdict, a.Grader))
		if a.Passed {
			e.advance(course)
		}
		saved = a
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return e, &saved, nil
}

// Note appends a free-form audit event (e.g. a question asked).
func (db *DB) Note(enrollmentID, typ, chapterID, detail string) {
	_, _ = db.UpdateEnrollment(enrollmentID, func(e *Enrollment) error {
		e.log(typ, chapterID, detail)
		return nil
	})
}

func (e *Enrollment) progress(chapterID string) *ChapterProgress {
	if e.Progress == nil {
		e.Progress = map[string]*ChapterProgress{}
	}
	p, ok := e.Progress[chapterID]
	if !ok {
		p = &ChapterProgress{Status: ProgressNotStarted}
		e.Progress[chapterID] = p
	}
	return p
}

func (e *Enrollment) log(typ, chapterID, detail string) {
	e.Events = append(e.Events, Event{At: time.Now().UTC(), Type: typ, ChapterID: chapterID, Detail: detail})
}

// Done reports whether a chapter no longer blocks the learner.
func (p *ChapterProgress) Done() bool {
	return p != nil && (p.Status == ProgressCompleted || p.Status == ProgressPassed)
}

// requireUnlocked enforces in-order progress: every earlier chapter must be done.
func requireUnlocked(course *Course, e *Enrollment, chapterID string) error {
	if e.Status == EnrollmentCompleted {
		return nil
	}
	for _, ch := range course.VisibleChapters(e.Track) {
		if ch.ID == chapterID {
			return nil
		}
		if !e.Progress[ch.ID].Done() {
			return fmt.Errorf("finish %q first", ch.Title)
		}
	}
	return fmt.Errorf("chapter %q is not part of this course track", chapterID)
}

// advance moves Current to the next unfinished chapter, completing the
// enrollment (score + certificate) when none remain.
func (e *Enrollment) advance(course *Course) {
	chapters := course.VisibleChapters(e.Track)
	for _, ch := range chapters {
		if !e.Progress[ch.ID].Done() {
			e.Current = ch.ID
			return
		}
	}
	total, graded := 0, 0
	for _, ch := range chapters {
		if ch.Graded() {
			total += e.Progress[ch.ID].BestScore
			graded++
		}
	}
	e.Score = 100
	if graded > 0 {
		e.Score = total / graded
	}
	if e.Status != EnrollmentCompleted {
		now := time.Now().UTC()
		e.Status = EnrollmentCompleted
		e.CompletedAt = &now
		e.CertificateID = certificateID(e.ID, now)
		e.log("course_completed", "", fmt.Sprintf("final score %d, certificate %s", e.Score, e.CertificateID))
	}
}

func certificateID(enrollmentID string, at time.Time) string {
	suffix := strings.ToUpper(strings.TrimPrefix(enrollmentID, "enr_"))
	if len(suffix) > 8 {
		suffix = suffix[:8]
	}
	return fmt.Sprintf("CERT-%s-%s", at.Format("20060102"), suffix)
}
