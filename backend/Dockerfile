FROM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.23
COPY --from=build /out/cloudpulse /usr/local/bin/cloudpulse
COPY --from=build /out/workload /usr/local/bin/cloudpulse-workload
USER 65532:65532
ENV CLOUDPULSE_HTTP_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/cloudpulse"]
