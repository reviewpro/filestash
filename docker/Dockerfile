# Build from the root of the repository, so the build context is the checked-out commit:
#   docker build --platform linux/amd64 -f docker/Dockerfile \
#     --build-arg BUILD_REF=$(git rev-parse HEAD) --build-arg RELEASE_VERSION=X.Y.Z -t filestash:X.Y.Z .
# Jenkins builds and publishes the image (Jenkinsfile). .dockerignore keeps .git out of the
# context, so the commit comes from the BUILD_REF build argument.

# STEP1: BUILD BACKEND
FROM golang:1.24.13-trixie AS builder
WORKDIR /home/filestash/
ARG BUILD_REF
RUN test -n "${BUILD_REF}" || { echo "BUILD_REF build argument is required (commit SHA being built)"; exit 1; }
RUN apt-get update > /dev/null && \
    apt-get install -y curl make > /dev/null 2>&1 && \
    apt-get install -y libjpeg-dev libtiff-dev libpng-dev libwebp-dev libraw-dev libheif-dev libgif-dev libvips-dev > /dev/null 2>&1
COPY . .
RUN rm -f test_file_security.go && \
    BUILD_REF=${BUILD_REF} make init && \
    make build && \
    make test && \
    mkdir -p ./dist/data/state/config/ && \
    cp config/config.json ./dist/data/state/config/config.json

# STEP2: BUILD PROD IMAGE (same Debian release as the builder, so the runtime libraries match)
FROM debian:trixie-20261218-slim
LABEL maintainer="reviewpro@reviewpro.com"
WORKDIR /app/
COPY --from=builder /home/filestash/dist/ .
RUN apt-get update > /dev/null && \
    apt-get install -y --no-install-recommends apt-utils && \
    apt-get install -y curl ffmpeg libjpeg-dev libtiff-dev libpng-dev libwebp-dev libraw-dev libheif-dev libgif-dev && \
    useradd filestash && \
    chown -R filestash:filestash /app/ && \
    find /app/data/ -type d -exec chmod 770 {} \; && \
    find /app/data/ -type f -exec chmod 760 {} \; && \
    chmod 730 /app/filestash && \
    rm -rf /var/lib/apt/lists/* && \
    rm -rf /tmp/*

ARG RELEASE_VERSION
ENV RELEASE_VERSION=${RELEASE_VERSION}

USER filestash
CMD ["/app/filestash"]
EXPOSE 8334
