FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/talos-dashboard .

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/talos-dashboard /talos-dashboard
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/talos-dashboard"]
