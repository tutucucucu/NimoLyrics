FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nimolyrics ./cmd/nimolyrics

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/nimolyrics /nimolyrics
ENV GOMEMLIMIT=65MiB GOMAXPROCS=1 PORT=8080
EXPOSE 8080
ENTRYPOINT ["/nimolyrics"]
