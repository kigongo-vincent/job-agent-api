package dburl

import (
	"net/url"
	"testing"

	"go.laravel.com/config"
)

func TestFromEnvKeepsAnyPassword(t *testing.T) {
	const password = `p@ss/w#rd:?% +&`
	got := FromEnv(config.NewEnv(map[string]string{
		"DB_HOST": "db.example.com", "DB_PORT": "6543", "DB_DATABASE": "njia", "DB_USERNAME": "app", "DB_PASSWORD": password, "DB_SSLMODE": "require",
	}))
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := u.User.Password(); p != password {
		t.Errorf("password = %q", p)
	}
	if u.Host != "db.example.com:6543" || u.Path != "/njia" || u.User.Username() != "app" || u.Query().Get("sslmode") != "require" {
		t.Errorf("url = %s", got)
	}
}

func TestFromEnvWithoutAHost(t *testing.T) {
	if got := FromEnv(config.NewEnv(map[string]string{"DB_PASSWORD": "x"})); got != "" {
		t.Errorf("url = %q, want none", got)
	}
}
