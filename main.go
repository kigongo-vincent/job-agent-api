package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/actions"
	"app/bootstrap"
	"app/services"
)

func main() {
	app, err := laravel.New(bootstrap.Options())
	if err != nil {
		// Let Run print the startup error the usual way.
		laravel.Run(bootstrap.Options())
		return
	}
	if serving(os.Args[1:]) {
		ensureAdmin(app)
	}
	err = app.Run(context.Background())
	_ = app.Close()
	if err == nil {
		return
	}

	code := 1
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		code, err = exit.Code, exit.Err
	}
	if err != nil {
		console.New(nil, os.Stdout, os.Stderr).Error(err.Error())
	}
	os.Exit(code)
}

// serving reports whether the process will run the web server: no command,
// only flags, or "serve".
func serving(args []string) bool {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			return arg == "serve"
		}
	}

	return true
}

// ensureAdmin never stops the server from starting: before the first
// migration there is no users table yet, so it only logs why it skipped.
func ensureAdmin(app *laravel.App) {
	ctx := app.Context(context.Background())
	created, err := actions.EnsureAdmin(ctx)
	switch {
	case err != nil:
		slog.Warn("admin account not checked", "error", err)
	case created:
		slog.Info("admin account created", "email", services.From(ctx).Admin.Email)
	}
}
