FROM golang:1.26.3-alpine AS builder
WORKDIR /transferFile
ENV GOPROXY=https://goproxy.cn,direct CGO_ENABLED=0 \
    GOPATH=/root/gopath \
    GOPROXY=https://goproxy.cn,direct \
    GO111MODULE='on' \
    GIT_TERMINAL_PROMPT=1
COPY . .
RUN CGO_ENABLED=0 go build -o transferFile .

FROM hairyhenderson/upx AS upx
WORKDIR /transferFile
COPY --from=builder /transferFile/transferFile .
RUN upx transferFile

FROM frolvlad/alpine-glibc
WORKDIR /app
ENV PATH=/app:$PATH TZ=Asia/Shanghai
RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories &&\
    apk add -U tzdata --no-cache &&\
    ln -snf /usr/share/zoneinfo/$TZ /etc/localtime &&\
    echo $TZ > /etc/timezone
COPY --from=upx /transferFile/transferFile .
EXPOSE 9090
ENTRYPOINT ["./transferFile"]
CMD ["-p", "9090"]
