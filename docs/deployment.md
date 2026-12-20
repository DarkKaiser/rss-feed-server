# 빌드 및 배포 가이드

이 문서는 로컬 개발 환경 실행부터 Docker 멀티스테이지 빌드, SSL/TLS 및 리버스 프록시 연동, 배포 검증, GitHub Actions CI/CD 파이프라인까지의 전체 절차를 안내합니다.

## 1. 사전 요구 사항

- **로컬 개발**: Go `1.25` 이상, CGO 활성화 환경(SQLite3 드라이버 `github.com/mattn/go-sqlite3` 빌드용 GCC 등)
- **문서/코드 생성 도구 (선택)**:
  ```bash
  go install golang.org/x/tools/cmd/stringer@v0.42.0
  go install github.com/swaggo/swag/cmd/swag@v1.16.6
  ```
- **Docker 빌드**: Docker Engine (공개 중간 CA 인증서는 메인 저장소 `certs/`에 포함되어 있어 빌드 시 `secrets` 서브모듈 불필요)
- **Docker 컨테이너 운영**: 호스트 볼륨(`/usr/local/docker/rss-feed-server/`)에 운영용 `rss-feed-server.json` 사전 배치 (`secrets` 서브모듈 관리)

## 2. 로컬 개발 환경 실행

### 2.1 저장소 클론 및 설정 준비
```bash
git clone https://github.com/DarkKaiser/rss-feed-server.git
cd rss-feed-server

# (운영 설정/CA 인증서가 필요한 경우 서브모듈 초기화)
git submodule update --init --recursive
```

프로젝트 루트의 `rss-feed-server.json`은 기본적으로 `"debug": true`, `"ws": { "listen_port": 80 }`으로 설정되어 있습니다.
- 로컬에서 `notify-server` 없이 테스트할 때는 `"debug": true`를 유지하면 알림 클라이언트 초기화를 우회해 실행할 수 있으므로 `secrets` 서브모듈 없이도 바로 실행할 수 있습니다.
- `80` 포트는 시스템 예약 포트(1024 미만)이므로, 관리자 권한 없이 로컬에서 바로 실행하려면 `RSSFEED_WS__LISTEN_PORT=8080` 환경 변수로 포트를 오버라이드하는 것을 권장합니다.

#### `secrets` 비공개 서브모듈 파일 (운영 호스트 배치용)
`secrets/` 디렉토리는 별도 비공개 저장소(`rss-feed-server-secrets`)의 Git 서브모듈로 관리되며, `.dockerignore`에 의해 Docker 빌드 컨텍스트에서는 제외됩니다. 운영 서버 기동 시 호스트 볼륨에 아래 설정 파일이 필요합니다.

| 파일 경로 | 용도 | 필요 키 / 내용 |
| :--- | :--- | :--- |
| `secrets/rss-feed-server.운영.json` | 운영 환경 설정 파일 (호스트 `/usr/local/docker/rss-feed-server/rss-feed-server.json`에 배치) | 최상위 키: `debug`, `rss_feed`(`max_item_count`, `providers`), `ws`(`tls_server`, `tls_cert_file`, `tls_key_file`, `listen_port`, `trusted_proxies`), `notify_api`(`url`, `app_key`, `application_id`) |

### 2.2 실행, 테스트 및 코드 생성

```bash
# 로컬 실행 (macOS / Linux bash — 8080 포트로 오버라이드)
RSSFEED_WS__LISTEN_PORT=8080 go run ./cmd/rss-feed-server
```

```powershell
# 로컬 실행 (Windows PowerShell — 8080 포트로 오버라이드)
$env:RSSFEED_WS__LISTEN_PORT="8080"; go run ./cmd/rss-feed-server
```

서버가 시작되면 브라우저에서 아래 주소로 동작을 확인할 수 있습니다.
- **RSS 피드 대시보드**: `http://localhost:8080/`
- **개별 RSS 피드 예시**: `http://localhost:8080/yeosu-cityhall-news.xml`
- **Swagger UI**: `http://localhost:8080/swagger/index.html`

```bash
# 전체 단위 테스트 및 커버리지 확인
go test ./cmd/... ./internal/... -v -coverprofile=coverage.out
go tool cover -func=coverage.out | tail -n 1

# stringer 등 코드 자동 생성 (예: internal/errors/errortype_string.go)
go generate ./...

# Swagger 문서 재생성 (docs/docs.go, docs/swagger.json, docs/swagger.yaml)
swag init -g cmd/rss-feed-server/main.go
```

