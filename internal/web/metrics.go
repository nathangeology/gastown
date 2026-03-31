package web

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/steveyegge/gastown/internal/metrics"
)

// MetricsHandler serves the metrics dashboard and API endpoints.
//
//   - GET /metrics         → HTML dashboard page with embedded JS charts
//   - GET /metrics/latest  → JSON of current metric values for all categories
//   - GET /metrics/history → time-series data for a specific metric
type MetricsHandler struct {
	aggregator *metrics.Aggregator
}

// NewMetricsHandler creates a MetricsHandler backed by the given aggregator.
func NewMetricsHandler(agg *metrics.Aggregator) *MetricsHandler {
	return &MetricsHandler{aggregator: agg}
}

// ServeHTTP dispatches to the appropriate handler based on the URL path.
func (h *MetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	switch r.URL.Path {
	case "/metrics/latest":
		h.handleLatest(w, r)
	case "/metrics/history":
		h.handleHistory(w, r)
	case "/metrics", "/metrics/":
		h.handleDashboard(w, r)
	default:
		http.NotFound(w, r)
	}
}

// handleLatest returns the most recent value for every metric as JSON.
func (h *MetricsHandler) handleLatest(w http.ResponseWriter, _ *http.Request) {
	latest, err := h.aggregator.Latest()
	if err != nil {
		log.Printf("metrics: latest: %v", err)
		http.Error(w, "failed to fetch latest metrics", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(latest); err != nil {
		log.Printf("metrics: encode latest: %v", err)
	}
}

// handleHistory returns time-series data for a single metric.
// Query params: name (required), from (RFC3339), to (RFC3339).
func (h *MetricsHandler) handleHistory(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "missing required query parameter: name", http.StatusBadRequest)
		return
	}

	// Default time range: last 24 hours.
	now := time.Now()
	from := now.Add(-24 * time.Hour)
	to := now

	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			http.Error(w, "invalid 'from' parameter: expected RFC3339", http.StatusBadRequest)
			return
		}
		from = t
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			http.Error(w, "invalid 'to' parameter: expected RFC3339", http.StatusBadRequest)
			return
		}
		to = t
	}

	points, err := h.aggregator.Query(name, from, to)
	if err != nil {
		log.Printf("metrics: history query %q: %v", name, err)
		http.Error(w, "failed to query metric history", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(points); err != nil {
		log.Printf("metrics: encode history: %v", err)
	}
}

// handleDashboard renders the HTML metrics dashboard page.
func (h *MetricsHandler) handleDashboard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(metricsDashboardHTML))
}

// RegisterMetricsRoutes registers the metrics endpoints on the given mux.
// If agg is nil the routes are not registered (metrics disabled).
func RegisterMetricsRoutes(mux *http.ServeMux, agg *metrics.Aggregator) {
	if agg == nil {
		return
	}
	handler := NewMetricsHandler(agg)
	mux.Handle("/metrics/latest", handler)
	mux.Handle("/metrics/history", handler)
	mux.Handle("/metrics", handler)
	mux.Handle("/metrics/", handler)
}

