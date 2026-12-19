package main

import (
	// Embeds the time zone database, so America/New_York loads even in an image without one
	// (the bars window rules depend on it).
	_ "time/tzdata"

	"github.com/CypherZox/sarwa_mini_trading/backend-service/services/trading/internal/app"
)

func main() {
	app.New().Run()
}
