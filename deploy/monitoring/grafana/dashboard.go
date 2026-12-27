package main

import "fmt"

type query struct{ expr, legend string }

// panel is one box. Width is out of 24.
type panel struct {
	kind, title   string // Grafana's panel type, and the heading
	width, height int
	source        source
	queries       []query
	unit          string
	max           float64 // 0: fits itself
	goodFrom      float64 // a single number turns green from here; 0: always neutral
	badFrom       float64 // … or red from here
}

const (
	inJobRadar = `cluster="$cluster", namespace="job-radar"`
	programs   = `container=~"api|matcher|notifier|postgres"`
)

func perDay(selector, filter string) string {
	return fmt.Sprintf(`sum(count_over_time({%s, %s} %s [24h])) or vector(0)`, inJobRadar, selector, filter)
}

func sumOf(selector, message, field, span string) string {
	return fmt.Sprintf(`sum(sum_over_time({%s, %s} |= "%s" | json | unwrap %s [%s]))`, inJobRadar, selector, message, field, span)
}

var panels = []panel{
	{kind: "stat", title: "Programs running, of 4", width: 4, height: 4, goodFrom: 4, queries: []query{
		{`count(count by (container) (container_memory_working_set_bytes{` + inJobRadar + `, ` + programs + `})) or vector(0)`, ""}}},
	{kind: "stat", title: "Scans, last 24 hours", width: 4, height: 4, source: logs, queries: []query{
		{perDay(`container="scanner"`, `|= "scan finished"`), ""}}},
	{kind: "stat", title: "New jobs, last 24 hours", width: 4, height: 4, source: logs, queries: []query{
		{sumOf(`container="scanner"`, "company scanned", "new", "24h") + " or vector(0)", ""}}},
	{kind: "stat", title: "Alert emails, last 24 hours", width: 4, height: 4, source: logs, queries: []query{
		{sumOf(`container="notifier"`, "notify round finished", "emails_sent", "24h") + " or vector(0)", ""}}},
	{kind: "stat", title: "Sign-ups, last 24 hours", width: 4, height: 4, source: logs, queries: []query{
		{perDay(`container="api"`, `|= "\"path\":\"/api/signup\",\"status\":202"`), ""}}},
	{kind: "stat", title: "Errors, last 24 hours", width: 4, height: 4, source: logs, badFrom: 1, queries: []query{
		{perDay(`level="error"`, `!= "site asks for a browser check"`), ""}}},

	{kind: "alertlist", title: "Alerts now", width: 8, height: 8},
	{kind: "timeseries", title: "Website requests", width: 8, height: 8, source: logs, queries: []query{
		{`sum(count_over_time({` + inJobRadar + `, container="api"} |= "\"msg\":\"request\"" [$__auto]))`, "All"},
		{`sum(count_over_time({` + inJobRadar + `, container="api"} |= "\"msg\":\"request\"" |~ "\"status\":5[0-9][0-9]" [$__auto]))`, "Failed on our side"}}},
	{kind: "timeseries", title: "Emails and matches", width: 8, height: 8, source: logs, queries: []query{
		{sumOf(`container="notifier"`, "notify round finished", "emails_sent", "$__auto"), "Emails sent"},
		{sumOf(`container="notifier"`, "notify round finished", "failed", "$__auto"), "Emails failed"},
		{sumOf(`container="matcher"`, "match finished", "new_matches", "$__auto"), "New matches"}}},

	{kind: "timeseries", title: "Server", width: 8, height: 8, unit: "percentunit", max: 1, queries: []query{
		{`max(container_memory_working_set_bytes{cluster="$cluster", container=""}) / max(machine_memory_bytes{cluster="$cluster"})`, "Memory"},
		{`max(rate(container_cpu_usage_seconds_total{cluster="$cluster", container=""}[5m])) / max(machine_cpu_cores{cluster="$cluster"})`, "Processor"},
		{`max by (device) (container_fs_usage_bytes{cluster="$cluster"} / (container_fs_limit_bytes{cluster="$cluster"} > 0))`, "Disk {{device}}"}}},
	{kind: "timeseries", title: "Memory, as a share of each program's limit", width: 8, height: 8, unit: "percentunit", max: 1, queries: []query{
		{`max by (container) (container_memory_working_set_bytes{` + inJobRadar + `, container!=""} / (container_spec_memory_limit_bytes{` + inJobRadar + `, container!=""} > 0))`, "{{container}}"}}},
	{kind: "timeseries", title: "Processor by namespace, in cores", width: 8, height: 8, queries: []query{
		{`sum by (namespace) (rate(container_cpu_usage_seconds_total{cluster="$cluster", container!=""}[5m]))`, "{{namespace}}"}}},

	{kind: "timeseries", title: "Database size", width: 8, height: 8, unit: "bytes", queries: []query{
		{`max by (datname) (cnpg_pg_database_size_bytes{cluster="$cluster", datname="jobradar"})`, "{{datname}}"}}},
	{kind: "timeseries", title: "Database connections", width: 8, height: 8, queries: []query{
		{`sum(cnpg_backends_total{cluster="$cluster"})`, "Open"}}},
	{kind: "timeseries", title: "Company pages that couldn't be read", width: 8, height: 8, source: logs, queries: []query{
		{`sum by (ats) (count_over_time({` + inJobRadar + `, container="scanner"} |~ "fetch failed|site asks for a browser check" | json ats [$__auto]))`, "{{ats}}"}}},

	{kind: "timeseries", title: "Hours since the last full backup", width: 8, height: 8, queries: []query{
		{`(time() - max(barman_cloud_cloudnative_pg_io_last_available_backup_timestamp{cluster="$cluster"} > 0)) / 3600`, "Cloudflare R2"}}},
	{kind: "timeseries", title: "Changes waiting to be backed up", width: 8, height: 8, queries: []query{
		{`max(cnpg_collector_pg_wal_archive_status{cluster="$cluster", value="ready"})`, "Files"}}},
	{kind: "stat", title: "Second copies, last 24 hours", width: 8, height: 8, source: logs, goodFrom: 1, queries: []query{
		{perDay(`container="upload"`, `|= "second copy uploaded"`), ""}}},

	{kind: "logs", title: "Warnings and errors", width: 24, height: 12, source: logs, queries: []query{
		{`{cluster="$cluster", level=~"warn|warning|error|fatal"}`, ""}}},
}

