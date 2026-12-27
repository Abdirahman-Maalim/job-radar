#!/usr/bin/env bash
# Starts a short-lived pod with each program's label and checks what it can reach.
set -euo pipefail

ns=job-radar
image=${NETCHECK_IMAGE:-$(kubectl get cluster.postgresql.cnpg.io postgres -n $ns -o jsonpath='{.spec.imageName}')}

# check <app label> <what it should reach, in the order below>
check() {
  local app=$1 want=$2 pod=netcheck-$1 got
  kubectl delete pod "$pod" -n $ns --ignore-not-found >/dev/null
  kubectl apply -f - >/dev/null <<POD
apiVersion: v1
kind: Pod
metadata: { name: $pod, namespace: $ns, labels: { app: $app } }
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  securityContext: { runAsNonRoot: true, runAsUser: 26, seccompProfile: { type: RuntimeDefault } }
  containers:
    - name: netcheck
      image: $image
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        capabilities: { drop: [ALL] }
      command: [bash, -c]
      args:
        - |
          sleep 10 # k3s needs a moment to set up a new pod's rules
          try() { timeout 4 bash -c "exec 3<>/dev/tcp/\$2/\$3" 2>/dev/null && printf '%s ' "\$1"; true; }
          try database postgres-rw 5432
          try mail mail 1025
          try internet 1.1.1.1 443
          try website api 80
          try kubernetes kubernetes.default.svc 443
POD
  kubectl wait pod "$pod" -n $ns --for=jsonpath='{.status.phase}'=Succeeded --timeout=2m >/dev/null
  got=$(kubectl logs "$pod" -n $ns | xargs)
  kubectl delete pod "$pod" -n $ns --wait=false >/dev/null
  if [ "$got" = "$want" ]; then
    echo "OK    $app reaches: ${got:-nothing}"
  else
    echo "FAIL  $app reaches: ${got:-nothing} (expected: ${want:-nothing})"
    return 1
  fi
}

checks=()
check api "database mail internet" & checks+=($!)
check matcher "database" & checks+=($!)
check notifier "database mail" & checks+=($!)
check scanner "database internet" & checks+=($!)
check dump "database internet" & checks+=($!)
check stranger "" & checks+=($!)

failed=0
for c in "${checks[@]}"; do wait "$c" || failed=1; done
exit $failed