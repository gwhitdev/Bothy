# docker build --build-arg APP=./examples/trips -t trips .
# docker run -p 8080:8080 -v trips:/data trips
FROM golang:1.24-alpine AS build
RUN apk add --no-cache gcc musl-dev
ARG APP=./examples/trips
WORKDIR /src
COPY . .
RUN CGO_ENABLED=1 go build -trimpath -tags netgo,osusergo -ldflags='-s -w -linkmode external -extldflags "-static"' -o /app $APP && mkdir /data

FROM scratch
COPY --from=build /app /app
COPY --from=build --chown=65532:65532 /data /data
USER 65532
ENV PORT=8080 BOTHY_DATA=/data
VOLUME /data
ENTRYPOINT ["/app"]
