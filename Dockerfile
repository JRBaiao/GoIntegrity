# Build a static executable; the runtime needs no shell or package manager.
ARG GO_VERSION=1.27
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd/ ./cmd/
COPY internal/ ./internal/
ARG VERSION=0.1.0
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /gointegrity ./cmd/gointegrity \
    && mkdir /state && chown 65532:65532 /state && chmod 700 /state

FROM scratch
COPY --from=build /gointegrity /gointegrity
COPY --from=build --chown=65532:65532 /state /state
USER 65532:65532
WORKDIR /state
ENTRYPOINT ["/gointegrity"]
CMD ["help"]
