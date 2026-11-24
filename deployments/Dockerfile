FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN go build -ldflags="-s -w" -o /privex ./cmd/privex-server

FROM gcr.io/distroless/static-debian12
COPY --from=build /privex /privex
COPY --from=build /src/testdata/corpus.json /testdata/corpus.json
WORKDIR /
EXPOSE 8080
ENTRYPOINT ["/privex"]
