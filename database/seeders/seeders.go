package seeders

import (
	"context"

	laravel "go.laravel.com"
)

// WifiMon needs no seed data; create logins with `laravel user:create --email ...`.
var All = []laravel.Seeder{
	{Name: "database", Run: func(context.Context) error { return nil }},
}
