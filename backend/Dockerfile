FROM golang:1.27.5 AS builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o server ./cmd/server
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o seed   ./cmd/seed

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /build/server /server
COPY --from=builder /build/seed   /seed
COPY --from=builder /build/db     /db
COPY --from=builder /build/certs  /certs
ENV PGSSLROOTCERT=/certs/supabase-ca.crt
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/server"]
