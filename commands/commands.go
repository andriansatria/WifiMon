// Package commands registers the console commands (wifimon:agent, user:create, router:probe)
// and the agent's periodic Ticks.
package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Agent{},
	&Probe{},
	&CreateUser{},
}
