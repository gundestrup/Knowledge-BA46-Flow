FROM public.ecr.aws/docker/library/golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN APP_VERSION="$(tr -d '\r\n' < VERSION)" && \
    printf '%s\n' "$APP_VERSION" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' && \
    CGO_ENABLED=0 go build -trimpath \
      -ldflags="-s -w -X knowledge-ba46-flow/internal/version.Version=${APP_VERSION}" \
      -o /out/KBM-flow ./cmd/KBM-flow

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
USER nonroot
WORKDIR /app
COPY --from=build /out/KBM-flow /usr/local/bin/KBM-flow
COPY prompts /app/prompts
COPY LICENSE THIRD-PARTY-NOTICES.md /usr/share/licenses/knowledge-ba46-flow/
ENTRYPOINT ["/usr/local/bin/KBM-flow"]