// metricsDashboardHTML is the embedded HTML page for the metrics dashboard.
// It uses inline JavaScript to poll /metrics/latest every 10 seconds and
// render simple SVG sparkline charts for each metric category.
const metricsDashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Gas Town Metrics</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f1117; color: #e0e0e0; padding: 1rem; }
  h1 { font-size: 1.4rem; margin-bottom: 0.5rem; color: #f0c040; }
  .updated { font-size: 0.75rem; color: #888; margin-bottom: 1rem; }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: 1rem; margin-bottom: 1.5rem; }
  .card { background: #1a1d27; border: 1px solid #2a2d37; border-radius: 8px; padding: 1rem; }
  .card h2 { font-size: 0.85rem; text-transform: uppercase; letter-spacing: 0.05em; color: #888; margin-bottom: 0.75rem; }
  .metric { display: flex; justify-content: space-between; align-items: baseline; padding: 0.3rem 0; border-bottom: 1px solid #2a2d37; }
  .metric:last-child { border-bottom: none; }
  .metric-name { font-size: 0.8rem; color: #bbb; }
  .metric-value { font-size: 1.1rem; font-weight: 600; color: #fff; font-variant-numeric: tabular-nums; }
  .section-title { font-size: 1rem; color: #ccc; margin: 1.5rem 0 0.75rem; }
  .range-bar { margin-bottom: 1rem; }
  .range-bar button { background: #1a1d27; border: 1px solid #2a2d37; color: #bbb; padding: 0.3rem 0.8rem; margin-right: 0.25rem; border-radius: 4px; cursor: pointer; font-size: 0.75rem; }
  .range-bar button.active { background: #2a2d37; color: #f0c040; border-color: #f0c040; }
  .chart-area { background: #1a1d27; border: 1px solid #2a2d37; border-radius: 8px; padding: 1rem; margin-bottom: 1rem; min-height: 120px; }
  .chart-area h3 { font-size: 0.8rem; color: #888; margin-bottom: 0.5rem; }
  svg.spark { width: 100%; height: 60px; }
  .spark polyline { fill: none; stroke: #f0c040; stroke-width: 1.5; }
  .spark .area { fill: rgba(240,192,64,0.1); stroke: none; }
  .no-data { color: #555; font-size: 0.75rem; font-style: italic; }
  .status-dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-right: 6px; }
  .status-ok { background: #4caf50; }
  .status-warn { background: #ff9800; }
  .status-err { background: #f44336; }
  a { color: #f0c040; text-decoration: none; }
  a:hover { text-decoration: underline; }
  .back-link { display: inline-block; margin-bottom: 1rem; font-size: 0.8rem; }
</style>
</head>
<body>
<a class="back-link" href="/">&larr; Dashboard</a>
<h1>&#9881; Gas Town Metrics</h1>
<div class="updated" id="lastUpdate">Loading&hellip;</div>

<div class="grid" id="cards"></div>

<div class="section-title">History</div>
<div class="range-bar" id="rangeBar">
  <button data-hours="1" class="active">1h</button>
  <button data-hours="24">24h</button>
  <button data-hours="168">7d</button>
  <button data-hours="720">30d</button>
</div>
<div id="charts"></div>

<script>
(function() {
  var rangeHours = 1;
  var latestData = {};
  var historyCache = {};

  // Category display order and friendly names.
  var categories = {
    throughput: "Throughput",
    quality: "Quality",
    cost: "Cost",
    health: "Health"
  };

  // Friendly metric display names.
  var friendlyNames = {
    beads_closed_per_hour: "Beads Closed / hr",
    convoys_landed_per_day: "Convoys Landed / day",
    mean_time_to_close: "Mean Time to Close (hrs)",
    review_pass_rate: "Review Pass Rate",
    cycle_count_distribution: "Avg Review Cycles",
    merge_conflict_rate: "Merge Conflict Rate",
    tokens_per_bead: "Tokens / Bead",
    dollars_per_convoy: "$ / Convoy",
    cost_per_role_per_day: "Cost / Role / Day",
    polecat_completion_rate: "Polecat Completion Rate",
    agent_uptime: "Agent Uptime %",
    dolt_latency_p50: "Dolt Latency p50 (ms)",
    dolt_latency_p95: "Dolt Latency p95 (ms)",
    escalation_rate: "Escalation Rate",
    stranded_convoy_count: "Stranded Convoys"
  };

  function formatValue(name, val) {
    if (name.indexOf("rate") !== -1 || name === "polecat_completion_rate") {
      return (val * 100).toFixed(1) + "%";
    }
    if (name === "agent_uptime") return val.toFixed(1) + "%";
    if (name.indexOf("dollar") !== -1 || name.indexOf("cost") !== -1) return "$" + val.toFixed(2);
    if (val === Math.floor(val)) return val.toString();
    return val.toFixed(2);
  }

  function healthDot(name, val) {
    if (name === "escalation_rate" && val > 0.2) return "status-err";
    if (name === "stranded_convoy_count" && val > 0) return "status-warn";
    if (name === "polecat_completion_rate" && val < 0.8) return "status-warn";
    if (name === "agent_uptime" && val < 90) return "status-warn";
    return "status-ok";
  }

  function renderCards(data) {
    var grouped = {};
    for (var cat in categories) grouped[cat] = [];
    for (var key in data) {
      var pt = data[key];
      if (pt && pt.category && grouped[pt.category]) {
        grouped[pt.category].push(pt);
      }
    }
    var html = "";
    for (var cat in categories) {
      html += '<div class="card"><h2>' + categories[cat] + "</h2>";
      var items = grouped[cat];
      if (!items || items.length === 0) {
        html += '<div class="no-data">No data yet</div>';
      } else {
        for (var i = 0; i < items.length; i++) {
          var m = items[i];
          var dot = cat === "health" ? '<span class="status-dot ' + healthDot(m.name, m.value) + '"></span>' : "";
          html += '<div class="metric"><span class="metric-name">' + dot + (friendlyNames[m.name] || m.name) + '</span>';
          html += '<span class="metric-value">' + formatValue(m.name, m.value) + "</span></div>";
        }
      }
      html += "</div>";
    }
    document.getElementById("cards").innerHTML = html;
  }

  function sparkSVG(points) {
    if (!points || points.length === 0) return '<div class="no-data">No history</div>';
    var vals = [];
    for (var i = 0; i < points.length; i++) vals.push(points[i].value);
    var min = Math.min.apply(null, vals);
    var max = Math.max.apply(null, vals);
    if (max === min) { max = min + 1; }
    var w = 300, h = 60, pad = 2;
    var step = vals.length > 1 ? (w - 2 * pad) / (vals.length - 1) : 0;
    var coords = [];
    for (var i = 0; i < vals.length; i++) {
      var x = pad + i * step;
      var y = h - pad - ((vals[i] - min) / (max - min)) * (h - 2 * pad);
      coords.push(x.toFixed(1) + "," + y.toFixed(1));
    }
    var line = coords.join(" ");
    var area = coords.join(" ") + " " + (pad + (vals.length - 1) * step).toFixed(1) + "," + (h - pad) + " " + pad + "," + (h - pad);
    return '<svg class="spark" viewBox="0 0 ' + w + " " + h + '" preserveAspectRatio="none">' +
      '<polygon class="area" points="' + area + '"/>' +
      '<polyline points="' + line + '"/></svg>';
  }

  function renderCharts() {
    var html = "";
    for (var key in latestData) {
      var pts = historyCache[key];
      html += '<div class="chart-area"><h3>' + (friendlyNames[key] || key) + "</h3>" + sparkSVG(pts) + "</div>";
    }
    document.getElementById("charts").innerHTML = html || '<div class="no-data">No metrics available</div>';
  }

  function fetchLatest() {
    fetch("/metrics/latest").then(function(r) { return r.json(); }).then(function(data) {
      latestData = data || {};
      renderCards(latestData);
      document.getElementById("lastUpdate").textContent = "Updated " + new Date().toLocaleTimeString();
    }).catch(function(err) {
      document.getElementById("lastUpdate").textContent = "Update failed: " + err;
    });
  }

  function fetchHistory() {
    var now = new Date();
    var from = new Date(now.getTime() - rangeHours * 3600 * 1000);
    var keys = Object.keys(latestData);
    if (keys.length === 0) { renderCharts(); return; }
    var pending = keys.length;
    for (var i = 0; i < keys.length; i++) {
      (function(k) {
        fetch("/metrics/history?name=" + encodeURIComponent(k) +
              "&from=" + from.toISOString() + "&to=" + now.toISOString())
          .then(function(r) { return r.json(); })
          .then(function(pts) { historyCache[k] = pts; })
          .catch(function() { historyCache[k] = []; })
          .finally(function() { pending--; if (pending === 0) renderCharts(); });
      })(keys[i]);
    }
  }

  // Range bar click handler.
  document.getElementById("rangeBar").addEventListener("click", function(e) {
    if (e.target.tagName !== "BUTTON") return;
    rangeHours = parseInt(e.target.getAttribute("data-hours"), 10);
    var btns = document.getElementById("rangeBar").querySelectorAll("button");
    for (var i = 0; i < btns.length; i++) btns[i].className = "";
    e.target.className = "active";
    fetchHistory();
  });

  // Initial load.
  fetchLatest();
  setTimeout(fetchHistory, 500);

  // Auto-refresh every 10 seconds (Requirement 13.4).
  setInterval(function() { fetchLatest(); fetchHistory(); }, 10000);
})();
</script>
</body>
</html>
`
