package services

import (
	"context"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/support/cvparse"
	"app/support/filestore"
)

type Services struct {
	// FrontendURL is the web app's origin, for links in emails and redirects after Google sign-in.
	FrontendURL string
	// CV reads uploaded CVs into a profile. Nil without ANTHROPIC_API_KEY, and the
	// user then fills the profile in by hand.
	CV cvparse.Parser
	// Files holds users' uploads on the backend STORAGE_DRIVER picks.
	Files filestore.Store
	// StorageDriver names the backend Files uses: local, r2 or cloudinary.
	StorageDriver string
	// GooglePickerKey is the browser API key the Google Picker needs to show
	// people's Drive files. Empty hides "Add from Google Drive".
	GooglePickerKey string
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
		FrontendURL:     strings.TrimRight(env.String("FRONTEND_URL", "http://localhost:5173"), "/"),
		Files:           files,
		StorageDriver:   env.String("STORAGE_DRIVER", "local"),
		GooglePickerKey: env.String("GOOGLE_PICKER_API_KEY", ""),
		Admin: AdminAccount{
			Email:    strings.ToLower(env.String("ADMIN_EMAIL", "admin@njia.it")),
			Password: env.String("ADMIN_PASSWORD", "Njia@2026"),
		},
	}
	if key := env.String("ANTHROPIC_API_KEY", ""); key != "" {
		s.CV = cvparse.NewClaude(key)
	}
	return s
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
