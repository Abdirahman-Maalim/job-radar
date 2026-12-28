package main

import "strings"

const runbooks = "https://github.com/Abdirahman-Maalim/job-radar/blob/main/docs/runbooks.md#"

type source int

const (
	metrics source = iota // PromQL
	logs                  // LogQL
)

// alert fires when its query returns more than Above, without a break, for For. A query that
// returns nothing means all is well, so a laptop that sleeps raises no alarm.
type alert struct {
	ID      string
	Title   string // also the heading in docs/runbooks.md
	Source  source
	Query   string
	Above   float64
	For     string
	Urgent  bool
	Summary string
}

type group struct {
	Name    string
	Seconds int
	Alerts  []alert
}

func notRunning(id, title, container, summary string) alert {
	return alert{
		ID: id, Title: title, Urgent: true, For: "10m", Summary: summary,
		Query: `max by (cluster) (up{job="kubelet"}) unless on (cluster) ` +
			`container_memory_working_set_bytes{namespace="job-radar", container="` + container + `"}`,
	}
}

var groups = []group{
	{Name: "every-5-minutes", Seconds: 300, Alerts: []alert{
		notRunning("website-down", "The website is not running", "api",
			"No copy of the website is running. Visitors can't open it, sign up or pay."),
		notRunning("matcher-down", "The matcher is not running", "matcher",
			"New jobs are not being matched to people, so no new alert emails go out."),
		notRunning("notifier-down", "The notifier is not running", "notifier",
			"No alert emails are being sent. They wait in the database and go out once it runs."),
		{
			ID: "database-down", Title: "The database is not running", Urgent: true, For: "5m",
			Query:   `max by (cluster) (up{job="kubelet"}) unless on (cluster) (cnpg_collector_up == 1)`,
			Summary: "PostgreSQL gives no sign of life. Everything else needs it.",
		},
		{
			ID: "restarts", Title: "A program keeps restarting", Urgent: true, For: "5m",
			Source: logs, Above: 3,
			Query:   `sum by (cluster) (count_over_time({job="events", namespace="job-radar"} |= "BackOff" [15m]))`,
			Summary: "Kubernetes starts a program again and again, or can't download its image.",
		},
		{
			ID: "website-errors", Title: "The website answers with errors", Urgent: true, For: "0s",
			Source: logs, Above: 5,
			Query: `sum by (cluster) (count_over_time({namespace="job-radar", container="api"} ` +
				`|= "\"msg\":\"request\"" |~ "\"status\":5[0-9][0-9]" != "/readyz" [15m]))`,
			Summary: "More than 5 requests failed on our side in 15 minutes.",
		},
		{
			ID: "signups-failing", Title: "Sign-ups are failing", Urgent: true, For: "0s",
			Source: logs, Above: 2,
			Query: `sum by (cluster) (count_over_time({namespace="job-radar", container="api", level="error"} ` +
				`|~ "signup failed|confirm failed|confirmation email failed" [15m]))`,
			Summary: "People can't sign up, or don't get the email that confirms it.",
		},
		{
			ID: "payments", Title: "A payment needs attention", Urgent: true, For: "0s",
			Source: logs,
			Query: `sum by (cluster) (count_over_time({namespace="job-radar", container="api", level="error"} ` +
				`|~ "checkout: |manage subscription: |paystack webhook" [15m]))`,
			Summary: "Someone couldn't pay, paid and didn't get the paid plan, or wants the money back. The log says which.",
		},
		{
			ID: "payment-signatures", Title: "Payment messages are refused", Urgent: true, For: "0s",
			Source: logs, Above: 3,
			Query: `sum by (cluster) (count_over_time({namespace="job-radar", container="api"} ` +
				`|= "paystack webhook: bad signature" [1h]))`,
			Summary: "Messages in Paystack's name have a wrong signature: a wrong key here, or a stranger trying.",
		},
		{
			ID: "emails-failing", Title: "Alert emails are failing", Urgent: true, For: "0s",
			Source: logs, Above: 2,
			Query:   `sum by (cluster) (count_over_time({namespace="job-radar", container="notifier", level="error"} [15m]))`,
			Summary: "The notifier can't send emails. Unsent jobs stay in the database and go out later.",
		},
		{
			ID: "background-errors", Title: "Background work is failing", For: "0s",
			Source: logs, Above: 2,
			// The browser check is a known, lasting state of one company, logged at every scan.
			Query: `sum by (cluster, container) (count_over_time({namespace="job-radar", ` +
				`container=~"scanner|matcher|migrate", level="error"} != "site asks for a browser check" [30m]))`,
			Summary: "The {{ $labels.container }} logged several errors in 30 minutes.",
		},
		{
			ID: "memory-limit", Title: "A program is close to its memory limit", For: "0s", Above: 0.9,
			// The highest point, because a scan lasts only minutes. PostgreSQL fills its limit with cache.
			Query: `max by (cluster, container) (max_over_time(container_memory_working_set_bytes{namespace="job-radar", container!~"|postgres"}[15m]) ` +
				`/ (max_over_time(container_spec_memory_limit_bytes{namespace="job-radar", container!~"|postgres"}[15m]) > 0))`,
			Summary: "The {{ $labels.container }} used over 90% of the memory it may use. At 100% it is stopped.",
		},
		{
			ID: "backup-old", Title: "The main backup is too old", Urgent: true, For: "2h", Above: 36,
			Query:   `(time() - max by (cluster) (barman_cloud_cloudnative_pg_io_last_available_backup_timestamp)) / 3600`,
			Summary: "The last full backup at Cloudflare R2 is over 36 hours old, or there is none.",
		},
		{
			ID: "backup-changes", Title: "Changes are not reaching the backup", Urgent: true, For: "15m", Above: 10,
			Query:   `max by (cluster) (cnpg_collector_pg_wal_archive_status{value="ready"})`,
			Summary: "Changes pile up on the server's disk because they can't be sent to Cloudflare R2.",
		},
		{
			ID: "server-disk", Title: "The server's disk is filling up", Urgent: true, For: "15m", Above: 0.8,
			Query:   `max by (cluster, device) (container_fs_usage_bytes / (container_fs_limit_bytes > 0))`,
			Summary: "A disk is over 80% full. A full disk stops the database.",
		},
		{
			ID: "server-memory", Title: "The server is short of memory", For: "15m", Above: 0.9,
			Query: `max by (cluster) (container_memory_working_set_bytes{container=""}) ` +
				`/ max by (cluster) (machine_memory_bytes)`,
			Summary: "Over 90% of the server's memory has been in use for 15 minutes.",
		},
		{
			ID: "server-processor", Title: "The server's processor is overloaded", For: "30m", Above: 0.9,
			Query: `max by (cluster) (rate(container_cpu_usage_seconds_total{container=""}[5m])) ` +
				`/ max by (cluster) (machine_cpu_cores)`,
			Summary: "The processor has been over 90% busy for 30 minutes. Everything gets slow.",
		},
		{
			ID: "argocd", Title: "The cluster differs from main", For: "30m",
			Query: `sum by (cluster, name) (argocd_app_info{sync_status!="Synced"} ` +
				`or argocd_app_info{health_status!="Healthy"})`,
			Summary: "ArgoCD can't bring {{ $labels.name }} to what main says, or it isn't healthy.",
		},
	}},
	{Name: "every-hour", Seconds: 3600, Alerts: []alert{
		{
			ID: "scans-missing", Title: "No scan has finished for 3 hours", Urgent: true, For: "0s",
			Source: logs,
			// The matcher reports every 5 minutes: over 30 reports show the server was on all along.
			Query: `(sum by (cluster) (count_over_time({namespace="job-radar", container="matcher"} |= "match finished" [3h])) > 30) ` +
				`unless sum by (cluster) (count_over_time({namespace="job-radar", container="scanner"} |= "scan finished" [3h]))`,
			Summary: "Several scans in a row failed or never started, so no new jobs come in.",
		},
		{
			ID: "second-copy", Title: "The second backup is missing", Urgent: true, For: "0s",
			Source: logs,
			// The export failed and none worked in the same 2 hours, or none was made in 30 hours
			// although the server was on.
			Query: `(sum by (cluster) (count_over_time({job="events", namespace="job-radar"} |= "BackoffLimitExceeded" |= "dump-" [2h])) ` +
				`unless sum by (cluster) (count_over_time({namespace="job-radar", container="upload"} |= "second copy uploaded" [2h]))) ` +
				`or ((sum by (cluster) (count_over_time({namespace="job-radar", container="matcher"} |= "match finished" [30h])) > 330) ` +
				`unless sum by (cluster) (count_over_time({namespace="job-radar", container="upload"} |= "second copy uploaded" [30h])))`,
			Summary: "The nightly export to Backblaze B2 failed. The main backup is separate and may be fine.",
		},
		{
			ID: "metrics-allowance", Title: "Close to the free limit for metrics", For: "0s", Above: 8000,
			Query:   `count({cluster!=""})`,
			Summary: "Over 8,000 of Grafana Cloud's 10,000 free metric series are in use.",
		},
		{
			ID: "logs-allowance", Title: "Close to the free limit for logs", For: "0s", Above: 400e6,
			Source: logs,
			// 50 GB a month is 417 MB in 6 hours.
			Query:   `sum(bytes_over_time({cluster=~".+"}[6h]))`,
			Summary: "At the pace of the last 6 hours, logs would pass Grafana Cloud's 50 GB a month.",
		},
	}},
}

