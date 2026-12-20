package learning

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"
)

// CourseStats summarizes one course for admins.
type CourseStats struct {
	CourseID     string  `json:"course_id"`
	Title        string  `json:"title"`
	Status       string  `json:"status"`
	Enrolled     int     `json:"enrolled"`
	Completed    int     `json:"completed"`
	AverageScore int     `json:"average_score"`
	CreditHours  float64 `json:"credit_hours,omitempty"`
	CreditType   string  `json:"credit_type,omitempty"`
}

// Report is the admin dashboard for one org.
type Report struct {
	OrgID       string         `json:"org_id"`
	Courses     []CourseStats  `json:"courses"`
	Enrollments []ReportRow    `json:"enrollments"`
	Totals      map[string]int `json:"totals"`
}

// ReportRow is one learner's record in the completion report.
type ReportRow struct {
	EnrollmentID  string     `json:"enrollment_id"`
	CourseID      string     `json:"course_id"`
	CourseTitle   string     `json:"course_title"`
	CourseVersion int        `json:"course_version"`
	LearnerName   string     `json:"learner_name"`
	LearnerEmail  string     `json:"learner_email"`
	EmployeeID    string     `json:"employee_id,omitempty"`
	Track         string     `json:"track,omitempty"`
	Status        string     `json:"status"`
	ProgressPct   int        `json:"progress_pct"`
	Score         int        `json:"score"`
	StartedAt     time.Time  `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	CertificateID string     `json:"certificate_id,omitempty"`
}

// BuildReport aggregates courses and enrollments for an org.
func (db *DB) BuildReport(orgID string) Report {
	courses := db.ListCourses(orgID, false)
	enrollments := db.ListEnrollments(orgID, "", "")
	byCourse := map[string]*CourseStats{}
	rep := Report{OrgID: orgID, Courses: []CourseStats{}, Enrollments: []ReportRow{}, Totals: map[string]int{}}
	courseByID := map[string]*Course{}
	for _, c := range courses {
		courseByID[c.ID] = c
		byCourse[c.ID] = &CourseStats{CourseID: c.ID, Title: c.Title, Status: c.Status, CreditHours: c.CreditHours, CreditType: c.CreditType}
	}
	scoreSum := map[string]int{}
	for _, e := range enrollments {
		if e.Preview {
			continue
		}
		row := ReportRow{
			EnrollmentID:  e.ID,
			CourseID:      e.CourseID,
			CourseTitle:   e.CourseTitle,
			CourseVersion: e.CourseVersion,
			LearnerName:   e.Learner.Name,
			LearnerEmail:  e.Learner.Email,
			EmployeeID:    e.Learner.EmployeeID,
			Track:         e.Track,
			Status:        e.Status,
			Score:         e.Score,
			StartedAt:     e.StartedAt,
			CompletedAt:   e.CompletedAt,
			CertificateID: e.CertificateID,
		}
		done, total := 0, 0
		for _, p := range e.Progress {
			total++
			if p.Done() {
				done++
			}
		}
		if total > 0 {
			row.ProgressPct = done * 100 / total
		}
		rep.Enrollments = append(rep.Enrollments, row)
		if s, ok := byCourse[e.CourseID]; ok {
			s.Enrolled++
			if e.Status == EnrollmentCompleted {
				s.Completed++
				scoreSum[e.CourseID] += e.Score
			}
		}
		rep.Totals["enrollments"]++
		if e.Status == EnrollmentCompleted {
			rep.Totals["completed"]++
		}
	}
	for _, c := range courses {
		s := byCourse[c.ID]
		if s.Completed > 0 {
			s.AverageScore = scoreSum[c.ID] / s.Completed
		}
		rep.Courses = append(rep.Courses, *s)
	}
	rep.Totals["courses"] = len(courses)
	return rep
}

// WriteCSV exports the completion report for an LMS / HR system.
func (r Report) WriteCSV(w io.Writer) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"enrollment_id", "course", "course_version", "learner_name", "learner_email", "employee_id", "track", "status", "progress_pct", "score", "started_at", "completed_at", "certificate_id"})
	for _, row := range r.Enrollments {
		completed := ""
		if row.CompletedAt != nil {
			completed = row.CompletedAt.Format(time.RFC3339)
		}
		if err := cw.Write([]string{
			row.EnrollmentID, row.CourseTitle, strconv.Itoa(row.CourseVersion), row.LearnerName, row.LearnerEmail,
			row.EmployeeID, row.Track, row.Status, strconv.Itoa(row.ProgressPct), strconv.Itoa(row.Score),
			row.StartedAt.Format(time.RFC3339), completed, row.CertificateID,
		}); err != nil {
			return fmt.Errorf("csv: %w", err)
		}
	}
	cw.Flush()
	return cw.Error()
}