## 3. Docker 빌드 및 실행

### 3.1 멀티스테이지 빌드 구조 ([Dockerfile](../Dockerfile))
1. **Tester 스테이지 (`golang:1.25-bookworm`)**
   - 메인 저장소의 공개 중간 CA 인증서(`certs/Sectigo_RSA_Domain_Validation_Secure_Server_CA.crt`)를 OS 신뢰 인증서 저장소에 등록(`update-ca-certificates`).
   - `stringer@v0.42.0`, `swag@v1.16.6` 선설치 및 `go.mod`/`go.sum` 먼저 복사로 레이어 캐싱 최적화.
   - `go generate ./...`, `swag init -g cmd/rss-feed-server/main.go`, `go test ./... -v -coverprofile=coverage.out` 실행.
2. **Builder 스테이지 (`FROM tester`)**
   - `CGO_ENABLED=1 GOOS=linux GOARCH=${TARGETARCH}`로 바이너리를 컴파일하고 `-ldflags`로 버전, Git 커밋 해시, 트리 상태, 빌드 일시·번호를 주입.
3. **Production 스테이지 (`debian:bookworm-slim`)**
   - 최소 패키지(`ca-certificates`, `tzdata`, `wget`, `jq`)만 설치하고 비루트 사용자 `appuser`(UID/GID `1000`)로 실행.
   - `builder`의 바이너리, `tester`에서 Sectigo 중간 CA가 병합된 `/etc/ssl/certs/ca-certificates.crt`, `docker-entrypoint.sh`를 복사하고 `/healthz` 기반 `HEALTHCHECK`(포트 `3443`, 30초 간격)와 `EXPOSE 3443`을 설정.

### 3.2 Entrypoint 동작 ([docker-entrypoint.sh](../docker-entrypoint.sh))
컨테이너 기동 시 다음 작업을 자동으로 수행합니다.
1. `/docker-entrypoint/dist/rss-feed-server` 바이너리를 볼륨 경로(`/usr/local/app/`)로 이동하고 실행 권한 확인.
2. 호스트 볼륨에서 마운트된 운영 설정 파일(`/usr/local/app/rss-feed-server.json`)의 존재 여부 및 `jq empty`로 JSON 문법 유효성 검증(미존재 또는 JSON 오류 시 즉시 종료).
3. `exec /usr/local/app/rss-feed-server` 실행(PID 1로 대체되어 `SIGTERM` 시그널이 Go 프로세스에 직접 전달됨 → Graceful Shutdown 보장).

### 3.3 이미지 빌드 및 컨테이너 구동
```bash
# Docker 이미지 빌드 (secrets 서브모듈 없이도 빌드 가능)
docker build \
  --build-arg APP_VERSION=$(git describe --tags --always --dirty) \
  --build-arg GIT_COMMIT_HASH=$(git rev-parse --short HEAD) \
  --build-arg BUILD_DATE=$(date -u +'%Y-%m-%dT%H:%M:%SZ') \
  -t darkkaiser/rss-feed-server:latest .

# 기존 컨테이너 정리
docker ps -aq --filter name=rss-feed-server | grep -q . && \
  docker container stop rss-feed-server && \
  docker container rm rss-feed-server

# 컨테이너 실행 (경로 및 호스트 매핑은 운영 환경에 맞게 조정)
docker run -d --name rss-feed-server \
  -e TZ=Asia/Seoul \
  -v /usr/local/docker/rss-feed-server:/usr/local/app \
  -v /usr/local/docker/nginx-proxy-manager/letsencrypt:/etc/letsencrypt:ro \
  -p 3443:3443 \
  --add-host=api.darkkaiser.com:<INTERNAL_API_IP> \
  --restart="always" \
  darkkaiser/rss-feed-server:latest
```

- **컨테이너 운영 참고**:
  - `-e TZ=Asia/Seoul`을 반드시 지정해야 한국 기준 당일 게시글 시각(`HH:MM`) 파싱 및 보관 기한 계산이 정확하게 동작합니다.
  - 서버가 주기적으로 재시작되는 환경에서는 부팅 시마다 `Initialize`(마이그레이션) → `SyncProviders`(설정 동기화) → `PurgeOldArticles`(만료 삭제) → `Vacuum`(공간 회수)이 자동으로 순차 수행되어 DB 크기와 단편화가 최적으로 유지됩니다.

