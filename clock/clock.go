// Package clock is Tofy's notion of now. In the e2e stack TOFY_TEST_CLOCK=true lets
// tests move time forward across the web, worker and scheduler processes by storing
// an offset in the database.
package clock

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

const offsetKey = "test_clock_offset_seconds"

func Now(ctx context.Context) time.Time {
	now := date.Now(ctx)
	if !services.From(ctx).TestClock {
		return now
	}
	return now.Add(Offset(ctx))
}

func Offset(ctx context.Context) time.Duration {
	setting, err := model.Query[models.AppSetting]().WhereEq("key", offsetKey).First(ctx)
	if err != nil {
		return 0
	}
	secs, _ := strconv.ParseInt(setting.Value, 10, 64)
	return time.Duration(secs) * time.Second
}

func SetOffset(ctx context.Context, d time.Duration) error {
	value := strconv.FormatInt(int64(d/time.Second), 10)
	setting, _, err := model.FirstOrCreate[models.AppSetting](ctx, db.Values{"key": offsetKey}, db.Values{"value": value})
	if err != nil {
		return err
	}
	return model.Update(ctx, &setting, db.Values{"value": value})
}
