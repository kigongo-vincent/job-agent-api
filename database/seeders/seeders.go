package seeders

import (
	laravel "go.laravel.com"
)

// All lists the seeders. demo-jobs is test data: feature tests seed it, and it
// should never be run against a real database.
var All = []laravel.Seeder{
	{Name: "demo-jobs", Run: demoJobs, WithoutEvents: true},
}
