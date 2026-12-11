package course

import (
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	courseQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type CourseRouter struct {
	createCourseHandler         *courseCmd.CreateCourseHandler
	updateCourseHandler         *courseCmd.UpdateCourseHandler
	deleteCourseHandler         *courseCmd.DeleteCourseHandler
	reorderCoursesHandler       *courseCmd.ReorderCoursesHandler
	listTeacherCoursesHandler   *courseQuery.ListTeacherCoursesHandler
	listPublishedCoursesHandler *courseQuery.ListPublishedCoursesHandler
	listAdminCoursesHandler     *courseQuery.ListAdminCoursesHandler
	getCourseDetailHandler      *courseQuery.GetCourseDetailHandler
	contentPolicy               *access.ContentPolicy
}

func (r *CourseRouter) WithContentPolicy(policy *access.ContentPolicy) *CourseRouter {
	r.contentPolicy = policy
	return r
}

// WithReorderCoursesHandler enables POST /admin/courses/reorder when set.
func (r *CourseRouter) WithReorderCoursesHandler(handler *courseCmd.ReorderCoursesHandler) *CourseRouter {
	r.reorderCoursesHandler = handler
	return r
}

func NewCourseRouter(
	createCourseHandler *courseCmd.CreateCourseHandler,
	updateCourseHandler *courseCmd.UpdateCourseHandler,
	deleteCourseHandler *courseCmd.DeleteCourseHandler,
	listTeacherCoursesHandler *courseQuery.ListTeacherCoursesHandler,
	listPublishedCoursesHandler *courseQuery.ListPublishedCoursesHandler,
	listAdminCoursesHandler *courseQuery.ListAdminCoursesHandler,
	getCourseDetailHandler *courseQuery.GetCourseDetailHandler,
) *CourseRouter {
	return &CourseRouter{
		createCourseHandler:         createCourseHandler,
		updateCourseHandler:         updateCourseHandler,
		deleteCourseHandler:         deleteCourseHandler,
		listTeacherCoursesHandler:   listTeacherCoursesHandler,
		listPublishedCoursesHandler: listPublishedCoursesHandler,
		listAdminCoursesHandler:     listAdminCoursesHandler,
		getCourseDetailHandler:      getCourseDetailHandler,
	}
}

func requesterFromContext(c *echo.Context) (string, entities.UserRole) {
	userID, _ := c.Get("user_id").(string)
	roleStr, _ := c.Get("user_role").(string)
	return strings.TrimSpace(userID), entities.UserRole(strings.ToLower(strings.TrimSpace(roleStr)))
}

// RegisterRoutes registers course endpoints on the v1 router group.
func (r *CourseRouter) RegisterRoutes(
	v1 *echo.Group,
	authRequired echo.MiddlewareFunc,
	catalogRoles echo.MiddlewareFunc,
	studentOrStaff echo.MiddlewareFunc,
	staffRoles echo.MiddlewareFunc,
	instructorOrAdmin echo.MiddlewareFunc,
	adminOrModerator echo.MiddlewareFunc,
) {
	v1.GET("/courses", r.ListPublicCourses, authRequired, catalogRoles)
	v1.GET("/courses/:id", r.GetCourseDetail, authRequired, studentOrStaff)
	v1.GET("/admin/courses", r.ListAdminCourses, authRequired, adminOrModerator)
	if r.reorderCoursesHandler != nil {
		v1.POST("/admin/courses/reorder", r.ReorderCourses, authRequired, adminOrModerator)
	}

	coursesGroup := v1.Group("/courses")
	coursesGroup.Use(authRequired, staffRoles)
	coursesGroup.POST("", r.CreateCourse)
	coursesGroup.PUT("/:id", r.UpdateCourse)
	coursesGroup.DELETE("/:id", r.DeleteCourse)

	teacherGroup := v1.Group("/teacher")
	teacherGroup.Use(authRequired, instructorOrAdmin)
	teacherGroup.GET("/courses", r.ListTeacherCourses)
	teacherGroup.GET("/courses/:id", r.GetTeacherCourseDetail)
	if r.reorderCoursesHandler != nil {
		teacherGroup.POST("/courses/reorder", r.ReorderCourses)
	}
}
