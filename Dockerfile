# الصور الرسمية من نسخة Google (mirror.gcr.io) — نفسها بالضبط، بلا حد طلبات Docker Hub.
# نظام الأماني v2 — صورة وحدة: الواجهة مبنية + الـAPI يخدمها من نفس الأصل.
# للتجربة على جهازك: docs/TRY-LOCAL.md (docker compose up)

FROM mirror.gcr.io/library/node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM mirror.gcr.io/library/golang:1.26-alpine AS api
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
# timetzdata: توقيت بغداد داخل البرنامج نفسه — الصورة الأخيرة ما تحتاج تنزّل شي
RUN CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/demo ./cmd/demo \
 && CGO_ENABLED=0 go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/demo-power ./cmd/demo-power

FROM mirror.gcr.io/library/alpine:3.22
COPY --from=api /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
RUN adduser -D -H app && mkdir -p /data/files && chown app /data/files
COPY --from=api /out/api /out/demo /out/demo-power /usr/local/bin/
COPY --from=web /web/dist /srv/web
USER app
ENV PORT=8080 WEB_DIR=/srv/web FILES_DIR=/data/files TZ=Asia/Baghdad
EXPOSE 8080
CMD ["api"]
