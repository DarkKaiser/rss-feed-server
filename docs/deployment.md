# 빌드 및 배포 가이드

이 문서는 로컬 개발 환경 실행부터 Docker 멀티스테이지 빌드, SSL/TLS 연동, Jenkins CI/CD 파이프라인까지의 전체 절차를 안내합니다.

## 1. 사전 요구 사항

- **로컬 개발**: Go `1.25` 이상, CGO 활성화 환경(SQLite3 드라이버 `github.com/mattn/go-sqlite3` 빌드용 GCC 등)
- **문서/코드 생성 도구 (선택)**:
  ```bash
  go install golang.org/x/tools/cmd/stringer@v0.42.0
  go install github.com/swaggo/swag/cmd/swag@v1.16.6
  ```
- **Docker 프로덕션 빌드**: Docker Engine, `secrets` 서브모듈 체크아웃

## 2. 로컬 개발 환경 실행

### 2.1 저장소 클론 및 설정 준비
```bash
git clone https://github.com/DarkKaiser/rss-feed-server.git
cd rss-feed-server

# (운영 설정/CA 인증서가 필요한 경우 서브모듈 초기화)
git submodule update --init --recursive
```

프로젝트 루트의 `rss-feed-server.json`을 로컬 환경에 맞게 수정합니다. 로컬에서 `notify-server` 없이 테스트하려면 `"debug": true`로 설정하면 알림 클라이언트 초기화를 우회해 실행할 수 있습니다.

### 2.2 실행, 테스트 및 코드 생성
```bash
# 로컬 실행 (작업 디렉토리의 rss-feed-server.json 및 rss-feed-server.db 사용)
go run ./cmd/rss-feed-server

# 전체 단위 테스트 및 커버리지 확인
go test ./... -v -coverprofile=coverage.out
go tool cover -func=coverage.out | tail -n 1

# stringer 등 코드 자동 생성 (예: internal/errors/errortype_string.go)
go generate ./...

# Swagger 문서 재생성 (docs/docs.go, docs/swagger.json, docs/swagger.yaml)
swag init -g cmd/rss-feed-server/main.go
```

## 3. Docker 빌드 및 실행

### 3.1 멀티스테이지 빌드 구조 ([Dockerfile](../Dockerfile))
1. **Builder 스테이지 (`golang:1.25-bookworm`)**
   - `secrets/CA/Sectigo_RSA_Domain_Validation_Secure_Server_CA.crt`를 OS 신뢰 인증서 저장소에 등록(`update-ca-certificates`).
   - `go generate ./...` 및 `swag init -g cmd/rss-feed-server/main.go` 실행.
   - `go test ./... -v -coverprofile=coverage.out`로 빌드 전 테스트 검증.
   - `CGO_ENABLED=1`로 리눅스 바이너리를 빌드하고 `-ldflags`로 버전, Git 커밋 해시, 트리 상태, 빌드 일시·번호를 주입.
2. **Production 스테이지 (`debian:bookworm-slim`)**
   - 최소 패키지(`ca-certificates`, `tzdata`, `wget`, `jq`)만 설치하고 비루트 사용자 `appuser`(UID/GID `1000`)로 실행.
   - 빌드된 바이너리와 `secrets/rss-feed-server.운영.json`을 `/docker-entrypoint/dist/`에 배치하고 포트 `3443` 노출.

### 3.2 Entrypoint 동작 ([docker-entrypoint.sh](../docker-entrypoint.sh))
컨테이너 기동 시 다음 작업을 자동으로 수행합니다.
1. `/docker-entrypoint/dist/rss-feed-server` 바이너리를 볼륨 경로(`/usr/local/app/`)로 이동하고 실행 권한 확인.
2. `/docker-entrypoint/dist/rss-feed-server.json` 설정 파일을 `/usr/local/app/`로 이동하고 `jq empty`로 JSON 문법 유효성 검증.
3. 최종 파일 존재 여부 확인 후 `exec /usr/local/app/rss-feed-server` 실행(시그널이 Go 프로세스에 직접 전달되어 Graceful Shutdown 보장).

### 3.3 이미지 빌드 및 컨테이너 구동
```bash
# Docker 이미지 빌드 (secrets 서브모듈이 체크아웃되어 있어야 함)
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
  --add-host=api.darkkaiser.com:192.168.219.110 \
  --restart="always" \
  darkkaiser/rss-feed-server:latest
```

- **컨테이너 운영 참고**:
  - `-e TZ=Asia/Seoul`을 반드시 지정해야 한국 기준 당일 게시글 시각(`HH:MM`) 파싱 및 보관 기한 계산이 정확하게 동작합니다.
  - 서버가 주기적(예: 매일 1회)으로 재시작되는 환경에서는 부팅 시마다 `Initialize`(마이그레이션) → `SyncProviders`(설정 동기화) → `PurgeOldArticles`(만료 삭제) → `Vacuum`(공간 회수)이 자동으로 순차 수행되어 DB 크기와 단편화가 항상 최적으로 유지됩니다.

## 4. SSL / TLS 인증서 연동

운영 환경에서는 Nginx Proxy Manager가 발급·갱신하는 Let's Encrypt 인증서 디렉토리를 읽기 전용(`:ro`)으로 마운트하여 HTTPS(`ws.tls_server: true`)를 제공합니다.

- **호스트 마운트 경로**: `/usr/local/docker/nginx-proxy-manager/letsencrypt` → 컨테이너 `/etc/letsencrypt:ro`
- **설정 파일 예시**:
  ```json
  "ws": {
    "tls_server": true,
    "tls_cert_file": "/etc/letsencrypt/live/npm-1/fullchain.pem",
    "tls_key_file": "/etc/letsencrypt/live/npm-1/privkey.pem",
    "listen_port": 3443
  }
  ```
- TLS가 활성화되면 API 서버의 `Secure` 미들웨어가 자동으로 HSTS(`max-age=31536000; includeSubDomains`) 헤더를 추가합니다.

## 5. Jenkins CI/CD 파이프라인 ([Jenkinsfile](../Jenkinsfile))

`main` 브랜치 기준 자동 빌드 및 배포 파이프라인 단계는 다음과 같습니다.

1. **환경 검증**: 텔레그램 알림용 `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` 환경 변수 확인.
2. **준비 및 소스 체크아웃**: 워크스페이스 정리 후 `main` 브랜치와 `secrets` 서브모듈을 함께 체크아웃하고 Git 버전·커밋·트리 상태 메타데이터 추출.
3. **테스트 및 품질 검사**: `docker build --target builder` 실행으로 컨테이너 내부에서 전체 테스트 수행 후 `coverage.out`을 추출·아카이빙.
4. **테스트 이미지 정리**: 임시 `rss-feed-server:test` 이미지 삭제.
5. **프로덕션 이미지 빌드**: `darkkaiser/rss-feed-server:latest` 및 `:{APP_VERSION}` 태그로 최종 이미지 생성.
6. **컨테이너 교체 배포**: 기존 `rss-feed-server` 컨테이너를 중지·삭제하고 새 이미지로 실행한 뒤 `docker ps`로 상태 확인.
7. **이미지 정리**: dangling 이미지 및 최근 5개 버전을 초과하는 오래된 버전 태그 이미지 삭제.
8. **결과 알림**: 빌드 성공/실패 결과를 텔레그램 봇 메시지로 발송하고 워크스페이스 정리.
