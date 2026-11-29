FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata curl && \
    curl -sLO https://github.com/tailwindlabs/tailwindcss/releases/download/v3.4.15/tailwindcss-linux-x64-musl && \
    chmod +x tailwindcss-linux-x64-musl && \
    mv tailwindcss-linux-x64-musl /usr/local/bin/tailwindcss

WORKDIR /src

# Install templ CLI matching go.mod version
RUN go install github.com/a-h/templ/cmd/templ@v0.3.833

COPY go.mod ./
COPY . .

# Compile minified static Tailwind CSS into assets/app.css for //go:embed
RUN printf "@tailwind base;\n@tailwind components;\n@tailwind utilities;\n" > /tmp/tw.css && \
    tailwindcss -i /tmp/tw.css -o ./assets/app.css --content "./views/**/*.templ" --minify

# Generate Go code from .templ files and tidy dependencies
RUN templ generate && go mod tidy

# Build static high-performance binary with embedded static assets
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/html-preview-studio .

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /out/html-preview-studio /app/html-preview-studio

RUN mkdir -p /app/data

ENV PORT=3000

EXPOSE 3000

CMD ["/app/html-preview-studio"]
