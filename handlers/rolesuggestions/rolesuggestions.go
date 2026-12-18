package rolesuggestions

import (
	"go.laravel.com/web"

	"app/support/markets"
)

func Index(r *web.Request) *web.Response {
	return web.JSON(markets.SuggestRoles(r.URL.Query().Get("q")))
}
