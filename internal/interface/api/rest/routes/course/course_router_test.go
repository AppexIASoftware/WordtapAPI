package course_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	courseQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/security"
	restMiddleware "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/middleware"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/course"
)

type mockCourseRepository struct {
	courses []entities.Course
}

type mockCourseReviewRepository struct {
	requests []entities.CourseReviewRequest
	courses  *mockCourseRepository
}

func (m *mockCourseReviewRepository) ListDecided(_ context.Context) ([]entities.CourseReviewRequest, error) {
	items := make([]entities.CourseReviewRequest, 0)
	for _, item := range m.requests {
		if item.Status == entities.CourseReviewStatusApproved || item.Status == entities.CourseReviewStatusRejected || item.Status == entities.CourseReviewStatusChangesRequested || item.Status == entities.CourseReviewStatusWithdrawn {
			items = append(items, item)
		}
	}
	return items, nil
}

func (m *mockCourseReviewRepository) CreateSubmission(_ context.Context, req *entities.CourseReviewRequest) error {
	for i := range m.courses.courses {
		c := &m.courses.courses[i]
		if c.ID == req.CourseID && c.CreatedBy != nil && *c.CreatedBy == req.InstructorID && (c.Status == entities.ContentStatusDraft || c.Status == entities.ContentStatusPublished) {
			c.Status = entities.ContentStatusInReview
			m.requests = append(m.requests, *req)
			return nil
		}
	}
	return errors.New("course is unavailable for submission")
}
func (m *mockCourseReviewRepository) UpdatePublishedAndSubmit(ctx context.Context, course *entities.Course, req *entities.CourseReviewRequest) error {
	for i := range m.courses.courses {
		current := &m.courses.courses[i]
		if current.ID == course.ID && current.CreatedBy != nil && *current.CreatedBy == req.InstructorID && current.Status == entities.ContentStatusPublished {
			m.courses.courses[i] = *course
			m.requests = append(m.requests, *req)
			return nil
		}
	}
	return errors.New("course is unavailable for submission")
}
func (m *mockCourseReviewRepository) ListPending(context.Context) ([]entities.CourseReviewRequest, error) {
	var out []entities.CourseReviewRequest
	for _, r := range m.requests {
		if r.Status == entities.CourseReviewStatusPending {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *mockCourseReviewRepository) Decide(_ context.Context, id, admin string, status entities.CourseReviewStatus, notes *string) (*entities.CourseReviewRequest, error) {
	for i := range m.requests {
		r := &m.requests[i]
		if r.ID != id || r.Status != entities.CourseReviewStatusPending {
			return nil, errors.New("review request is not pending")
		}
		now := time.Now()
		r.Status = status
		r.ReviewerAdminID = &admin
		r.FeedbackNotes = notes
		r.ReviewedAt = &now
		for j := range m.courses.courses {
			c := &m.courses.courses[j]
			if c.ID == r.CourseID && c.Status == entities.ContentStatusInReview {
				if status == entities.CourseReviewStatusApproved {
					c.Status = entities.ContentStatusPublished
				} else {
					c.Status = entities.ContentStatusDraft
				}
				return r, nil
			}
		}
	}
	return nil, errors.New("review request not found")
}
func (m *mockCourseReviewRepository) Withdraw(_ context.Context, id, instructorID string) (*entities.CourseReviewRequest, error) {
	for i := range m.requests {
		r := &m.requests[i]
		if (r.ID == id || r.CourseID == id) && r.InstructorID == instructorID {
			now := time.Now()
			r.Status = entities.CourseReviewStatusWithdrawn
			r.ReviewedAt = &now
			for j := range m.courses.courses {
				c := &m.courses.courses[j]
				if c.ID == r.CourseID {
					c.Status = entities.ContentStatusDraft
					return r, nil
				}
			}
			return r, nil
		}
	}
	return nil, errors.New("review request not found")
}
func (m *mockCourseReviewRepository) ListByInstructor(_ context.Context, id string) ([]entities.CourseReviewRequest, error) {
	var out []entities.CourseReviewRequest
	for _, r := range m.requests {
		if r.InstructorID == id {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *mockCourseRepository) Create(ctx context.Context, c *entities.Course) error {
	m.courses = append(m.courses, *c)
	return nil
}

func (m *mockCourseRepository) FindByAuthor(ctx context.Context, authorID string) ([]entities.Course, error) {
	var result []entities.Course
	for _, c := range m.courses {
		if c.CreatedBy != nil && *c.CreatedBy == authorID {
			result = append(result, c)
		}
	}
	return result, nil
}

func (m *mockCourseRepository) FindPublished(ctx context.Context) ([]entities.Course, error) {
	var published []entities.Course
	for _, c := range m.courses {
		owner := c.OwnerType
		if owner == "" {
			owner = entities.OwnerTypePlatform
		}
		if c.Status == entities.ContentStatusPublished && owner == entities.OwnerTypePlatform {
			published = append(published, c)
		}
	}
	return published, nil
}

func (m *mockCourseRepository) FindAll(ctx context.Context) ([]entities.Course, error) {
	return m.courses, nil
}
func (m *mockCourseRepository) FindAllByStatus(_ context.Context, status entities.ContentStatus, ownerType entities.OwnerType) ([]entities.Course, error) {
	var result []entities.Course
	all, _ := m.FindAll(context.Background())
	for _, c := range all {
		owner := c.OwnerType
		if owner == "" {
			owner = entities.OwnerTypePlatform
		}
		if c.Status == status && (ownerType == "" || owner == ownerType) {
			result = append(result, c)
		}
	}
	return result, nil
}

func (m *mockCourseRepository) NextSortOrder(_ context.Context, ownerType entities.OwnerType, accessTier entities.AccessTier, authorID string) (int, error) {
	maxOrder := 0
	for _, c := range m.courses {
		if c.OwnerType != ownerType || c.AccessTier != accessTier {
			continue
		}
		if ownerType == entities.OwnerTypeTeacher && authorID != "" && (c.CreatedBy == nil || *c.CreatedBy != authorID) {
			continue
		}
		if c.SortOrder > maxOrder {
			maxOrder = c.SortOrder
		}
	}
	return maxOrder + 10, nil
}

func (m *mockCourseRepository) UpdateSortOrders(_ context.Context, updates []repositories.CourseSortOrderUpdate) error {
	for _, update := range updates {
		for i := range m.courses {
			if m.courses[i].ID == update.ID {
				m.courses[i].SortOrder = update.SortOrder
			}
		}
	}
	return nil
}

func (m *mockCourseRepository) FindByID(ctx context.Context, id string) (*entities.Course, error) {
	for _, c := range m.courses {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, errors.New("record not found")
}

func (m *mockCourseRepository) Update(ctx context.Context, c *entities.Course) error {
	for i, existing := range m.courses {
		if existing.ID == c.ID {
			m.courses[i] = *c
			return nil
		}
	}
	return errors.New("record not found")
}

func (m *mockCourseRepository) Delete(ctx context.Context, id string) error {
	for i, existing := range m.courses {
		if existing.ID == id {
			m.courses = append(m.courses[:i], m.courses[i+1:]...)
			return nil
		}
	}
	return errors.New("record not found")
}

func setupTestServer() (*echo.Echo, *security.JWTService, *mockCourseRepository, *mockCourseReviewRepository) {
	e := echo.New()
	jwtSvc := security.NewJWTService("test-secret-key-32-bytes-minimum!", 15*time.Minute, time.Hour)
	repo := &mockCourseRepository{}
	reviewRepo := &mockCourseReviewRepository{courses: repo}

	createCmd := courseCmd.NewCreateCourseHandler(repo)
	updateCmd := courseCmd.NewUpdateCourseHandler(repo, reviewRepo)
	deleteCmd := courseCmd.NewDeleteCourseHandler(repo)
	submitCmd := courseCmd.NewSubmitCourseReviewHandler(repo, reviewRepo)
	withdrawCmd := courseCmd.NewWithdrawCourseReviewHandler(reviewRepo)
	reviewCmd := courseCmd.NewReviewCourseHandler(reviewRepo)
	pendingQuery := courseQuery.NewListCourseReviewsHandler(reviewRepo)
	historyQuery := courseQuery.NewListTeacherCourseReviewsHandler(reviewRepo)
	listQuery := courseQuery.NewListTeacherCoursesHandler(repo)
	listPublishedQuery := courseQuery.NewListPublishedCoursesHandler(repo)
	listAdminQuery := courseQuery.NewListAdminCoursesHandler(repo)
	getQuery := courseQuery.NewGetCourseDetailHandler(repo)

	router := course.NewCourseRouter(createCmd, updateCmd, deleteCmd, listQuery, listPublishedQuery, listAdminQuery, getQuery)

	authRequired := restMiddleware.RequireAuth(jwtSvc)
	catalogRoles := restMiddleware.RequireRole(entities.RoleAdmin, entities.RoleModerator, entities.RoleStudent)
	studentOrStaff := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin, entities.RoleModerator, entities.RoleStudent)
	staffRoles := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin, entities.RoleModerator)
	instructorOrAdmin := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin)
	adminOrMod := restMiddleware.RequireRole(entities.RoleAdmin, entities.RoleModerator)

	v1 := e.Group("/api/v1")
	router.RegisterRoutes(v1, authRequired, catalogRoles, studentOrStaff, staffRoles, instructorOrAdmin, adminOrMod)
	reviewRouter := course.NewCourseReviewRouter(submitCmd, withdrawCmd, reviewCmd, pendingQuery, historyQuery, courseQuery.NewListReviewHistoryHandler(reviewRepo))
	reviewRouter.RegisterRoutes(v1, authRequired, instructorOrAdmin, adminOrMod)

	return e, jwtSvc, repo, reviewRepo
}

func TestCourseRoutesRBAC(t *testing.T) {
	e, jwtSvc, repo, _ := setupTestServer()

	teacherToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
		ID:         "teacher-123",
		Email:      "teacher@wordtap.app",
		Role:       entities.RoleInstructor,
		AccessTier: entities.AccessTierCourse,
	})

	otherTeacherToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
		ID:         "teacher-999",
		Email:      "other@wordtap.app",
		Role:       entities.RoleInstructor,
		AccessTier: entities.AccessTierCourse,
	})

	studentToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
		ID:         "student-456",
		Email:      "student@wordtap.app",
		Role:       entities.RoleStudent,
		AccessTier: entities.AccessTierFree,
	})

	var createdID string

	t.Run("student cannot create course (403 Forbidden)", func(t *testing.T) {
		body := `{"title":"Curso Prohibido"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+studentToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected status 403 Forbidden, got %d", rec.Code)
		}
	})

	t.Run("teacher can create course (201 Created)", func(t *testing.T) {
		body := `{"title":"Curso Permitido","level":"A1","access_tier":"course","price_cents":2000}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201 Created, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var created entities.Course
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		createdID = created.ID
		if created.Title != "Curso Permitido" {
			t.Errorf("expected title 'Curso Permitido', got '%s'", created.Title)
		}
		if created.Status != entities.ContentStatusDraft {
			t.Errorf("expected status 'draft', got '%s'", created.Status)
		}
	})

	t.Run("moderator can create platform course (201 Created)", func(t *testing.T) {
		modToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:         "mod-101",
			Email:      "mod@wordtap.app",
			Role:       entities.RoleModerator,
			AccessTier: entities.AccessTierFree,
		})
		body := `{"title":"Curso Oficial Moderador","level":"B1","access_tier":"free"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+modToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201 Created, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var created entities.Course
		if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if created.OwnerType != entities.OwnerTypePlatform {
			t.Errorf("expected owner_type %q, got %q", entities.OwnerTypePlatform, created.OwnerType)
		}
	})

	t.Run("get course detail (200 OK)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/courses/"+createdID, nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200 OK, got %d", rec.Code)
		}
	})

	t.Run("other teacher cannot edit course (400 Bad Request / Forbidden)", func(t *testing.T) {
		body := `{"title":"Intento de hack"}`
		req := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+createdID, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+otherTeacherToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for forbidden author edit, got %d", rec.Code)
		}
	})

	t.Run("author can update course (200 OK)", func(t *testing.T) {
		body := `{"title":"Curso Actualizado","level":"A2"}`
		req := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+createdID, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200 OK, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		if len(repo.courses) > 0 && repo.courses[0].Title != "Curso Actualizado" {
			t.Errorf("expected updated title, got %s", repo.courses[0].Title)
		}
	})

	t.Run("admin creates platform course and teacher cannot edit it", func(t *testing.T) {
		adminToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:         "admin-root",
			Email:      "admin@wordtap.app",
			Role:       entities.RoleAdmin,
			AccessTier: entities.AccessTierCourse,
		})

		body := `{"title":"Curso de Plataforma","level":"B1"}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses", bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201 Created, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var platformCourse entities.Course
		if err := json.Unmarshal(rec.Body.Bytes(), &platformCourse); err != nil {
			t.Fatalf("failed to decode platform course: %v", err)
		}
		if platformCourse.OwnerType != entities.OwnerTypePlatform {
			t.Errorf("expected platform ownership, got '%s'", platformCourse.OwnerType)
		}

		teacherReq := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+platformCourse.ID, bytes.NewBufferString(`{"title":"Intento de docente"}`))
		teacherReq.Header.Set("Authorization", "Bearer "+teacherToken)
		teacherReq.Header.Set("Content-Type", "application/json")
		teacherRec := httptest.NewRecorder()
		e.ServeHTTP(teacherRec, teacherReq)

		if teacherRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when a teacher edits a platform course, got %d", teacherRec.Code)
		}

		adminReq := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+platformCourse.ID, bytes.NewBufferString(`{"title":"Curso de Plataforma Actualizado"}`))
		adminReq.Header.Set("Authorization", "Bearer "+adminToken)
		adminReq.Header.Set("Content-Type", "application/json")
		adminRec := httptest.NewRecorder()
		e.ServeHTTP(adminRec, adminReq)

		if adminRec.Code != http.StatusOK {
			t.Fatalf("expected 200 when an admin edits a platform course, got %d. Body: %s", adminRec.Code, adminRec.Body.String())
		}

		teacherTierReq := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+createdID, bytes.NewBufferString(`{"access_tier":"subscription"}`))
		teacherTierReq.Header.Set("Authorization", "Bearer "+teacherToken)
		teacherTierReq.Header.Set("Content-Type", "application/json")
		teacherTierRec := httptest.NewRecorder()
		e.ServeHTTP(teacherTierRec, teacherTierReq)
		if teacherTierRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when teacher attempts to set subscription tier, got %d", teacherTierRec.Code)
		}

		adminTierReq := httptest.NewRequest(http.MethodPut, "/api/v1/courses/"+platformCourse.ID, bytes.NewBufferString(`{"access_tier":"subscription","price_cents":0}`))
		adminTierReq.Header.Set("Authorization", "Bearer "+adminToken)
		adminTierReq.Header.Set("Content-Type", "application/json")
		adminTierRec := httptest.NewRecorder()
		e.ServeHTTP(adminTierRec, adminTierReq)
		if adminTierRec.Code != http.StatusOK {
			t.Fatalf("expected 200 when admin sets platform course to subscription, got %d. Body: %s", adminTierRec.Code, adminTierRec.Body.String())
		}
	})

	t.Run("other teacher cannot submit course for review (400 Bad Request)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses/"+createdID+"/submit-review", nil)
		req.Header.Set("Authorization", "Bearer "+otherTeacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when submitting other's course, got %d", rec.Code)
		}
	})

	t.Run("author can submit course for review (200 OK)", func(t *testing.T) {
		// El gate de completitud exige una lección con tarjetas y minijuego activo.
		for i := range repo.courses {
			if repo.courses[i].ID == createdID {
				repo.courses[i].Lessons = []entities.Lesson{{
					ID:               "lesson-rbac-1",
					Title:            "Saludos",
					LinkedGamesCount: 1,
					Items:            []entities.LessonItem{{ID: "item-rbac-1"}},
				}}
			}
		}

		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses/"+createdID+"/submit-review", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201 Created when submitting for review, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		var submitted entities.Course
		_ = json.Unmarshal(rec.Body.Bytes(), &submitted)
		if submitted.Status != entities.ContentStatusInReview {
			t.Errorf("expected status 'in_review', got '%s'", submitted.Status)
		}
	})

	t.Run("cannot resubmit already submitted course (400 Bad Request)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses/"+createdID+"/submit-review", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on duplicate submit, got %d", rec.Code)
		}
	})

	t.Run("author can withdraw submitted course from review (200 OK)", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/courses/"+createdID+"/withdraw-review", nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK when withdrawing review, got %d. Body: %s", rec.Code, rec.Body.String())
		}

		if len(repo.courses) > 0 && repo.courses[0].Status != entities.ContentStatusDraft {
			t.Errorf("expected course status reverted to 'draft', got '%s'", repo.courses[0].Status)
		}
	})

	t.Run("course catalog RBAC: rejects anonymous (401) and teacher (403), allows student and moderator (200 OK)", func(t *testing.T) {
		repo.courses = append(repo.courses, entities.Course{
			ID:     "published-1",
			Title:  "Curso Publico",
			Status: entities.ContentStatusPublished,
		})

		// 1. Anonymous -> 401
		reqAnon := httptest.NewRequest(http.MethodGet, "/api/v1/courses", nil)
		recAnon := httptest.NewRecorder()
		e.ServeHTTP(recAnon, reqAnon)
		if recAnon.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 Unauthorized for anonymous, got %d", recAnon.Code)
		}

		// 2. Teacher -> 403 Forbidden (teachers cannot access the Wordtap public catalog)
		reqTeacher := httptest.NewRequest(http.MethodGet, "/api/v1/courses", nil)
		reqTeacher.Header.Set("Authorization", "Bearer "+teacherToken)
		recTeacher := httptest.NewRecorder()
		e.ServeHTTP(recTeacher, reqTeacher)
		if recTeacher.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for teacher accessing public courses, got %d", recTeacher.Code)
		}

		// 3. Student -> 200 OK (public catalog access enabled)
		studentToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:    "student-1",
			Email: "student@wordtap.app",
			Role:  entities.RoleStudent,
		})
		reqStudent := httptest.NewRequest(http.MethodGet, "/api/v1/courses", nil)
		reqStudent.Header.Set("Authorization", "Bearer "+studentToken)
		recStudent := httptest.NewRecorder()
		e.ServeHTTP(recStudent, reqStudent)
		if recStudent.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for student, got %d", recStudent.Code)
		}

		// 4. Staff moderator -> 200 OK
		modToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:    "mod-1",
			Email: "mod@wordtap.app",
			Role:  entities.RoleModerator,
		})
		reqMod := httptest.NewRequest(http.MethodGet, "/api/v1/courses", nil)
		reqMod.Header.Set("Authorization", "Bearer "+modToken)
		recMod := httptest.NewRecorder()
		e.ServeHTTP(recMod, reqMod)
		if recMod.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for moderator, got %d. Body: %s", recMod.Code, recMod.Body.String())
		}

		var list []course.PublicCourseDTO
		if err := json.Unmarshal(recMod.Body.Bytes(), &list); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		found := false
		for _, c := range list {
			if c.ID == "published-1" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected published course in catalog")
		}

		// Verify created_by / author is not serialized in raw json
		var rawList []map[string]any
		_ = json.Unmarshal(recMod.Body.Bytes(), &rawList)
		if len(rawList) > 0 {
			if _, exists := rawList[0]["created_by"]; exists {
				t.Errorf("expected 'created_by' to be omitted from catalog response")
			}
		}

		// 5. Teacher courses (owner_type = 'teacher') are excluded from public catalog even when published
		repo.courses = append(repo.courses, entities.Course{
			ID:        "teacher-published-private-1",
			Title:     "Private Teacher Course",
			Status:    entities.ContentStatusPublished,
			OwnerType: entities.OwnerTypeTeacher,
		})

		reqCatalog := httptest.NewRequest(http.MethodGet, "/api/v1/courses", nil)
		reqCatalog.Header.Set("Authorization", "Bearer "+studentToken)
		recCatalog := httptest.NewRecorder()
		e.ServeHTTP(recCatalog, reqCatalog)
		if recCatalog.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", recCatalog.Code)
		}
		var catalogList []course.PublicCourseDTO
		_ = json.Unmarshal(recCatalog.Body.Bytes(), &catalogList)
		for _, c := range catalogList {
			if c.ID == "teacher-published-private-1" {
				t.Fatalf("expected private teacher course to be excluded from public catalog, but it was found")
			}
		}
	})

	t.Run("teacher can delete own course", func(t *testing.T) {
		authorID := "teacher-123"
		courseID := "course-to-delete"
		repo.courses = append(repo.courses, entities.Course{
			ID:        courseID,
			Title:     "Course to Delete",
			CreatedBy: &authorID,
			Status:    entities.ContentStatusDraft,
		})

		req := httptest.NewRequest(http.MethodDelete, "/api/v1/courses/"+courseID, nil)
		req.Header.Set("Authorization", "Bearer "+teacherToken)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK on course delete, got %d. Body: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("admin courses list (GET /api/v1/admin/courses)", func(t *testing.T) {
		// 1. Teacher -> 403 Forbidden
		reqTeacher := httptest.NewRequest(http.MethodGet, "/api/v1/admin/courses", nil)
		reqTeacher.Header.Set("Authorization", "Bearer "+teacherToken)
		recTeacher := httptest.NewRecorder()
		e.ServeHTTP(recTeacher, reqTeacher)
		if recTeacher.Code != http.StatusForbidden {
			t.Fatalf("expected 403 Forbidden for teacher, got %d", recTeacher.Code)
		}

		// 2. Admin -> 200 OK (returns all courses)
		adminToken, _, _ := jwtSvc.GenerateAccessToken(&entities.User{
			ID:    "admin-root",
			Email: "admin@wordtap.app",
			Role:  entities.RoleAdmin,
		})
		reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/admin/courses", nil)
		reqAdmin.Header.Set("Authorization", "Bearer "+adminToken)
		recAdmin := httptest.NewRecorder()
		e.ServeHTTP(recAdmin, reqAdmin)
		if recAdmin.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for admin, got %d", recAdmin.Code)
		}

		var list []entities.Course
		if err := json.Unmarshal(recAdmin.Body.Bytes(), &list); err != nil {
			t.Fatalf("failed to decode admin courses: %v", err)
		}
		if len(list) == 0 {
			t.Fatalf("expected courses in admin list, got empty")
		}

		// 3. status and owner_type filters narrow the list at the source
		wantPublished := 0
		for _, course := range list {
			if course.Status == entities.ContentStatusPublished && course.OwnerType != entities.OwnerTypeTeacher {
				wantPublished++
			}
		}
		reqFiltered := httptest.NewRequest(http.MethodGet, "/api/v1/admin/courses?status=published&owner_type=platform", nil)
		reqFiltered.Header.Set("Authorization", "Bearer "+adminToken)
		recFiltered := httptest.NewRecorder()
		e.ServeHTTP(recFiltered, reqFiltered)
		if recFiltered.Code != http.StatusOK {
			t.Fatalf("expected 200 OK for status=published, got %d", recFiltered.Code)
		}
		var filtered []entities.Course
		if err := json.Unmarshal(recFiltered.Body.Bytes(), &filtered); err != nil {
			t.Fatalf("failed to decode filtered courses: %v", err)
		}
		if len(filtered) != wantPublished {
			t.Fatalf("expected %d published courses, got %d", wantPublished, len(filtered))
		}
		for _, course := range filtered {
			if course.Status != entities.ContentStatusPublished || course.OwnerType == entities.OwnerTypeTeacher {
				t.Fatalf("course %s has status %q owner %q, want published platform course", course.ID, course.Status, course.OwnerType)
			}
		}

		// 4. unknown status or owner type -> 400 Bad Request
		reqBadOwner := httptest.NewRequest(http.MethodGet, "/api/v1/admin/courses?owner_type=bogus", nil)
		reqBadOwner.Header.Set("Authorization", "Bearer "+adminToken)
		recBadOwner := httptest.NewRecorder()
		e.ServeHTTP(recBadOwner, reqBadOwner)
		if recBadOwner.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid owner_type, got %d", recBadOwner.Code)
		}

		reqInvalid := httptest.NewRequest(http.MethodGet, "/api/v1/admin/courses?status=bogus", nil)
		reqInvalid.Header.Set("Authorization", "Bearer "+adminToken)
		recInvalid := httptest.NewRecorder()
		e.ServeHTTP(recInvalid, reqInvalid)
		if recInvalid.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid status, got %d", recInvalid.Code)
		}
	})
}
