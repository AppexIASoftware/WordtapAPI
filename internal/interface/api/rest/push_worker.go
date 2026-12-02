package rest

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/push"
	infraRepo "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/repositories"
)

// StartScheduledPushWorker launches the background hourly-timezone push dispatcher.
func StartScheduledPushWorker(ctx context.Context, db *gorm.DB) {
	var pushSender push.PushSender
	if fcmClient, err := push.NewFCMClient(); err == nil {
		pushSender = fcmClient
	} else {
		pushSender = &push.NoOpPushSender{}
	}

	pushStore := infraRepo.NewMySQLScheduledPushStore(db)
	inboxRepo := infraRepo.NewMySQLNotificationInbox(db)
	deviceRepo := infraRepo.NewMySQLDeviceRepository(db)

	dispatcher := notificationdispatch.NewDispatchDailyWordHandler(
		infraRepo.NewMySQLContentBankRepository(db),
		inboxRepo,
		deviceRepo,
		pushSender,
	)
	worker := notificationdispatch.NewScheduledPushWorker(
		pushStore,
		dispatcher,
	)
	go worker.Start(ctx, 15*time.Minute)

	sm2Worker := notificationdispatch.NewSM2ReminderWorker(
		pushStore,
		infraRepo.NewMySQLPlatformSettingRepository(db),
		inboxRepo,
		deviceRepo,
		pushSender,
	)
	go sm2Worker.Start(ctx, 15*time.Minute)

	reinforceHandler := notificationdispatch.NewReinforceStudentTermsHandler(
		infraRepo.NewMySQLReinforceStore(db),
		inboxRepo,
		deviceRepo,
		pushSender,
	)
	classroomAutoWorker := notificationdispatch.NewClassroomAutoReinforceWorker(
		infraRepo.NewMySQLClassroomAutoReinforceStore(db),
		reinforceHandler,
	)
	go classroomAutoWorker.Start(ctx, 15*time.Minute)
}
