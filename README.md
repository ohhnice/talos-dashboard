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

Im Cluster braucht der ServiceAccount `get`/`list` auf `nodes` und `get` auf `nodes/proxy`.

## Release

- Push auf `main` baut `ghcr.io/ohhnice/talos-dashboard:main` und `:sha-<kurz>`.
- Ein Tag `v0.2.0` baut zusätzlich `:0.2.0`. Diese Version danach in `deploy/kustomization.yaml` eintragen.

## Lokal testen

```sh
go test ./...
KUBE_API=https://<api-server>:6443 KUBE_TOKEN=$(kubectl create token talos-dashboard -n talos-dashboard) KUBE_INSECURE=true go run .
```

## Kubernetes

Die Manifeste liegen in `deploy/` (Kustomize): ServiceAccount, ClusterRole und Binding (nur `get/list nodes`, `get nodes/proxy`), Deployment und Service im Namespace `talos-dashboard`. Ingress und Namespace-Einstellungen gehören in das einbindende GitOps-Repo.

Beispiel für eine Argo-CD-Application:

```yaml
spec:
  source:
    repoURL: https://github.com/ohhnice/talos-dashboard.git
    targetRevision: main
    path: deploy
  destination:
    server: https://kubernetes.default.svc
    namespace: talos-dashboard
```

Neue Version: Image-Tag in `deploy/kustomization.yaml` (`images[0].newTag`) anpassen.
