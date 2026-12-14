FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/overtheskins ./cmd/overtheskins

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/overtheskins /overtheskins
ENV PORT=8080
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/overtheskins"]
