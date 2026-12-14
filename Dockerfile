FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/overtheskins ./cmd/overtheskins && mkdir -p /data/cache

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/overtheskins /overtheskins
COPY --from=build --chown=nonroot:nonroot /data /data
VOLUME /data
ENV PORT=8080 CACHE_DIR=/data/cache
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/overtheskins"]
