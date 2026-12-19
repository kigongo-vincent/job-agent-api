package bootstrap

import (
	"os"
	"strings"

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
	"app/support/dburl"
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
			// The proxy that handles HTTPS says who the visitor is and that they came
			// over HTTPS. "*" trusts whichever proxy calls, so only set it when the
			// port isn't open to the internet.
			if proxies := os.Getenv("TRUSTED_PROXIES"); proxies != "" {
				m.Proxies = strings.Split(proxies, ",")
			}
			m.Web.Append(auth.Session[models.User]{})
			// The web app signs in with a session cookie, so the API runs the same
			// cookie, session, CSRF, and auth middleware as web pages...
			m.API.Append(m.Web...)
			// The app and API may sit on sibling subdomains (app.example.com, api.example.com)...
			m.Replace(middleware.ValidateCSRFToken{AllowSameSite: true})
			// ...so the browser may send the cookie from the app's address, and no other.
			m.Replace(middleware.HandleCORS{
				AllowedOrigins:   []string{services.FrontendURL(os.Getenv("FRONTEND_URL"))},
				AllowCredentials: true,
			})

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
	// DATABASE_URL, when set, wins over the separate DB_ settings.
	if cfg.Database.URL == "" {
		cfg.Database.URL = dburl.FromEnv(env)
	}
	if r2 := filestore.R2(env); r2 != nil {
		cfg.Filesystems.Disks[filestore.R2Disk] = *r2
	}
}
