package metrics

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Store is a SQLite-backed time-series store for metrics.
type Store struct {
	db *sql.DB
}

// NewStore opens (or creates) the SQLite database at dbPath and
// ensures the schema is up to date.
func NewStore(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("metrics: create dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("metrics: open db: %w", err)
	}

	// Enable WAL mode for better concurrent read performance.
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("metrics: set WAL: %w", err)
	}

	if err := createSchema(db); err != nil {
		db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}

func createSchema(db *sql.DB) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS metrics (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp TEXT NOT NULL,
    category TEXT NOT NULL,
    metric_name TEXT NOT NULL,
    value REAL NOT NULL,
    labels TEXT DEFAULT '{}',
    UNIQUE(timestamp, category, metric_name, labels)
);

CREATE INDEX IF NOT EXISTS idx_metrics_time ON metrics(timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_category ON metrics(category, metric_name);
`
	_, err := db.Exec(ddl)
	if err != nil {
		return fmt.Errorf("metrics: create schema: %w", err)
	}
	return nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// Write inserts a metric data point and prunes rows older than 30 days.
func (s *Store) Write(timestamp time.Time, category, name string, value float64, labels map[string]string) error {
	// Guard against non-finite float values that corrupt Dolt/SQLite storage.
	// A +Inf value in a double column poisons all subsequent reads, causing
	// queries to hang and cascading into full system freezes (UE+ processes).
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return fmt.Errorf("metrics: refusing to write non-finite value %v for %s (would corrupt storage)", value, name)
	}

	labelsJSON, err := json.Marshal(labels)
	if err != nil {
		return fmt.Errorf("metrics: marshal labels: %w", err)
	}

	_, err = s.db.Exec(
		`INSERT OR REPLACE INTO metrics (timestamp, category, metric_name, value, labels)
		 VALUES (?, ?, ?, ?, ?)`,
		timestamp.Format(time.RFC3339), category, name, value, string(labelsJSON),
	)
	if err != nil {
		return fmt.Errorf("metrics: write: %w", err)
	}

	return s.prune()
}

// Query returns all data points for the given metric name within [from, to].
func (s *Store) Query(name string, from, to time.Time) ([]MetricPoint, error) {
	rows, err := s.db.Query(
		`SELECT timestamp, category, metric_name, value, labels
		 FROM metrics
		 WHERE metric_name = ? AND timestamp >= ? AND timestamp <= ?
		 ORDER BY timestamp ASC`,
		name, from.Format(time.RFC3339), to.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("metrics: query: %w", err)
	}
	defer rows.Close()

	return scanPoints(rows)
}

// Latest returns the most recent data point for each distinct metric name.
func (s *Store) Latest() (map[string]MetricPoint, error) {
	rows, err := s.db.Query(
		`SELECT m.timestamp, m.category, m.metric_name, m.value, m.labels
		 FROM metrics m
		 INNER JOIN (
		     SELECT metric_name, MAX(timestamp) AS max_ts
		     FROM metrics
		     GROUP BY metric_name
		 ) latest ON m.metric_name = latest.metric_name AND m.timestamp = latest.max_ts`,
	)
	if err != nil {
		return nil, fmt.Errorf("metrics: latest: %w", err)
	}
	defer rows.Close()

	points, err := scanPoints(rows)
	if err != nil {
		return nil, err
	}

	result := make(map[string]MetricPoint, len(points))
	for _, p := range points {
		result[p.Name] = p
	}
	return result, nil
}

// prune deletes rows with timestamps older than 30 days.
func (s *Store) prune() error {
	cutoff := time.Now().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	_, err := s.db.Exec(`DELETE FROM metrics WHERE timestamp < ?`, cutoff)
	if err != nil {
		return fmt.Errorf("metrics: prune: %w", err)
	}
	return nil
}

// scanPoints reads MetricPoint values from a *sql.Rows.
func scanPoints(rows *sql.Rows) ([]MetricPoint, error) {
	var points []MetricPoint
	for rows.Next() {
		var (
			tsStr      string
			category   string
			name       string
			value      float64
			labelsJSON string
		)
		if err := rows.Scan(&tsStr, &category, &name, &value, &labelsJSON); err != nil {
			return nil, fmt.Errorf("metrics: scan: %w", err)
		}
		ts, err := time.Parse(time.RFC3339, tsStr)
		if err != nil {
			return nil, fmt.Errorf("metrics: parse timestamp: %w", err)
		}
		var labels map[string]string
		if err := json.Unmarshal([]byte(labelsJSON), &labels); err != nil {
			return nil, fmt.Errorf("metrics: unmarshal labels: %w", err)
		}
		points = append(points, MetricPoint{
			Timestamp: ts,
			Category:  category,
			Name:      name,
			Value:     value,
			Labels:    labels,
		})
	}
	return points, rows.Err()
}
