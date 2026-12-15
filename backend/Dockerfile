FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/server

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tesseract-ocr tesseract-ocr-data-rus tesseract-ocr-data-eng poppler-utils font-liberation fontconfig && fc-cache -f
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /server /server
COPY --from=contracts openapi.yaml /openapi.yaml
ENV OPENAPI_PATH=/openapi.yaml
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/server"]
