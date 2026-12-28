# Runbooks

What to do when an alert arrives. The headings are the alerts' titles in
`deploy/monitoring/grafana/alerts.go`, and every email links to its section.

Three commands start most of them:

```bash
kubectl get pods -n job-radar                              # what runs, and how often it restarted
kubectl logs -n job-radar deployment/api --since=1h        # or matcher, notifier
kubectl get events -n job-radar --sort-by=.lastTimestamp   # why Kubernetes stopped something
```

A bad release is undone with `make k8s-release COMMIT=<the last good commit>` and a pull request.

## The website is not running

1. `kubectl get pods -n job-radar`. `Pending`: the server has no room. `ImagePullBackOff`: the image can't be downloaded.
2. `kubectl logs -n job-radar deployment/api --previous` shows why it stopped. A missing setting is named there.
3. If it began with a release, undo the release.

## The matcher is not running

As for the website, with `deployment/matcher`. Nothing is lost: it catches up once it runs.

## The notifier is not running

As for the website, with `deployment/notifier`. Matches wait in the database and go out once it runs.

## The database is not running

1. `kubectl get cluster,pods -n job-radar` and `kubectl logs -n job-radar postgres-1 --tail=50`.
2. A full disk is the usual cause: `df -h /`.
3. Never delete the `postgres-1` volume (`kubectl get pvc -n job-radar`): it holds the data.

## A program keeps restarting

1. `kubectl get pods -n job-radar` shows which one.
2. `kubectl describe pod -n job-radar <pod>`: `OOMKilled` means it needed more memory than its limit.
3. `kubectl logs -n job-radar <pod> --previous` shows its last words.

## The website answers with errors

1. `kubectl logs -n job-radar deployment/api --since=1h | grep '"level":"ERROR"'`.
2. Many different errors at once usually mean the database: see "The database is not running".
3. If it began with a release, undo the release.

## Sign-ups are failing

1. `kubectl logs -n job-radar deployment/api --since=1h | grep -E 'signup|confirm'`.
2. `confirmation email failed`: the email provider refuses us. Check its status page, our limit there, and the SMTP settings.
3. `signup failed`: the database. The people affected saw an error and can try again.

## A payment needs attention

`kubectl logs -n job-radar deployment/api --since=1h | grep -E 'checkout|paystack|subscription'` shows which:

- **refund it in Paystack** or **cancel it in Paystack:** find the reference in Paystack's dashboard and do so. The person deleted their account.
- **refund or dispute; the paid plan stays for now:** a dispute was opened, only part was refunded, or a refund failed. Answer disputes in Paystack quickly: they have a deadline.
- **payment returned to the customer:** their paid time has ended here (`plan_ended`). If a card subscription still renews, cancel it in Paystack.
- **recorded but not granted**, **not granted:** compare the payment in Paystack with our prices and plan codes, then refund it or grant the plan.
- **paystack webhook failed:** usually the database. Paystack sends the message again by itself; check that it got through.
- **checkout: paystack failed:** Paystack was unreachable, or our key or plan codes are wrong. Nobody was charged.

## Payment messages are refused

1. In Paystack's dashboard, look at the latest webhook deliveries. If Paystack's own fail with 401, our `PAYSTACK_SECRET_KEY` is from another account, or test and live are mixed up. Seal the right one.
2. If Paystack's deliveries succeed, a stranger is guessing. They are refused, and nothing needs doing.

## Alert emails are failing

1. `kubectl logs -n job-radar deployment/notifier --since=1h | grep '"level":"ERROR"'`.
2. A login or limit error: check the email provider. A connection error: check its status page.
3. Nothing is lost: unsent jobs are tried again.

## Background work is failing

1. `kubectl logs -n job-radar deployment/matcher --since=1h | grep '"level":"ERROR"'`; for the scanner, `kubectl logs -n job-radar -l app=scanner --tail=200`.
2. `save failed` or `match failed`: the database.

## A program is close to its memory limit

1. The dashboard's memory chart shows whether it grows slowly (a leak) or jumped (a very large job board).
2. Raise `limits.memory` in `deploy/k8s/base/<program>.yaml`. For the scanner, raise `GOMEMLIMIT` with it, to about 80% of the limit.

## The main backup is too old

1. `kubectl get backup,scheduledbackup -n job-radar`, then `kubectl describe backup -n job-radar <the failed one>`.
2. `kubectl logs -n job-radar postgres-1 -c plugin-barman-cloud --since=2h | grep -i error`.
3. `AccessDenied`: the R2 token was deleted or changed. Make a new one, `make k8s-seal-backups`, and merge the file.
4. `InvalidPart`: the database outgrew one 1 GB part. Raise `--min-chunk-size` in `deploy/k8s/base/backup.yaml` (at most 5GB).
5. Try again: `make backup-now`.

## Changes are not reaching the backup

They wait on the server's disk until they are sent, so this can fill it.

1. `kubectl logs -n job-radar postgres-1 -c plugin-barman-cloud --since=1h | grep -i error`.
2. A refused key: as in "The main backup is too old". No connection: check R2's status page.
3. Nothing is lost while the disk has room. Never delete files from `pg_wal`.

## The server's disk is filling up

1. `df -h` and `sudo du -xh --max-depth=2 /var/lib | sort -h | tail`.
2. Old images: `sudo k3s crictl rmi --prune`.
3. Don't touch `/var/lib/rancher/k3s/storage`: the database lives there.

## The server is short of memory

1. `top -o %MEM`, and `kubectl get pods -A` for what doesn't belong there.
2. Pause what can wait. On the laptop's server that is everything outside job-radar.

## The server's processor is overloaded

1. `top` shows which program. `k3s-server` itself at the top usually means the server slept or ran out of memory: `sudo systemctl restart k3s`.
2. A scan or a release explains a few minutes, not half an hour.

## The cluster differs from main

1. `kubectl get application -n argocd` and `kubectl describe application -n argocd job-radar`: the message is under `Conditions` and `Operation State`.
2. `SyncFailed`: a file in `deploy/k8s` is refused. Fix it on `main`.
3. `Unknown`: ArgoCD can't reach GitHub.
4. `Degraded`: a program is down, and another alert says which.

## No scan has finished for 3 hours

1. `kubectl get jobs -n job-radar` shows the last scans.
2. `kubectl logs -n job-radar -l app=scanner --tail=50` for the newest, and `kubectl describe pod -n job-radar -l app=scanner`: `OOMKilled` means a memory limit that is too low.
3. After a fix, scan now: `kubectl create job -n job-radar --from=cronjob/scanner scan-now`.

## The second backup is missing

1. `kubectl get jobs -n job-radar` shows the last exports, then
   `kubectl logs -n job-radar -l app=dump --all-containers --tail=50`.
2. `AccessDenied` or `403`: Backblaze's key was deleted or changed. Make a new "Write Only" key, `make k8s-seal-backups`, and merge the file.
3. A message from `pg_dump`: the database, or a table the role `jobradar_backup` may not read.
4. Try again: `make backup-now`.

## Close to the free limit for metrics

1. In Grafana, Explore: `topk(10, count by (__name__) ({cluster!=""}))` shows the largest.
2. Take what no alert or chart uses out of the list in `deploy/monitoring/config.alloy`, then `make k8s-monitoring`.

## Close to the free limit for logs

1. In Grafana, Explore: `topk(5, sum by (namespace, container) (bytes_over_time({cluster=~".+"}[6h])))`.
2. A program repeating one error is the usual cause: fix that, or drop the line in `config.alloy`.