## 4. SSL / TLS 인증서 및 리버스 프록시 연동

운영 환경에서는 컨테이너 자체는 내부 HTTPS 포트 **`3443`**에서 리스닝하고, 앞단의 **Nginx Proxy Manager**가 외부 표준 HTTPS 포트(**`443`**) 트래픽을 받아 프록시합니다. 따라서 외부 사용자는 포트 번호 없이 **`https://rss.darkkaiser.com`**으로 대시보드와 모든 RSS 피드에 접근합니다.

```text
클라이언트 (RSS 리더 / 브라우저)
   │  HTTPS (443): https://rss.darkkaiser.com/ssangbong-elementary-school-news.xml
   ▼
Nginx Proxy Manager (리버스 프록시 / Let's Encrypt 인증서 관리)
   │  HTTPS (3443): 컨테이너 내부 포트로 전달
   ▼
rss-feed-server 컨테이너 (:3443, ws.tls_server: true)
```

- **호스트 인증서 마운트 경로**: `/usr/local/docker/nginx-proxy-manager/letsencrypt` → 컨테이너 `/etc/letsencrypt:ro`
- **운영 설정 예시 (`ws`)**:
  ```json
  "ws": {
    "tls_server": true,
    "tls_cert_file": "/etc/letsencrypt/live/npm-1/fullchain.pem",
    "tls_key_file": "/etc/letsencrypt/live/npm-1/privkey.pem",
    "listen_port": 3443,
    "trusted_proxies": ["127.0.0.1", "172.17.0.0/16"]
  }
  ```
- TLS가 활성화되면 API 서버의 `Secure` 미들웨어가 자동으로 HSTS(`max-age=31536000; includeSubDomains`) 헤더를 추가합니다.

### 배포 후 동작 확인 체크리스트
- **헬스체크**: `curl -fsS https://rss.darkkaiser.com/healthz`에서 `200 OK` 및 `ok` 응답 확인
- **RSS 피드 대시보드**: `https://rss.darkkaiser.com/` 접속 시 등록된 채널 카드와 구독 링크 표시 확인
- **RSS 2.0 XML 응답**: `curl -I https://rss.darkkaiser.com/yeosu-cityhall-news.xml`에서 `200 OK`, `application/rss+xml; charset=UTF-8`, `Cache-Control: public, max-age=60` 확인
- **Swagger UI**: `https://rss.darkkaiser.com/swagger/index.html` 정상 로드 확인

## 5. GitHub Actions CI/CD 파이프라인 ([.github/workflows/deploy.yml](../.github/workflows/deploy.yml))

`main` 브랜치 푸시(`LICENSE`, `docs/**`, `**/*.md` 제외) 또는 수동 실행(`workflow_dispatch`) 시 아래 2단계 잡이 순차 실행됩니다.

1. **`build-and-push` (`ubuntu-24.04-arm`)**:
   - 필수 Secret(`TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`) 확인 및 Git 메타데이터(`git describe --tags`, 커밋 해시, 트리 상태) 추출.
   - `Dockerfile` `tester` 스테이지 빌드로 `go generate`, `swag init`, 전체 단위 테스트를 수행하고 `coverage.out` 요약 출력 및 아티팩트 보관(30일).
   - `linux/arm64` 프로덕션 이미지를 빌드해 GHCR(`ghcr.io/darkkaiser/rss-feed-server:latest`, `:{VERSION_TAG}`)에 푸시(실패 시 텔레그램 알림).
2. **`deploy` (`ubuntu-latest`)**:
   - GitHub Secrets(`SSH_HOST`, `SSH_PORT`, `SSH_USER`, `SSH_KEY`)로 라즈베리파이에 SSH 접속해 `/usr/local/docker/rss-feed-server`에서 `docker compose pull` 및 `docker compose up -d --remove-orphans` 실행.
   - 컨테이너 내부 `/healthz`(HTTPS/HTTP `3443`) 응답을 2초 간격 최대 15회(30초) 확인하고 미사용 구버전 이미지 정리(`docker image prune -f`) 후 성공/실패 결과를 텔레그램으로 발송.
