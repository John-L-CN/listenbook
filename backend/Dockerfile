FROM golang:1.25-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o main .

FROM alpine:latest

# poppler-utils：绘本 PDF 讲读要用 pdftotext 抽文字、pdftoppm 渲染页面图
RUN apk add --no-cache ca-certificates ffmpeg poppler-utils

WORKDIR /app

COPY --from=builder /app/main .

RUN mkdir -p /app/data/covers /app/data/audio

EXPOSE 3000

CMD ["./main"]
