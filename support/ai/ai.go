// Package ai prices AI usage so the app can meter it per user.
package ai

import "strings"

// Usage is the tokens one Claude call used, and the model that answered.
type Usage struct {
	Model      string
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	// WebSearches is how many web searches the call ran, billed per search.
	WebSearches int64
	// Price, when set, is the provider's own rate and replaces the table.
	Price *Price
}

// WebSearchMicros is one web search: $10 per thousand.
const WebSearchMicros = 10_000

// Price is US dollars per million tokens.
type Price struct{ Input, Output float64 }

// price is US dollars per million tokens.
type price struct{ input, output, cacheRead float64 }

// prices lists the models a call can end up on, including the ones a
// server-side fallback may answer with. Cache writes cost 1.25x input.
var prices = map[string]price{
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-opus-5":     {5, 25, 0.50},
	"claude-opus-4-8":   {5, 25, 0.50},
	"claude-opus-4-7":   {5, 25, 0.50},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-sonnet-5":   {2, 10, 0.20},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01},
}

// unknown prices a model missing from the table at the dearest Opus rate, so
// a cap is never undercounted.
var unknown = price{5, 25, 0.50}

// CostMicros is what u cost, in millionths of a US dollar.
func CostMicros(u Usage) int64 {
	searches := u.WebSearches * WebSearchMicros
	if u.Price != nil {
		return searches + int64(float64(u.Input)*u.Price.Input+float64(u.Output)*u.Price.Output)
	}
	p, ok := prices[u.Model]
	if !ok {
		for name, candidate := range prices {
			if strings.HasPrefix(u.Model, name) {
				p, ok = candidate, true
				break
			}
		}
	}
	if !ok {
		p = unknown
	}
	// Dollars per million tokens equals micro-dollars per token.
	return searches + int64(float64(u.Input)*p.input+float64(u.Output)*p.output+float64(u.CacheRead)*p.cacheRead+float64(u.CacheWrite)*p.input*1.25)
}
