package rest

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	auditCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/commands"
	auditQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/audit/queries"
	catalogQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/catalog/queries"
	classroomCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/commands"
	classroomQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/classroom/queries"
	courseCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	courseQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/queries"
	dashQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/dashboard/queries"
	gameCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/commands"
	gameQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/gamification/queries"
	legalCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/commands"
	legalQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal/queries"
	lessonCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/commands"
	lessonQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	settingCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/commands"
	settingQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/platform_setting/queries"
	teacherAppCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/teacher_application/commands"
	teacherAppQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/teacher_application/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	userQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/queries"
	vaultCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vault/commands"
	vaultQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vault/queries"
	vocabCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/commands"
	vocabQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/push"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/security"
	translationInfra "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/translation"
	restMiddleware "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/middleware"
	auditRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/audit"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/auth"
	billingRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/billing"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/catalog"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/classroom"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/course"
	dashboardRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/dashboard"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/device"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/docs"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/gamification"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/health"
	legalRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/lesson"
	notificationRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/notification"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/setting"
	teacherRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/teacher"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/teacher_application"
	userRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/user"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/vault"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/vocabulary"
)

type Server struct {
	App *echo.Echo
}

func NewServer(db *gorm.DB) (*Server, error) {
	// 1. Validate required environment variables
	corsOrigins := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if corsOrigins == "" {
		return nil, fmt.Errorf("missing required environment variable: CORS_ALLOWED_ORIGINS")
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		return nil, fmt.Errorf("missing required environment variable: JWT_SECRET")
	}
	if len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 bytes long")
	}

	googleClientID := strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	if googleClientID == "" {
		return nil, fmt.Errorf("missing required environment variable: GOOGLE_CLIENT_ID")
	}

	e := echo.New()

	// Global middleware
	e.Use(middleware.RequestLogger())
	e.Use(middleware.Recover())
	e.Use(restMiddleware.BodyLimit(restMiddleware.DefaultBodyLimitBytes))

	var origins []string
	for _, o := range strings.Split(corsOrigins, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must contain at least one valid origin")
	}
	e.Use(middleware.CORS(origins...))

	// Security configuration and auxiliary services
	jwtService := security.NewJWTService(jwtSecret, 15*time.Minute, 30*24*time.Hour)
	googleVerifier := security.NewHTTPGoogleVerifier(googleClientID)

	// Infrastructure repositories
	lessonRepo := infraRepo.NewMySQLLessonRepository(db)
	userRepo := infraRepo.NewMySQLUserRepository(db)
	courseRepo := infraRepo.NewMySQLCourseRepository(db)
	courseReviewRepo := infraRepo.NewMySQLCourseReviewRepository(db)
	teacherAppRepo := infraRepo.NewMySQLTeacherApplicationRepository(db)
	settingRepo := infraRepo.NewMySQLPlatformSettingRepository(db)
	contentBankRepo := infraRepo.NewMySQLContentBankRepository(db)
	classroomRepo := infraRepo.NewMySQLClassroomRepository(db)
	classroomNotifRepo := infraRepo.NewMySQLClassroomNotificationRepository(db)
	teacherGameRepo := infraRepo.NewMySQLTeacherGameRepository(db)
	lessonGameRepo := infraRepo.NewMySQLLessonGameRepository(db)
	billingRepo := infraRepo.NewMySQLBillingRepository(db)
	contentPolicy := access.NewContentPolicy(nil, false).WithEntitlements(billingRepo)

	// Use cases
	loginWithGoogleHandler := commands.NewLoginWithGoogleHandler(userRepo, googleVerifier, jwtService, teacherAppRepo)
	// Classroom Command & Query handlers
	createClassroomHandler := classroomCmd.NewCreateClassroomHandler(classroomRepo, courseRepo)
	updateClassroomHandler := classroomCmd.NewUpdateClassroomHandler(classroomRepo, courseRepo)
	enrollStudentHandler := classroomCmd.NewEnrollStudentHandler(classroomRepo)
	listClassroomsHandler := classroomQuery.NewListTeacherClassroomsHandler(classroomRepo)
	getStumbleListHandler := classroomQuery.NewGetStumbleListHandler(classroomRepo).WithSettings(settingRepo)
	listClassroomNotificationsHandler := classroomQuery.NewListClassroomNotificationsHandler(classroomNotifRepo, classroomRepo)

	// Teacher Game Command & Query handlers
	createTeacherGameHandler := gameCmd.NewCreateTeacherGameHandler(teacherGameRepo, courseRepo).WithClassrooms(classroomRepo)
	updateTeacherGameHandler := gameCmd.NewUpdateTeacherGameHandler(teacherGameRepo, courseRepo).WithClassrooms(classroomRepo)
	deleteTeacherGameHandler := gameCmd.NewDeleteTeacherGameHandler(teacherGameRepo)
	listTeacherGamesHandler := gameQuery.NewListTeacherGamesHandler(teacherGameRepo)
	getTeacherGameDetailHandler := gameQuery.NewGetTeacherGameDetailHandler(teacherGameRepo)
	listAdminGamesHandler := gameQuery.NewListAdminGamesHandler(teacherGameRepo)
	listGlobalGamesHandler := gameQuery.NewListGlobalGamesHandler(teacherGameRepo)
	createGlobalGameHandler := gameCmd.NewCreateGlobalGameHandler(teacherGameRepo)
	updateGlobalGameHandler := gameCmd.NewUpdateGlobalGameHandler(teacherGameRepo)
	deleteGlobalGameHandler := gameCmd.NewDeleteGlobalGameHandler(teacherGameRepo)
	reorderTeacherGamesHandler := gameCmd.NewReorderTeacherGamesHandler(teacherGameRepo)
	createCourseHandler := courseCmd.NewCreateCourseHandler(courseRepo, settingRepo)
	updateCourseHandler := courseCmd.NewUpdateCourseHandler(courseRepo, courseReviewRepo).WithSettingRepo(settingRepo)
	reorderCoursesHandler := courseCmd.NewReorderCoursesHandler(courseRepo)
	deleteCourseHandler := courseCmd.NewDeleteCourseHandler(courseRepo)
	submitCourseReviewHandler := courseCmd.NewSubmitCourseReviewHandler(courseRepo, courseReviewRepo)
	withdrawCourseReviewHandler := courseCmd.NewWithdrawCourseReviewHandler(courseReviewRepo)
	reviewCourseHandler := courseCmd.NewReviewCourseHandler(courseReviewRepo)
	listCourseReviewsHandler := courseQuery.NewListCourseReviewsHandler(courseReviewRepo)
	listTeacherCourseReviewsHandler := courseQuery.NewListTeacherCourseReviewsHandler(courseReviewRepo)
	listTeacherCoursesHandler := courseQuery.NewListTeacherCoursesHandler(courseRepo)
	listPublishedCoursesHandler := courseQuery.NewListPublishedCoursesHandler(courseRepo)
	listAdminCoursesHandler := courseQuery.NewListAdminCoursesHandler(courseRepo)
	getCourseDetailHandler := courseQuery.NewGetCourseDetailHandler(courseRepo)

	// Platform Setting Command & Query handlers
	getPublicSettingsHandler := settingQuery.NewGetPublicSettingsHandler(settingRepo)
	getAllSettingsHandler := settingQuery.NewGetAllSettingsHandler(settingRepo)
	setSettingHandler := settingCmd.NewSetPlatformSettingHandler(settingRepo)

	// Teacher Application Command & Query handlers
	applyTeacherHandler := teacherAppCmd.NewApplyTeacherHandler(teacherAppRepo, userRepo)
	reviewApplicationHandler := teacherAppCmd.NewReviewApplicationHandler(teacherAppRepo)
	deleteApplicationHandler := teacherAppCmd.NewDeleteApplicationHandler(teacherAppRepo)
	getMyApplicationHandler := teacherAppQuery.NewGetMyApplicationHandler(teacherAppRepo)
	listApplicationsHandler := teacherAppQuery.NewListApplicationsHandler(teacherAppRepo)

	// Lesson Command & Query handlers
	listCourseLessonsHandler := lessonQuery.NewListCourseLessonsHandler(lessonRepo, courseRepo).WithContentPolicy(contentPolicy)
	createLessonHandler := lessonCmd.NewCreateLessonHandler(lessonRepo, courseRepo)
	updateLessonHandler := lessonCmd.NewUpdateLessonHandler(lessonRepo, courseRepo)
	deleteLessonHandler := lessonCmd.NewDeleteLessonHandler(lessonRepo, courseRepo)
	saveLessonItemHandler := lessonCmd.NewSaveLessonItemHandler(lessonRepo, courseRepo).WithContentBankRepo(contentBankRepo)
	deleteLessonItemHandler := lessonCmd.NewDeleteLessonItemHandler(lessonRepo, courseRepo)
	linkLessonGameHandler := lessonCmd.NewLinkLessonGameHandler(lessonRepo, courseRepo, teacherGameRepo, lessonGameRepo)
	updateLessonGameHandler := lessonCmd.NewUpdateLessonGameHandler(lessonRepo, courseRepo, lessonGameRepo)
	unlinkLessonGameHandler := lessonCmd.NewUnlinkLessonGameHandler(lessonRepo, courseRepo, lessonGameRepo)
	listLessonGamesHandler := lessonQuery.NewListLessonGamesHandler(lessonRepo, courseRepo, lessonGameRepo).WithContentPolicy(contentPolicy)
	if progressReader, ok := lessonGameRepo.(lessonQuery.LessonGameProgressReader); ok {
		listLessonGamesHandler.WithProgressReader(progressReader)
	}

	// Vault Command & Query handlers
	listVaultTypesHandler := vaultQuery.NewListVaultTypesHandler(contentBankRepo)
	listVaultCategoriesHandler := vaultQuery.NewListVaultCategoriesHandler(contentBankRepo)
	createVaultCategoryHandler := vaultCmd.NewCreateVaultCategoryHandler(contentBankRepo)
	listVaultItemsHandler := vaultQuery.NewListVaultItemsHandler(contentBankRepo)
	createVaultItemHandler := vaultCmd.NewCreateVaultItemHandler(contentBankRepo)
	updateVaultItemHandler := vaultCmd.NewUpdateVaultItemHandler(contentBankRepo)
	deleteVaultItemHandler := vaultCmd.NewDeleteVaultItemHandler(contentBankRepo)

	// Routers
	healthRouter := health.NewHealthRouter(db)
	lessonRouter := lesson.NewLessonRouter(
		lessonRepo,
		listCourseLessonsHandler,
		createLessonHandler,
		updateLessonHandler,
		deleteLessonHandler,
		saveLessonItemHandler,
		deleteLessonItemHandler,
	).WithContentPolicy(contentPolicy)
	updateLessonGameActivityHandler := lessonCmd.NewUpdateLessonGameActivityHandler(lessonRepo, courseRepo, teacherGameRepo).WithLinkRepo(lessonGameRepo)
	lessonGameRouter := lesson.NewLessonGameRouter(
		listLessonGamesHandler,
		linkLessonGameHandler,
		updateLessonGameHandler,
		unlinkLessonGameHandler,
		lessonCmd.NewCreateLessonGameHandler(lessonRepo, courseRepo, createTeacherGameHandler),
		updateLessonGameActivityHandler,
	)
	authRouter := auth.NewAuthRouter(loginWithGoogleHandler, userRepo, teacherAppRepo, jwtService)
	if deletionStore, ok := userRepo.(commands.AccountDeletionStore); ok {
		authRouter.WithDeleteAccountHandler(commands.NewDeleteMyAccountHandler(deletionStore))
	}
	courseRouter := course.NewCourseRouter(
		createCourseHandler,
		updateCourseHandler,
		deleteCourseHandler,
		listTeacherCoursesHandler,
		listPublishedCoursesHandler,
		listAdminCoursesHandler,
		getCourseDetailHandler,
	).WithContentPolicy(contentPolicy).WithReorderCoursesHandler(reorderCoursesHandler)
	teacherAppRouter := teacher_application.NewTeacherApplicationRouter(
		applyTeacherHandler,
		reviewApplicationHandler,
		deleteApplicationHandler,
		getMyApplicationHandler,
		listApplicationsHandler,
	)
	settingRouter := setting.NewSettingRouter(
		getPublicSettingsHandler,
		getAllSettingsHandler,
		setSettingHandler,
	)
	vaultRouter := vault.NewVaultRouter(
		listVaultTypesHandler,
		listVaultCategoriesHandler,
		createVaultCategoryHandler,
		listVaultItemsHandler,
		createVaultItemHandler,
		updateVaultItemHandler,
		deleteVaultItemHandler,
	)
	classroomRouter := classroom.NewClassroomRouter(
		createClassroomHandler,
		updateClassroomHandler,
		enrollStudentHandler,
		listClassroomsHandler,
		getStumbleListHandler,
	)
	listStudentClassroomsHandler := classroomQuery.NewListStudentClassroomsHandler(classroomRepo)
	studentClassroomRouter := classroom.NewStudentClassroomRouter(listStudentClassroomsHandler, enrollStudentHandler).WithContentPolicy(contentPolicy)
	gameRouter := gamification.NewGameRouter(
		createTeacherGameHandler,
		updateTeacherGameHandler,
		deleteTeacherGameHandler,
		listTeacherGamesHandler,
		getTeacherGameDetailHandler,
		listAdminGamesHandler,
		listGlobalGamesHandler,
		createGlobalGameHandler,
		updateGlobalGameHandler,
		deleteGlobalGameHandler,
	).WithReorderHandler(reorderTeacherGamesHandler)
	courseGameAccess := gameQuery.NewCourseGameAccess(lessonRepo, infraRepo.NewGameLessonLinks(db), contentPolicy)
	listStudentTeacherGamesHandler := gameQuery.NewListStudentTeacherGamesHandler(classroomRepo, teacherGameRepo).WithCourseGameAccess(courseGameAccess)
	getStudentTeacherGameDetailHandler := gameQuery.NewGetStudentTeacherGameDetailHandler(classroomRepo, teacherGameRepo).WithCourseGameAccess(courseGameAccess)
	gameStudentRouter := gamification.NewGameStudentRouter(listStudentTeacherGamesHandler, getStudentTeacherGameDetailHandler)
	statsRepo := infraRepo.NewMySQLUserLearningStatsRepository(db, settingRepo)
	livesRouter := gamification.NewLivesRouter(statsRepo)
	recordGameVictoryHandler := gameCmd.NewRecordGameVictoryHandler(statsRepo)
	getUserProgressHandler := gameQuery.NewGetUserProgressHandler(statsRepo)
	progressRouter := gamification.NewProgressRouter(recordGameVictoryHandler, getUserProgressHandler)
	catalogUnlockHandler := catalogQuery.NewGetCatalogUnlockStateHandler(courseRepo, teacherGameRepo, statsRepo)
	catalogUnlockRouter := catalog.NewUnlockRouter(catalogUnlockHandler)
	swaggerRouter := docs.NewSwaggerRouter()

	// Specific middleware
	authRequired := restMiddleware.RequireAuth(jwtService, restMiddleware.NewGormActiveUserChecker(db))
	catalogRoles := restMiddleware.RequireRole(entities.RoleAdmin, entities.RoleModerator, entities.RoleStudent)
	staffRoles := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin, entities.RoleModerator)
	studentOrStaff := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin, entities.RoleModerator, entities.RoleStudent)
	instructorOrAdmin := restMiddleware.RequireRole(entities.RoleInstructor, entities.RoleAdmin)
	adminOrModerator := restMiddleware.RequireRole(entities.RoleAdmin, entities.RoleModerator)
	adminOnly := restMiddleware.RequireRole(entities.RoleAdmin)
	studentOnly := restMiddleware.RequireRole(entities.RoleStudent)

	rbacEvaluator := access.NewRBACPolicyEvaluator(settingRepo)
	canCreateDrafts := restMiddleware.RequirePermission(rbacEvaluator, access.PermCoursesCreateDrafts)
	canTuneGames := restMiddleware.RequirePermission(rbacEvaluator, access.PermGamesTuneLevels)
	canAuthorVault := restMiddleware.RequirePermission(rbacEvaluator, access.PermVaultAuthorItems)
	canReviewCourses := restMiddleware.RequirePermission(rbacEvaluator, access.PermModerationReviewCourses)
	canManageTeacherApps := restMiddleware.RequirePermission(rbacEvaluator, access.PermModerationManageTeacherApps)
	canCreateClassrooms := restMiddleware.RequirePermission(rbacEvaluator, access.PermCohortsCreateClassrooms)
	canBroadcastClassroom := restMiddleware.RequirePermission(rbacEvaluator, access.PermNotificationsClassroomBroadcast)
	canGlobalAnnouncements := restMiddleware.RequirePermission(rbacEvaluator, access.PermNotificationsGlobalAnnouncements)
	canViewStudents := restMiddleware.RequirePermission(rbacEvaluator, access.PermStudentsViewDirectory)
	canManageStudentStatus := restMiddleware.RequirePermission(rbacEvaluator, access.PermStudentsManageStatus)
	adminDashboardAccess := restMiddleware.RequirePermissionOrRole(rbacEvaluator, access.PermStudentsViewDirectory, entities.RoleAdmin, entities.RoleModerator)
	globalStudentsAccess := restMiddleware.RequirePermissionOrRole(rbacEvaluator, access.PermStudentsViewDirectory, entities.RoleInstructor)

	// --- Root Status Probe (Render / Uptime monitors) ---
	rootHandler := func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]any{
			"app":     "WordtapAPI",
			"status":  "operational",
			"version": "v1",
		})
	}
	e.GET("/", rootHandler)
	e.HEAD("/", rootHandler)

	// --- Route groups ---
	v1 := e.Group("/api/v1")
	v1.Use(restMiddleware.IPRateLimiter(30, 60))

	// --- Modular route registration by domain ---
	healthRouter.RegisterRoutes(e, v1)
	swaggerRouter.RegisterRoutes(e)
	authRouter.RegisterRoutes(v1, authRequired, restMiddleware.IPRateLimiter(5, 15))
	lessonRouter.RegisterRoutes(v1, authRequired, studentOrStaff, canCreateDrafts)
	lessonGameRouter.RegisterRoutes(v1, authRequired, staffRoles, canTuneGames)
	courseRouter.RegisterRoutes(v1, authRequired, catalogRoles, studentOrStaff, canCreateDrafts, instructorOrAdmin, adminOrModerator)
	auditRepo := infraRepo.NewMySQLAuditRepository(db)
	courseReviewRouter := course.NewCourseReviewRouter(submitCourseReviewHandler, withdrawCourseReviewHandler, reviewCourseHandler, listCourseReviewsHandler, listTeacherCourseReviewsHandler, courseQuery.NewListReviewHistoryHandler(courseReviewRepo)).WithAuditRepo(auditRepo)
	courseReviewRouter.RegisterRoutes(v1, authRequired, instructorOrAdmin, canReviewCourses)
	auditRoute.NewAuditRouter(
		auditQuery.NewListAuditLogsHandler(auditRepo),
		auditQuery.NewListContentReportsHandler(auditRepo),
		auditCmd.NewDecideContentReportHandler(auditRepo),
		auditCmd.NewCreateContentReportHandler(auditRepo),
	).RegisterRoutes(v1, authRequired, adminOrModerator)
	teacherAppRouter.RegisterRoutes(v1, authRequired, canManageTeacherApps)
	teacherRoute.NewProfileRouter(userRepo, authRouter.InvalidateUserCache).RegisterRoutes(v1, authRequired, instructorOrAdmin)
	teacherRoute.NewCalibrationRouter(infraRepo.NewMySQLReviewCalibrationRepository(db)).RegisterRoutes(v1, authRequired, instructorOrAdmin)
	staffRepo := infraRepo.NewMySQLStaffRepository(db)
	staffRouter := userRoute.NewStaffRouter(
		userQuery.NewListStaffHandler(staffRepo),
		commands.NewProvisionStaffHandler(staffRepo),
		commands.NewUpdateStaffStatusHandler(staffRepo),
		commands.NewDeleteStaffHandler(staffRepo),
	).WithAuditRepo(auditRepo)
	staffRouter.RegisterRoutes(v1, authRequired, adminOrModerator, adminOnly)
	adminStudentsRepo := infraRepo.NewMySQLAdminStudentRepository(db)
	userRoute.NewAdminStudentsRouter(
		userQuery.NewGetStudentDetailHandler(adminStudentsRepo),
		commands.NewUpdateStudentStatusHandler(adminStudentsRepo),
	).WithAuditRepo(auditRepo).RegisterRoutes(v1, authRequired, canViewStudents, canManageStudentStatus)
	settingRouter.WithAuditRepo(auditRepo).WithRBACEvaluator(rbacEvaluator).RegisterRoutes(v1, authRequired, adminOnly)
	dashRepo := infraRepo.NewMySQLDashboardRepository(db)
	dashRouter := dashboardRoute.NewDashboardRouter(dashQuery.NewGetAdminDashboardHandler(dashRepo)).
		WithTeacherHandler(dashQuery.NewGetTeacherDashboardHandler(dashRepo)).
		WithGlobalStudentsHandler(dashQuery.NewListGlobalStudentsHandler(dashRepo)).
		WithRBACEvaluator(rbacEvaluator)
	dashRouter.RegisterRoutes(v1, authRequired, adminDashboardAccess)
	dashRouter.RegisterTeacherRoutes(v1, authRequired, instructorOrAdmin, globalStudentsAccess)
	vaultRouter.WithAuditRepo(auditRepo).RegisterRoutes(v1, authRequired, staffRoles, canAuthorVault, instructorOrAdmin)
	classroomRouter.RegisterRoutes(v1, authRequired, canCreateClassrooms)
	studentClassroomRouter.RegisterRoutes(v1, authRequired, studentOnly, restMiddleware.IPRateLimiter(5, 10))
	userVocabRepo := infraRepo.NewMySQLUserVocabularyRepository(db).WithSettingRepo(settingRepo)
	tutorUsageRepo := infraRepo.NewMySQLTutorUsageRepository(db)
	registerTutor(v1, userRepo, userVocabRepo, settingRepo, tutorUsageRepo, authRequired, studentOnly)
	legalStore := infraRepo.NewMySQLLegalStore(db)
	legalRoute.NewRouter(
		legalCmd.NewPublishLegalDocumentHandler(legalStore),
		legalCmd.NewAcceptLegalHandler(legalStore),
		legalQuery.NewGetCurrentLegalHandler(legalStore),
		legalQuery.NewListMyAcceptancesHandler(legalStore),
	).RegisterRoutes(v1, authRequired, adminOnly)
	gameRouter.WithRBACEvaluator(rbacEvaluator).RegisterRoutes(v1, authRequired, canTuneGames, adminOrModerator)
	gameStudentRouter.RegisterRoutes(v1, authRequired)
	livesRouter.RegisterRoutes(v1, authRequired)
	progressRouter.RegisterRoutes(v1, authRequired)
	inboxRepo := infraRepo.NewMySQLNotificationInbox(db)
	deviceRepo := infraRepo.NewMySQLDeviceRepository(db)

	var pushSender push.PushSender
	if fcmClient, err := push.NewFCMClient(); err == nil {
		pushSender = fcmClient
	} else {
		pushSender = &push.NoOpPushSender{}
	}
	dispatchDailyWordHandler := notificationdispatch.NewDispatchDailyWordHandler(
		contentBankRepo,
		inboxRepo,
		deviceRepo,
		pushSender,
	)
	broadcastAnnouncementHandler := notificationdispatch.NewBroadcastAnnouncementHandler(
		userRepo,
		inboxRepo,
		deviceRepo,
		pushSender,
	).WithClassroomNotifRepo(classroomNotifRepo)
	broadcastClassroomHandler := classroomCmd.NewBroadcastClassroomHandler(
		classroomRepo,
		inboxRepo,
		deviceRepo,
		pushSender,
	).WithClassroomNotifRepo(classroomNotifRepo)
	dispatchVaultWordHandler := vaultCmd.NewDispatchVaultWordHandler(
		contentBankRepo,
		classroomRepo,
		userRepo,
		inboxRepo,
		deviceRepo,
		pushSender,
	).WithRBACEvaluator(rbacEvaluator)

	catalogUnlockRouter.RegisterRoutes(v1, authRequired)
	notificationRoute.NewRouter(infraRepo.NewMySQLNotificationPreferences(db)).RegisterRoutes(v1, authRequired)
	notificationRoute.NewInboxRouter(inboxRepo).RegisterRoutes(v1, authRequired)
	notificationRoute.NewDispatchRouter(dispatchDailyWordHandler).RegisterRoutes(v1, authRequired)
	notificationRoute.NewAnnouncementRouter(broadcastAnnouncementHandler, deviceRepo).RegisterRoutes(v1, authRequired, canGlobalAnnouncements)
	notificationRoute.NewClassroomNotificationRouter(listClassroomNotificationsHandler).RegisterRoutes(v1, authRequired, canGlobalAnnouncements)
	classroom.NewBroadcastRouter(broadcastClassroomHandler).RegisterRoutes(v1, authRequired, canBroadcastClassroom)
	classroom.NewNotificationRouter(listClassroomNotificationsHandler).RegisterRoutes(v1, authRequired, canBroadcastClassroom)
	reinforceHandler := notificationdispatch.NewReinforceStudentTermsHandler(
		infraRepo.NewMySQLReinforceStore(db),
		inboxRepo,
		deviceRepo,
		pushSender,
	)
	classroom.NewReinforcementRouter(classroomRepo, reinforceHandler).RegisterRoutes(v1, authRequired, canBroadcastClassroom)
	adminDiagRepo := infraRepo.NewMySQLAdminDiagnosticsRepository(db)
	userRoute.NewAdminDiagnosticsRouter(
		adminDiagRepo,
		settingRepo,
		setSettingHandler,
		reinforceHandler,
	).WithAuditRepo(auditRepo).RegisterRoutes(v1, authRequired, canViewStudents, canManageStudentStatus, adminOnly)
	teacherRoute.NewStudentDetailRouter(
		infraRepo.NewMySQLTeacherStudentRepository(db, adminStudentsRepo),
		adminDiagRepo,
		reinforceHandler,
	).RegisterRoutes(v1, authRequired, instructorOrAdmin, canBroadcastClassroom)
	vault.NewDispatchRouter(dispatchVaultWordHandler).RegisterRoutes(v1, authRequired, restMiddleware.RequireAnyPermission(rbacEvaluator, access.PermNotificationsClassroomBroadcast, access.PermNotificationsGlobalAnnouncements))
	myMemoryClient := translationInfra.NewMyMemoryClient(os.Getenv("MYMEMORY_EMAIL"))
	vocabulary.NewVocabularyRouter(vocabQuery.NewSearchVocabularyHandler(myMemoryClient)).RegisterRoutes(v1, authRequired, restMiddleware.IPRateLimiter(10, 20))
	vocabulary.NewSM2Router(vocabQuery.NewListDueReviewsHandler(userVocabRepo), vocabCmd.NewRecordSM2ReviewHandler(userVocabRepo)).
		WithInsightsHandler(vocabQuery.NewGetReviewInsightsHandler(userVocabRepo)).
		RegisterRoutes(v1, authRequired)
	device.NewDeviceRouter(deviceRepo).RegisterRoutes(v1, authRequired)
	billingRoute.NewBillingRouter(billingRepo, settingRepo).
		WithPayPalClient(billingRoute.NewHTTPPayPalClientFromEnv()).
		RegisterRoutes(v1, authRequired, studentOnly, restMiddleware.IPRateLimiter(20, 40))
	billingRoute.NewMonetizationAdminRouter(billingRepo, settingRepo).RegisterRoutes(v1, authRequired, instructorOrAdmin, adminOnly)

	return &Server{App: e}, nil
}

func (s *Server) Start(address string) error {
	return s.App.Start(address)
}
