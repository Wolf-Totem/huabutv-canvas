# Use the matching official backend digest as BASE_IMAGE. The context is a flat
# directory of Linux binaries built from the same customized tree for the target
# architecture, plus the exact gway.yingce-plugin from the verified release.
# Set GWAY_SHA256 to the independently recorded release digest.
# docker build -f scripts/media-extension/Dockerfile --build-arg BASE_IMAGE="$BASE_IMAGE" --build-arg GWAY_SHA256="$GWAY_SHA256" "$ARTIFACT_DIR"
ARG BASE_IMAGE
FROM ${BASE_IMAGE}
ARG GWAY_SHA256
COPY --chmod=755 huabutv-backend /usr/local/bin/huabutv-backend
COPY --chmod=755 migrate-schema /usr/local/bin/migrate-schema
COPY --chmod=755 migrate-sqlite-postgres /usr/local/bin/migrate-sqlite-postgres
COPY --chmod=755 canvas-media-cache /usr/local/bin/canvas-media-cache
COPY --chmod=755 canvas-media-migrate /usr/local/bin/canvas-media-migrate
COPY --chmod=644 gway.yingce-plugin /app/plugin-packages/gway.yingce-plugin
RUN test "${#GWAY_SHA256}" -eq 64 && \
    printf '%s  %s\n' "$GWAY_SHA256" /app/plugin-packages/gway.yingce-plugin | sha256sum -c -
ENV CANVAS_MEDIA_EXTENSION=1
