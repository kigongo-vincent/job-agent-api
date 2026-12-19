// Package dburl builds the database's address from separate settings.
package dburl

import (
	"net"
	"net/url"

	"go.laravel.com/config"
)

// FromEnv returns the Postgres URL that the DB_HOST, DB_PORT, DB_DATABASE,
// DB_USERNAME, DB_PASSWORD, and DB_SSLMODE settings describe, or "" when
// DB_HOST isn't set. The password may contain any characters.
func FromEnv(env *config.Env) string {
	host := env.String("DB_HOST", "")
	if host == "" {
		return ""
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(env.String("DB_USERNAME", "njia_app"), env.String("DB_PASSWORD", "")),
		Host:     net.JoinHostPort(host, env.String("DB_PORT", "5432")),
		Path:     "/" + env.String("DB_DATABASE", "njia_app"),
		RawQuery: url.Values{"sslmode": {env.String("DB_SSLMODE", "disable")}}.Encode(),
	}

	return u.String()
}
