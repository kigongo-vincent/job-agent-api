package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/cvparse"
	"app/support/filestore"
	"app/support/formfill"
	"app/support/jobsearch"
)

type Services struct {
	// Env is the environment the app started with; saved secrets override it.
	Env *config.Env
	// FrontendURL is the web app's origin, for links in emails and redirects after Google sign-in.
	FrontendURL string
	// CV, when set, replaces the provider admins chose; tests set a fake.
	CV cvparse.Parser
	// JobSearch, when set, replaces the web job search; tests set a fake.
	JobSearch jobsearch.Finder
	// Browser fills in employers' web forms. Nil when no browser is set up, and
	// users finish those applications themselves.
	Browser formfill.Browser
	// Sites checks whether an employer's page may be shown inside the app.
	Sites formfill.Sites
	// Files holds users' uploads on the backend STORAGE_DRIVER picks.
	Files filestore.Store
	// StorageDriver names the backend Files uses: local, r2 or cloudinary.
	StorageDriver string
	// Admin is the account the server creates on start when it doesn't exist yet.
	Admin AdminAccount
}

type AdminAccount struct {
	Email    string
	Password string
}

func New(env *config.Env, app *laravel.App) Services {
	files, err := filestore.New(env)
	if err != nil {
		// A misconfigured store would lose uploads, so refuse to start.
		panic(err)
	}
	s := Services{
		Env:           env,
		FrontendURL:   FrontendURL(env.String("FRONTEND_URL", "")),
		Files:         files,
		StorageDriver: env.String("STORAGE_DRIVER", "local"),
		Admin: AdminAccount{
			Email:    strings.ToLower(env.String("ADMIN_EMAIL", "admin@njia.it")),
			Password: env.String("ADMIN_PASSWORD", "Njia@2026"),
		},
	}
	if address := env.String("BROWSER_URL", ""); address != "" {
		s.Browser = &formfill.Chrome{URL: address, Host: env.String("BROWSER_SEES_HOST", "")}
	}

	return s
}

// FrontendURL returns the web app's address as browsers send it in Origin, from
// FRONTEND_URL's value.
func FrontendURL(value string) string {
	if value == "" {
		value = "http://localhost:5173"
	}

	return strings.TrimRight(value, "/")
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
