package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&ImportTemplates{},
	&UpsertConnection{},
	&Sweep{},
	&ReconcileNow{},
}
