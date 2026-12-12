# 独立隔离的 huabu-mcp（mcp.huabu.app）容器构建文件。
# 构建方式（仓库根目录执行）：
# docker build -f scripts/mcp-extension/Dockerfile -t huabu-mcp:latest .
FROM golang:1.25-alpine AS builder
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
COPY backend/third_party ./third_party
RUN go mod download
COPY backend/internal/mcpserver ./internal/mcpserver
COPY backend/cmd/huabu-mcp ./cmd/huabu-mcp
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/huabu-mcp ./cmd/huabu-mcp

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 mcp
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder --chmod=755 /out/huabu-mcp /usr/local/bin/huabu-mcp
RUN mkdir -p /data && chown -R mcp:mcp /data
USER mcp
EXPOSE 8095
HEALTHCHECK --interval=15s --timeout=3s --retries=5 CMD wget -qO- http://127.0.0.1:8095/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/huabu-mcp"]
