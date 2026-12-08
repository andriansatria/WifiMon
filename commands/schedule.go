package commands

import (
	"context"

	"go.laravel.com/schedule"
)

// Schedule is empty: WifiMon's periodic work runs as ticks inside wifimon:agent.
func Schedule(ctx context.Context, s *schedule.Schedule) {}
