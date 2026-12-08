package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Agent{},
	&Probe{},
	&CreateUser{},
}
