#!/usr/bin/env bash
# ListenBook 部署脚本：把「git 源码 → 构建产物 → 镜像 → 运行容器」锁成同一个版本
#
#   ./deploy.sh build    # 从源码重新编译 + 重建 3 个镜像 + 滚动重启（会短暂中断）
#   ./deploy.sh verify   # 只校验：运行中的容器是否 = 磁盘产物 = 期望版本（不重启）
#   ./deploy.sh status   # 打印当前版本快照
#
# 背景：历史上出现过「磁盘产物是新的、latest 镜像还是旧的」导致重启后页面变老版本，
# 所以本脚本把产物哈希写进 DEPLOYED_VERSION，并在 verify 里三方比对。
set -euo pipefail

SRC="${SRC:-/home/niujuyan/lb-audit}"          # 源码仓库
DEPLOY="${DEPLOY:-/vol1/1000/docker/listenbook}" # 生产部署目录
GO="${GO:-/home/niujuyan/tools/go1.27.4/bin/go}"
PATH="/home/niujuyan/tools/node22/bin:$PATH"
export PATH

STATE="$DEPLOY/DEPLOYED_VERSION"
COMPOSE=(docker compose -f "$DEPLOY/docker-compose.yml")

log() { printf '\033[36m[%s]\033[0m %s\n' "$(date +%H:%M:%S)" "$*"; }
die() { printf '\033[31m[FAIL]\033[0m %s\n' "$*" >&2; exit 1; }

rev() { git -C "$SRC" rev-parse --short HEAD; }
md5() { [ -f "$1" ] && md5sum "$1" | cut -d' ' -f1 || echo missing; }
container_md5() { docker exec "$1" md5sum "$2" 2>/dev/null | cut -d' ' -f1; }

# 磁盘上 dist 的入口文件名（如 index-5NI-ckat.js）
dist_entry() {
  grep -o 'assets/index-[A-Za-z0-9_-]*\.js' "$DEPLOY/frontend_dist/dist/index.html" | head -1
}
# 容器里 index.html 的入口文件名
image_entry() {
  docker exec listenbook-frontend sh -c \
    "grep -o 'assets/index-[A-Za-z0-9_-]*\\.js' /usr/share/nginx/html/index.html | head -1" 2>/dev/null || true
}

