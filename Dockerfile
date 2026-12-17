########
# base #
########

FROM golang:1.27-bookworm AS base
RUN apt update && apt install -y \
    libx11-6 \
    libgl1 \
    libglx-mesa0 \
    libgl1-mesa-dri \
    libxcursor1 \
    libxi6 \
    libxinerama1 \
    libxrandr2 \
    libxrender1 \
    libxext6 \
    xvfb \
    xz-utils

ARG UPX_VERSION=5.0.1
RUN curl -fsSL "https://github.com/upx/upx/releases/download/v${UPX_VERSION}/upx-${UPX_VERSION}-amd64_linux.tar.xz" \
    | tar -xJ --strip-components=1 -C /usr/local/bin "upx-${UPX_VERSION}-amd64_linux/upx"

###########
# builder #
###########

FROM base AS builder

WORKDIR /build
COPY go.mod ./
COPY go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GO111MODULE=on \
    go build -o ./bin/ruins .
RUN upx --best --best ./bin/ruins

###########
# release #
###########

FROM gcr.io/distroless/base-debian12:latest AS release

COPY --from=builder /build/bin/ruins /bin/
WORKDIR /work
ENTRYPOINT ["ruins"]
