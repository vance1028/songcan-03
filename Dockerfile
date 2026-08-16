# syntax=docker/dockerfile:1

# ---- build ----
FROM golang:1.22 AS build
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    TZ=UTC
WORKDIR /src
COPY go.mod ./
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/songcan ./cmd/songcan

# ---- verify ----
FROM golang:1.22 AS verify
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    TZ=UTC
WORKDIR /src
COPY . .
RUN test -z "$(gofmt -l .)" || (gofmt -l . && exit 1)
RUN go vet ./...
RUN go test ./... -count=1

# ---- runtime ----
FROM scratch AS runtime
COPY --from=build /out/songcan /songcan
EXPOSE 8820
USER 65532:65532
ENTRYPOINT ["/songcan"]
CMD ["overview"]
