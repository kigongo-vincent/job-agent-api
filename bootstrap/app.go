package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/apierror"
	"app/support/filestore"
)

func Options() laravel.Options {
	return laravel.Options{
		Configure: configure,
		Routes: laravel.Routes{
			Web:       routes.Web,
			API:       routes.API,
			Channels:  routes.Channels,
			Health:    "/up",
			APIPrefix: "/api/v1",
		},
		Errors: web.Errors{Respond: apierror.Respond},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			// The web app signs in with a session cookie, so the API runs the same
			// cookie, session, CSRF, and auth middleware as web pages...
			m.API.Append(m.Web...)
			// The app and API may sit on sibling subdomains (app.example.com, api.example.com)...
			m.Replace(middleware.ValidateCSRFToken{AllowSameSite: true})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Ticks:     commands.Ticks,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}, nil
}

func configure(cfg *config.Config, env *config.Env) {
	if r2 := filestore.R2(env); r2 != nil {
		cfg.Filesystems.Disks[filestore.R2Disk] = *r2
	}
}
