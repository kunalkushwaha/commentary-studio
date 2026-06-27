# Deployment & self-host

Commentary Studio ships as OCI containers in a single **Helm chart**. The same
artifacts run from a laptop docker-compose to a hosted GKE cluster — with the
provider abstractions pointed at open-source LLM/TTS, so the self-host tier needs
**no cloud AI dependency**.

## 1. Local (docker-compose) — the dev default

```bash
make up      # Redpanda, Redis, Postgres(pgvector), MinIO, Redpanda Console
make demo-live
make down    # stop (keeps data) · make nuke wipes volumes
```

Endpoints: Redpanda `:19092`, Redis `:6379`, Postgres `:5432` (`studio`/`studio`),
MinIO `:9000` (console `:9001`), Redpanda Console `:8080`.

## 2. Build the images

```bash
make images
# -> commentary-studio/spine:dev  and  commentary-studio/generation:dev
```

Both are plain multi-stage Dockerfiles (`spine/Dockerfile`, `generation/Dockerfile`).

## 3. Self-host on plain Kubernetes

The chart (`deploy/helm/commentary-studio/`) renders the four app workloads
(pace, deliver, ingest-serve, generation) + ConfigMap + Services + optional KEDA
autoscalers. It expects external infra (Kafka/Redis/Postgres/object-store) by DNS
name — point `values.yaml` at managed services in production, or run the dev
infra manifest in-cluster.

### On a local `kind` cluster

```bash
kind create cluster --name cs
make images
kind load docker-image commentary-studio/spine:dev commentary-studio/generation:dev --name cs

# dev infra (Redpanda/Redis/Postgres/MinIO) with the service names the chart expects
kubectl apply -f deploy/local/k8s-infra.yaml

helm install cs deploy/helm/commentary-studio/ \
  --set image.spine.repository=commentary-studio/spine      --set image.spine.tag=dev \
  --set image.generation.repository=commentary-studio/generation --set image.generation.tag=dev \
  --set image.pullPolicy=IfNotPresent

kubectl get pods                     # all Running
kubectl port-forward svc/cs-commentary-studio-deliver 8090:8090
curl -N localhost:8090/streams/<stream-id>/sse
```

Validate the chart without a cluster:

```bash
make helm-lint     # helm lint + helm template
```

## 4. GKE (hosted) overlay

`deploy/helm/commentary-studio/values-gke.yaml` targets:

- **Managed Service for Apache Kafka** (GCP-native, real Kafka API) as the broker,
- **Memorystore** (Redis) + **Cloud SQL** (Postgres+pgvector) + **GCS** (audio),
- the `claude_api` LLM and `cosyvoice2` TTS backends,
- a **GPU node pool** (NVIDIA L4 — node selector + toleration) for generation,
- **KEDA** autoscaling on Kafka consumer lag.

```bash
helm install cs deploy/helm/commentary-studio/ -f deploy/helm/commentary-studio/values-gke.yaml \
  --set <PROJECT_ID / cluster-specific values>
```

> Edge services (ingest-serve, deliver) can also run on **Cloud Run** for
> scale-to-zero — mind its 60-min WebSocket cap (SSE clients reconnect). Stateful
> bits (state engine, brokers) stay on GKE.

## Configuration

Everything that varies by scale/cost/customer is an env var / Helm value with a
safe default — never hardcoded. Key ones:

| Area | Vars |
|---|---|
| Messaging | `CS_KAFKA_BROKERS`, `CS_TOPIC_EVENTS`, `CS_TOPIC_BEATS`, `CS_TOPIC_BEATS_RENDERED` |
| Stores | `CS_REDIS_ADDR`, `CS_POSTGRES_DSN`, `CS_S3_ENDPOINT` / `CS_S3_BUCKET` / keys |
| LLM | `CS_LLM_BACKEND`, `CS_CLAUDE_MODEL`, `CS_OLLAMA_MODEL/HOST`, `ANTHROPIC_API_KEY` |
| TTS | `CS_TTS_BACKEND`, `CS_TTS_SAMPLE_RATE` |
| Pacing / tiers | `CS_SIGNIFICANCE_FLOOR`, `CS_SINGLE_TIER`, `CS_PACER_MIN_GAP`, `CS_PACER_PREEMPT_MARGIN`, `CS_LATENCY_FLOOR_MS`/`CEIL_MS`, `CS_BEAT_TARGET_WORDS` |
| Delivery | `CS_DELIVERY_ADDR`, `CS_DELIVERY_BACKLOG`, `CS_DEFAULT_PERSONA`, `CS_DEFAULT_LANGUAGE` |
| Multi-tenant | `CS_REQUIRE_AUTH` (per-stream API keys in the `streams` table) |
| Observability | `CS_METRICS_ADDR` (Prometheus `/metrics` on each spine process) |

## Observability

Each spine process serves Prometheus metrics (`/metrics` on delivery + ingest-serve;
standalone server for pace). Counters: events ingested, beats emitted by tier,
dropped, preempted, delivered. Histograms: significance distribution and **per-beat
delivery age** (to defend the 2–8 s Broadcast budget).

```bash
curl localhost:8090/metrics | grep cs_
```
