FROM registry.access.redhat.com/ubi9/go-toolset:1.25 AS builder

USER 0
WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY Makefile ./

RUN make build

FROM registry.access.redhat.com/ubi9/ubi-minimal:latest

COPY --from=builder /build/build/analyzer-mcp /usr/local/bin/analyzer-mcp

USER 1001

ENTRYPOINT ["analyzer-mcp"]