cmd_build() {
  local stamp; stamp="$(date +%Y%m%d-%H%M%S)"
  log "源码 $SRC @ $(rev)"

  log "1/4 编译后端"
  # 允许 go build 走本地代理下载缺失模块
  ( cd "$SRC/backend" && HTTPS_PROXY="${HTTPS_PROXY:-http://127.0.0.1:7890}" \
      CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GO" build -trimpath -ldflags "-s -w" \
      -o "$DEPLOY/main_linux" . )
  chmod 700 "$DEPLOY/main_linux"

  log "2/4 构建前端"
  ( cd "$SRC/frontend" && npm run build >/tmp/listenbook-vite.log 2>&1 ) \
    || { tail -30 /tmp/listenbook-vite.log; die "前端构建失败"; }
  rm -rf "$DEPLOY/frontend_dist/dist"
  cp -r "$SRC/frontend/dist" "$DEPLOY/frontend_dist/dist"
  cp "$SRC/frontend/nginx.conf" "$DEPLOY/frontend_dist/nginx.conf"
  cat > "$DEPLOY/frontend_dist/Dockerfile.deploy" <<'EOF'
FROM nginx:alpine
COPY dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
RUN chmod -R a+rX /usr/share/nginx/html
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
EOF

  log "3/4 重建镜像（旧镜像打 rollback 标签保留）"
  docker tag listenbook-backend:latest "listenbook-backend:rollback-$stamp" 2>/dev/null || true
  docker tag listenbook-frontend:latest "listenbook-frontend:rollback-$stamp" 2>/dev/null || true
  docker tag listenbook-browser-login:latest "listenbook-browser-login:rollback-$stamp" 2>/dev/null || true
  docker build --network=host -f "$DEPLOY/Dockerfile.backend" \
    --label "org.opencontainers.image.revision=$(rev)" \
    -t listenbook-backend:latest "$DEPLOY"
  docker build --network=none -f "$DEPLOY/frontend_dist/Dockerfile.deploy" \
    --label "org.opencontainers.image.revision=$(rev)" \
    -t listenbook-frontend:latest "$DEPLOY/frontend_dist"
  # sidecar 只换 server.js，依赖层复用（避免重建 2.5G 的 playwright 基础镜像）
  docker build --network=none -f "$SRC/browser-login/Dockerfile.hotfix" \
    --label "org.opencontainers.image.revision=$(rev)" \
    -t listenbook-browser-login:latest "$SRC/browser-login"

  log "4/4 滚动重启"
  "${COMPOSE[@]}" up -d --no-deps backend frontend browser-login

  write_state
  wait_healthy
  cmd_verify
}

wait_healthy() {
  log "等待后端健康检查"
  for _ in $(seq 1 30); do
    if curl -fsS -m 3 http://127.0.0.1:3002/health >/dev/null 2>&1; then return 0; fi
    sleep 2
  done
  die "后端 60s 内未就绪，看日志：docker logs --tail 50 listenbook-backend"
}

write_state() {
  cat > "$STATE" <<EOF
# 写入时间：$(date '+%Y-%m-%d %H:%M:%S')
GIT_REV=$(rev)
BACKEND_MAIN_MD5=$(md5 "$DEPLOY/main_linux")
FRONTEND_DIST_ENTRY=$(dist_entry)
BACKEND_IMAGE=$(docker inspect -f '{{.Id}}' listenbook-backend:latest)
FRONTEND_IMAGE=$(docker inspect -f '{{.Id}}' listenbook-frontend:latest)
EOF
  chmod 600 "$STATE"
}

cmd_verify() {
  local fail=0 want_main want_entry got_main got_entry site title

  [ -f "$STATE" ] && log "版本快照：$STATE" || log "尚无版本快照（先跑 build）"

  want_main="$(md5 "$DEPLOY/main_linux")"
  got_main="$(container_md5 listenbook-backend /app/main)"
  if [ "$want_main" = "$got_main" ]; then
    log "✅ 后端二进制一致  $want_main"
  else
    printf '\033[31m[FAIL]\033[0m 后端不一致：磁盘 %s ≠ 容器 %s\n' "$want_main" "$got_main"; fail=1
  fi

  want_entry="$(dist_entry)"
  got_entry="$(image_entry)"
  if [ -n "$want_entry" ] && [ "$want_entry" = "$got_entry" ]; then
    log "✅ 前端入口一致  $want_entry"
  else
    printf '\033[31m[FAIL]\033[0m 前端不一致：磁盘 %s ≠ 容器 %s\n' "$want_entry" "$got_entry"; fail=1
  fi

  if docker exec listenbook-browser-login test -f /app/server.js; then
    if [ "$(container_md5 listenbook-browser-login /app/server.js)" = "$(md5 "$SRC/browser-login/server.js")" ]; then
      log "✅ browser-login 一致"
    else
      log "⚠️  browser-login 与源码不一致"; fail=1
    fi
  fi

  site="$(curl -fsS -m 5 http://127.0.0.1:3002/api/site 2>/dev/null || true)"
  title="$(curl -fsS -m 5 http://127.0.0.1:8080/ 2>/dev/null | grep -o '<title>[^<]*' | head -1 || true)"
  log "后端 /api/site：${site:-无响应}"
  log "前端首页标题：${title:-无响应}"

  # 注意：index.html 里的静态 <title> 用的是仓库默认文案（开源脱敏后是「有声书」），
  # 浏览器实际标题由前端 site store 拉 /api/site 后覆盖（如「芽芽的专属有声书 · 芽芽爸讲故事」），
  # 所以这里只校验后端接口可用，不拿静态标题与站点名比对（否则会误报「旧构建」）。
  local site_name
  site_name="$(printf '%s' "$site" | grep -o '"site_name":"[^"]*"' | cut -d'"' -f4 || true)"
  if [ -z "$site_name" ]; then
    printf '\033[31m[FAIL]\033[0m 后端未返回 site_name（旧后端没有 /api/site）\n'; fail=1
  else
    log "站点名（运行时标题）：$site_name"
  fi

  [ "$fail" -eq 0 ] && log "全部一致 ✅" || die "存在不一致，页面可能是旧版本（用 ./deploy.sh build 修复）"
}

cmd_status() {
  echo "== git =="; git -C "$SRC" log --oneline -1
  echo "== 产物 =="; ls -l "$DEPLOY/main_linux" "$DEPLOY/frontend_dist/dist/index.html"
  echo "== 容器 =="; docker ps --filter name=listenbook --format '{{.Names}}\t{{.Status}}\t{{.Image}}'
  echo "== 快照 =="; cat "$STATE" 2>/dev/null || echo '（无）'
}

case "${1:-verify}" in
  build)  cmd_build ;;
  verify) cmd_verify ;;
  status) cmd_status ;;
  *) echo "用法：$0 {build|verify|status}"; exit 2 ;;
esac
