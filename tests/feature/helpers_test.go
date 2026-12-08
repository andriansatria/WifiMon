package feature_test

import (
	"context"
	"strconv"
	"testing"

	"go.laravel.com/model"

	"app/models"
	"app/services"
	"app/support/router"
)

func createDevice(t *testing.T, ctx context.Context, mac, ip, port string) models.Device {
	t.Helper()
	d := models.Device{MAC: mac, IP: &ip, Port: &port, Online: true}
	if err := model.Create(ctx, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func fakeRouter(ctx context.Context) *router.Fake {
	return services.From(ctx).Router.Driver().(*router.Fake)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
