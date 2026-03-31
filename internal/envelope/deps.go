package envelope

// Import dependencies needed by the envelope system so they remain in go.mod.
// These will be used by implementation code in subsequent tasks:
// - modernc.org/sqlite: pure-Go SQLite driver for metrics store
// - pgregory.net/rapid: property-based testing framework

import (
	_ "modernc.org/sqlite"
	_ "pgregory.net/rapid"
)
