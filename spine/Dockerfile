# Spine (Go) — multi-stage build to a small static image.
# Generated protobuf code is committed, so the build needs no buf/network.
FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/spine ./cmd/spine

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/spine /usr/local/bin/spine
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/spine"]
# Default to the pacer; override args in the k8s manifest (pace/deliver/ingest-serve).
CMD ["pace"]
