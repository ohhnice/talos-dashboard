# talos-dashboard

Kleine Statusseite für den Talos-Cluster: CPU, RAM, Disk (EPHEMERAL), Netzwerk und Top-Pods pro Node, mit Verlauf der letzten Stunde.

Die Werte kommen aus der Kubelet-Summary-API (`/api/v1/nodes/<node>/proxy/stats/summary`) über die Kubernetes-API. Das Backend ist ein einzelnes Go-Binary ohne externe Abhängigkeiten, die Seite ist in `web/index.html` eingebettet.

## Endpunkte

| Pfad | Inhalt |
|---|---|
| `/` | Dashboard |
| `/api/stats` | aktuelle Werte und Verlauf als JSON |
| `/healthz` | Liveness |

## Konfiguration

| Variable | Standard | Bedeutung |
|---|---|---|
| `LISTEN_ADDR` | `:8080` | Adresse des HTTP-Servers |
| `INTERVAL` | `15s` | Abfrageintervall |
| `KUBE_API`, `KUBE_TOKEN`, `KUBE_INSECURE` | – | nur für lokale Tests außerhalb des Clusters |

Im Cluster braucht der ServiceAccount `get`/`list` auf `nodes` und `get` auf `nodes/proxy`. Beispiel-Manifeste für ServiceAccount, RBAC und Deployment: siehe Abschnitt unten.

## Release

- Push auf `main` baut `ghcr.io/ohhnice/talos-dashboard:main` und `:sha-<kurz>`.
- Ein Tag `v0.2.0` baut zusätzlich `:0.2.0`. Diese Version danach im Deployment eintragen.

## Lokal testen

```sh
go test ./...
KUBE_API=https://<api-server>:6443 KUBE_TOKEN=$(kubectl create token talos-dashboard -n talos-dashboard) KUBE_INSECURE=true go run .
```

## Kubernetes-Beispiel

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: talos-dashboard
rules:
  - apiGroups: [""]
    resources: ["nodes"]
    verbs: ["get", "list"]
  - apiGroups: [""]
    resources: ["nodes/proxy"]
    verbs: ["get"]
```

Dazu ein ServiceAccount mit ClusterRoleBinding und ein Deployment mit `image: ghcr.io/ohhnice/talos-dashboard:<version>`, Port `8080`.