func dashboard(uids map[source]string) object {
	var boxes []object
	x, y, row := 0, 0, 0
	for i, p := range panels {
		if x+p.width > 24 {
			x, y = 0, y+row
		}
		boxes = append(boxes, p.box(i+1, x, y, uids))
		x, row = x+p.width, p.height
	}
	return object{
		"uid": folderUID, "title": "job-radar", "schemaVersion": 41, "editable": false, "timezone": "browser",
		"refresh": "5m", "time": object{"from": "now-24h", "to": "now"}, "panels": boxes,
		"templating": object{"list": []object{{
			"name": "cluster", "label": "Server", "type": "query", "refresh": 1,
			"datasource": dataSource(metrics, uids),
			"definition": "label_values(up, cluster)",
			"query":      object{"refId": "clusters", "query": "label_values(up, cluster)"},
		}}},
	}
}

func dataSource(s source, uids map[source]string) object {
	kind := "prometheus"
	if s == logs {
		kind = "loki"
	}
	return object{"type": kind, "uid": uids[s]}
}

func (p panel) box(id, x, y int, uids map[source]string) object {
	targets := make([]object, 0, len(p.queries))
	for i, q := range p.queries {
		t := target(string(rune('A'+i)), p.source, q.expr, q.legend, p.kind == "stat")
		t["datasource"] = dataSource(p.source, uids)
		targets = append(targets, t)
	}

	defaults := object{"unit": p.unit, "min": 0}
	if p.max > 0 {
		defaults["max"] = p.max
	}
	color := func(c string, from any) object { return object{"color": c, "value": from} }
	steps := []object{color("text", nil)}
	switch {
	case p.goodFrom > 0:
		steps = []object{color("red", nil), color("green", p.goodFrom)}
	case p.badFrom > 0:
		steps = []object{color("green", nil), color("red", p.badFrom)}
	}
	defaults["thresholds"] = object{"mode": "absolute", "steps": steps}

	options := object{}
	switch p.kind {
	case "stat":
		defaults["color"] = object{"mode": "thresholds"}
		options = object{"graphMode": "none", "reduceOptions": object{"calcs": []string{"lastNotNull"}}}
	case "timeseries":
		defaults["custom"] = object{"fillOpacity": 10, "showPoints": "never", "spanNulls": false}
		options = object{"legend": object{"displayMode": "list", "placement": "bottom"}, "tooltip": object{"mode": "multi"}}
	case "logs":
		options = object{"showTime": true, "wrapLogMessage": true, "enableLogDetails": true, "sortOrder": "Descending"}
	case "alertlist":
		options = object{"maxItems": 20, "stateFilter": object{"firing": true, "pending": true, "error": true}}
	}

	return object{
		"id": id, "type": p.kind, "title": p.title, "targets": targets, "options": options,
		"datasource":  dataSource(p.source, uids),
		"gridPos":     object{"x": x, "y": y, "w": p.width, "h": p.height},
		"fieldConfig": object{"defaults": defaults, "overrides": []object{}},
	}
}