// testGroup sends one email, to prove that alerts arrive.
var testGroup = group{Name: "test", Seconds: 60, Alerts: []alert{{
	ID: "test", Title: "Test alert", For: "0s", Query: `vector(1)`,
	Summary: "Alerts reach this inbox. Nothing is wrong.",
}}}

// heading turns a title into the address GitHub gives that heading.
func heading(title string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == ' ':
			return '-'
		case r == '-', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		}
		return -1
	}, strings.ToLower(title))
}

type object = map[string]any

// ruleGroup writes a group the way Grafana's API wants it.
func ruleGroup(g group, uids map[source]string) object {
	rules := make([]object, 0, len(g.Alerts))
	for _, a := range g.Alerts {
		severity := "warning"
		if a.Urgent {
			severity = "urgent"
		}
		rules = append(rules, object{
			"uid": "jr-" + a.ID, "title": a.Title, "orgID": 1, "folderUID": folderUID, "ruleGroup": g.Name,
			"condition": "B", "for": a.For, "noDataState": "OK", "execErrState": "Error",
			"labels": object{"severity": severity},
			"annotations": object{
				"summary":     a.Summary,
				"runbook_url": runbooks + heading(a.Title),
			},
			"notification_settings": object{"receiver": contactPoint, "repeat_interval": "12h"},
			"data": []object{
				{
					"refId": "A", "datasourceUid": uids[a.Source],
					"relativeTimeRange": object{"from": 600, "to": 0},
					"model":             target("A", a.Source, a.Query, "", true),
				},
				{
					"refId": "B", "datasourceUid": "__expr__",
					"relativeTimeRange": object{"from": 0, "to": 0},
					"model": object{
						"refId": "B", "type": "threshold", "expression": "A",
						"datasource": object{"type": "__expr__", "uid": "__expr__"},
						"conditions": []object{{"evaluator": object{"type": "gt", "params": []float64{a.Above}}}},
					},
				},
			},
		})
	}
	return object{"title": g.Name, "folderUid": folderUID, "interval": g.Seconds, "rules": rules}
}

// target is one query, in an alert or a panel.
func target(ref string, s source, query, legend string, instant bool) object {
	t := object{"refId": ref, "expr": query, "legendFormat": legend}
	if s == metrics {
		t["instant"], t["range"] = instant, !instant
	} else if t["queryType"] = "range"; instant {
		t["queryType"] = "instant"
	}
	return t
}
