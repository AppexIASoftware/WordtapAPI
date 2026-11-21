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

	dispatcher := notificationdispatch.NewDispatchDailyWordHandler(
		infraRepo.NewMySQLContentBankRepository(db),
		infraRepo.NewMySQLNotificationInbox(db),
		infraRepo.NewMySQLDeviceRepository(db),
		pushSender,
	)
	worker := notificationdispatch.NewScheduledPushWorker(
		infraRepo.NewMySQLScheduledPushStore(db),
		dispatcher,
	)
	go worker.Start(ctx, 15*time.Minute)
}
