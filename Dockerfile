# ------------------------------------------
# 1. Test & Code Generation Image
# ------------------------------------------
FROM golang:1.25-bookworm AS tester

WORKDIR /go/src/app/

# [CA 인증서 등록 1/2] Sectigo 공개 중간 CA 인증서를 OS 인증서 보관소(/usr/local/share/ca-certificates/)에 복사
# - 배경: 일부 크롤링 대상 사이트가 서버 인증서만 전달하고 중간 CA 체인을 누락할 경우,
#         웹 브라우저와 달리 Go(crypto/tls)는 중간 인증서를 자동 조회(AIA)하지 않아
#         "x509: certificate signed by unknown authority" 오류가 발생함
# - 보안: 개인키가 없는 공개 중간 CA 인증서(발급자: USERTrust RSA CA, 유효기간: ~2030-12-31)이므로
#         비공개 secrets 서브모듈이 아닌 메인 저장소(certs/)에 안전하게 보관 가능
# - 권한 644: 소유자(root)만 수정 가능, 그 외 사용자(appuser 포함)는 읽기만 허용
# - 캐시 최적화: 소스 코드(COPY . .) 이전에 배치하여 코드가 변경되어도 레이어 캐시 유지
# - 참고: Debian의 update-ca-certificates는 확장자가 .crt인 파일만 인식함
COPY --chmod=644 certs/Sectigo_RSA_Domain_Validation_Secure_Server_CA.crt /usr/local/share/ca-certificates/

# [CA 인증서 등록 2/2] 복사된 중간 CA 인증서를 시스템 통합 인증서 번들(/etc/ssl/certs/ca-certificates.crt)에 병합
# - 이후 Go 테스트(tester)와 프로덕션 이미지(COPY --from=tester)에서 병합된 번들을 그대로 사용함
RUN /usr/sbin/update-ca-certificates

# 코드 생성·Swagger 도구 선설치 (소스 변경 시 재설치 방지)
RUN go install golang.org/x/tools/cmd/stringer@v0.42.0 && \
	go install github.com/swaggo/swag/cmd/swag@v1.16.6

# 의존성 캐싱 최적화 (go.mod, go.sum 변경 시에만 재다운로드)
COPY go.mod go.sum ./
RUN go mod download

# 소스 코드 복사
COPY . .

# 코드 생성, Swagger 문서 갱신 및 테스트·커버리지 검증 (실패 시 빌드 중단)
RUN go generate ./... && \
	swag init -g cmd/rss-feed-server/main.go && \
	go test ./... -v -coverprofile=coverage.out

# golangci-lint 설치 및 실행
# 현재 다수의 린트 오류(errcheck, gosimple 등)로 인해 비활성화
# 린트 오류 수정은 별도 작업으로 진행 예정
# COPY --from=golangci/golangci-lint:v1.62.2 /usr/bin/golangci-lint /usr/bin/golangci-lint

# 린트 검사 실행 (실패 시 빌드 중단)
# RUN golangci-lint run ./...

# ------------------------------------------
# 2. Build Image (메타데이터 주입 및 CGO ARM64 바이너리 컴파일)
# ------------------------------------------
FROM tester AS builder

ARG APP_NAME=rss-feed-server
ARG APP_VERSION=unknown
ARG GIT_COMMIT_HASH=unknown
ARG GIT_TREE_STATE=clean
ARG BUILD_DATE=unknown
ARG BUILD_NUMBER=unknown
ARG TARGETARCH

RUN CGO_ENABLED=1 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath \
	-ldflags="-s -w \
	-X 'github.com/darkkaiser/rss-feed-server/internal/version.appVersion=${APP_VERSION}' \
	-X 'github.com/darkkaiser/rss-feed-server/internal/version.gitCommitHash=${GIT_COMMIT_HASH}' \
	-X 'github.com/darkkaiser/rss-feed-server/internal/version.gitTreeState=${GIT_TREE_STATE}' \
	-X 'github.com/darkkaiser/rss-feed-server/internal/version.buildDate=${BUILD_DATE}' \
	-X 'github.com/darkkaiser/rss-feed-server/internal/version.buildNumber=${BUILD_NUMBER}'" \
	-o ${APP_NAME} ./cmd/rss-feed-server

# ------------------------------------------
# 3. Production Image
# ------------------------------------------
FROM debian:bookworm-slim

ARG APP_NAME=rss-feed-server

# 필수 패키지 설치 및 비루트 사용자(1000:1000) 생성
RUN apt-get update && \
	apt-get install -y --no-install-recommends ca-certificates tzdata wget jq && \
	rm -rf /var/lib/apt/lists/* && \
	groupadd -g 1000 appuser && \
	useradd -r -u 1000 -g appuser appuser && \
	mkdir -p /docker-entrypoint/dist /usr/local/app && \
	chown -R appuser:appuser /docker-entrypoint /usr/local/app

WORKDIR /docker-entrypoint/dist/

# 빌드 바이너리 및 엔트리포인트 복사
COPY --from=builder --chown=appuser:appuser /go/src/app/${APP_NAME} .
COPY --chown=appuser:appuser --chmod=755 docker-entrypoint.sh /docker-entrypoint/

# [CA 인증서 반영] tester 스테이지에서 Sectigo 중간 CA가 병합된 시스템 통합 인증서 번들을 복사
# - 프로덕션 이미지에서 update-ca-certificates를 재실행하지 않고도 크롤링 대상의 HTTPS 인증서 체인을 신뢰함
COPY --from=tester /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# 빌드 메타데이터 주입 (매 빌드마다 바뀌므로 파일 복사 이후 마지막에 배치)
ARG APP_VERSION=unknown
ARG GIT_COMMIT_HASH=unknown
ARG GIT_TREE_STATE=clean
ARG BUILD_DATE=unknown
ARG BUILD_NUMBER=unknown

LABEL org.opencontainers.image.created="${BUILD_DATE}" \
	org.opencontainers.image.authors="DarkKaiser" \
	org.opencontainers.image.url="https://github.com/DarkKaiser/rss-feed-server" \
	org.opencontainers.image.source="https://github.com/DarkKaiser/rss-feed-server" \
	org.opencontainers.image.version="${APP_VERSION}" \
	org.opencontainers.image.revision="${GIT_COMMIT_HASH}" \
	org.opencontainers.image.title="RSS Feed Server" \
	org.opencontainers.image.description="웹 페이지 스크래핑 및 RSS 피드 제공 서버 (네이버 카페, 여수시청, 여수 쌍봉초등학교)" \
	build.number="${BUILD_NUMBER}"

ENV TZ=Asia/Seoul \
	APP_NAME="${APP_NAME}" \
	APP_VERSION="${APP_VERSION}" \
	GIT_COMMIT_HASH="${GIT_COMMIT_HASH}" \
	GIT_TREE_STATE="${GIT_TREE_STATE}" \
	BUILD_DATE="${BUILD_DATE}" \
	BUILD_NUMBER="${BUILD_NUMBER}"

WORKDIR /usr/local/app/

USER appuser

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
	CMD wget --no-check-certificate -qO /dev/null --timeout=3 https://127.0.0.1:3443/healthz || wget -qO /dev/null --timeout=3 http://127.0.0.1:3443/healthz || exit 1

EXPOSE 3443

ENTRYPOINT ["/docker-entrypoint/docker-entrypoint.sh"]
CMD ["/usr/local/app/rss-feed-server"]
