# 构建阶段。基础镜像可通过 --build-arg 替换，例如国内环境：
#   docker build --build-arg GO_IMAGE=docker.1ms.run/library/golang:1.26-alpine \
#                --build-arg RUNTIME_IMAGE=docker.1ms.run/library/alpine:3.20 .
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.20

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -o /out/wordbank ./cmd/wordbank

# 运行阶段
FROM ${RUNTIME_IMAGE}
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/server /out/wordbank /app/
COPY data/words.csv /app/data/words.csv
COPY scripts/docker-entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/entrypoint.sh
EXPOSE 8080
CMD ["/app/entrypoint.sh"]
