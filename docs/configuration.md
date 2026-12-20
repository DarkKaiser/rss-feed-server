# 설정 가이드

`rss-feed-server`는 [knadh/koanf/v2](https://github.com/knadh/koanf)를 사용해 설정을 로드하고, [go-playground/validator/v10](https://github.com/go-playground/validator)으로 시작 시점에 모든 설정의 정합성을 검증합니다([internal/config/config.go](../internal/config/config.go), [config_types.go](../internal/config/config_types.go), [config_validator.go](../internal/config/config_validator.go)).

## 1. 설정 로드 우선순위

애플리케이션은 실행 시 작업 디렉토리의 `rss-feed-server.json` 파일을 읽으며, 아래 순서로 병합·덮어씁니다(뒤쪽이 우선).

1. **코드 내 기본값 (`newDefaultConfig`)**
   - `debug`: `false`
   - `rss_feed.max_item_count`: `10`
   - `ws.listen_port`: `8080`
2. **JSON 설정 파일 (`rss-feed-server.json`)**
   - 파일이 없거나 JSON 구문 오류가 있으면 서버 기동이 즉시 중단됩니다.
   - 구조체에 정의되지 않은 여분 필드는 운영 안정성을 위해 무시됩니다(`ErrorUnused: false`).
   - 저장소 루트에 포함된 기본 `rss-feed-server.json`은 로컬 테스트 편의를 위해 `debug: true`, `max_item_count: 150`, `ws.listen_port: 80`, 기본 5개 공급자로 구성되어 있습니다.
3. **환경 변수 (`RSSFEED_` 접두사)**
   - 접두사 `RSSFEED_`를 제거하고 소문자로 변환한 뒤, 이중 언더스코어(`__`)를 계층 구분자(`.`)로 치환해 JSON 설정을 덮어씁니다.

### 환경 변수 오버라이드 예시

| 환경 변수 | 매핑되는 JSON 경로 | 예시 값 |
| :--- | :--- | :--- |
| `RSSFEED_DEBUG` | `debug` | `true` |
| `RSSFEED_RSS_FEED__MAX_ITEM_COUNT` | `rss_feed.max_item_count` | `150` |
| `RSSFEED_WS__LISTEN_PORT` | `ws.listen_port` | `8080` 또는 `3443` |
| `RSSFEED_WS__TLS_SERVER` | `ws.tls_server` | `true` |
| `RSSFEED_WS__TLS_CERT_FILE` | `ws.tls_cert_file` | `/etc/letsencrypt/live/npm-1/fullchain.pem` |
| `RSSFEED_WS__TLS_KEY_FILE` | `ws.tls_key_file` | `/etc/letsencrypt/live/npm-1/privkey.pem` |
| `RSSFEED_WS__TRUSTED_PROXIES` | `ws.trusted_proxies` | `127.0.0.1,172.17.0.0/16` |
| `RSSFEED_NOTIFY_API__URL` | `notify_api.url` | `https://api.darkkaiser.com` |
| `RSSFEED_NOTIFY_API__APP_KEY` | `notify_api.app_key` | `your-app-key` |
| `RSSFEED_NOTIFY_API__APPLICATION_ID` | `notify_api.application_id` | `rss-feed-server` |

> **로컬 실행 팁**: 저장소의 `rss-feed-server.json`은 `ws.listen_port`가 `80`(시스템 예약 포트)으로 설정되어 있어 OS 권한이 필요하거나 기동 로그에 권장 경고(`Warn`)가 출력될 수 있습니다. 로컬에서 바로 테스트할 때는 `RSSFEED_WS__LISTEN_PORT=8080` 환경 변수로 포트를 임시 변경해 실행하는 것을 권장합니다.

## 2. 설정 파일 전체 스키마

### 최상위 항목 (`AppConfig`)

| 필드 | 타입 | 필수 | 코드 기본값 | 설명 |
| :--- | :--- | :---: | :--- | :--- |
| `debug` | `bool` | 선택 | `false` | 개발/디버그 모드. `true`이면 개발용 로거를 사용하고, `notify_api` 초기화 실패 시에도 경고만 출력하고 서버를 기동합니다. 운영 환경에서는 `false` 권장 |
| `rss_feed` | `object` | 필수 | - | RSS 피드 및 크롤링 공급자 설정 |
| `ws` | `object` | 필수 | - | HTTP/HTTPS 웹 서버 포트 및 TLS 설정 |
| `notify_api` | `object` | 선택* | - | `notify-server` 오류 알림 클라이언트 설정 (*`debug: false`일 때 유효한 설정 필수) |

### RSS 피드 설정 (`rss_feed`)

| 필드 | 타입 | 필수 | 검증 규칙 | 설명 |
| :--- | :--- | :---: | :--- | :--- |
| `max_item_count` | `uint` | 필수 | `> 0` (기본 `10`) | 단일 RSS 피드 응답에 포함할 최대 게시글 개수(대시보드 헤더에도 표시) |
| `providers` | `array` | 선택 | `id` 고유(`unique=ID`) | 크롤링 대상 공급자 목록(등록 순서대로 대시보드 카드 렌더링) |

### 공급자 설정 (`rss_feed.providers[]`)

| 필드 | 타입 | 필수 | 검증 규칙 | 설명 |
| :--- | :--- | :---: | :--- | :--- |
| `id` | `string` | 필수 | 비어있지 않음, 전체 목록 내 고유 | RSS 구독 URL 경로 식별자 (`/{id}`, `/{id}.xml`, 대소문자 무관) |
| `site` | `string` | 필수 | 지원 목록 일치 | `NaverCafe`, `YeosuCityHall`, `SsangbongElementarySchool` 중 하나 |
| `config` | `object` | 필수 | - | 공급자 상세 정보 |
| `scheduler.time_spec` | `string` | 필수 | 유효한 6필드 Cron (`cronx.Validate`) | 크롤링 실행 주기 (`초 분 시 일 월 요일`, 대시보드 메타 영역 표시) |

### 공급자 상세 설정 (`rss_feed.providers[].config`)

| 필드 | 타입 | 필수 | 검증 규칙 | 설명 |
| :--- | :--- | :---: | :--- | :--- |
| `id` | `string` | 필수 | 비어있지 않음 | 사이트 내부 식별자 (네이버 카페의 경우 카페 URL 경로명으로 검색 폴백에 활용) |
| `name` | `string` | 필수 | 비어있지 않음 | RSS `<channel><title>` 및 대시보드 카드 제목(네이버 카페는 카드 표시 시 `"네이버카페 > "` 중복 접두사 자동 정리) |
| `description` | `string` | 선택 | - | RSS `<channel><description>` 및 대시보드 카드 설명 |
| `url` | `string` | 필수 | 비어있지 않음 | 대상 사이트 루트 URL (로드 시 후행 `/` 자동 제거, 대시보드 원본 링크로 연결) |
| `boards` | `array` | 선택 | `id` 고유(`unique=ID`) | 수집할 게시판 목록 (`id`, `name` 필수 / `type`, `category` 선택) |
| `archive_days` | `uint` | 선택 | `0` 이상 | DB 게시글 보관 일수. 서버 기동 시 초과 데이터 삭제 후 `VACUUM` 실행(`0`이면 무제한 보존) |
| `data` | `object` | 사이트별 | 사이트별 규칙 | Provider 전용 추가 설정 맵 |

### 웹 서버 설정 (`ws`)

| 필드 | 타입 | 필수 | 검증 규칙 | 설명 |
| :--- | :--- | :---: | :--- | :--- |
| `tls_server` | `bool` | 선택 | `false` | `true`이면 HTTPS(`StartTLS`) + HSTS 헤더 활성화 |
| `tls_cert_file` | `string` | 조건부 | `tls_server: true` 시 필수 및 실제 파일 존재 | TLS 인증서 파일 경로 (`fullchain.pem`) |
| `tls_key_file` | `string` | 조건부 | `tls_server: true` 시 필수 및 실제 파일 존재 | TLS 개인키 파일 경로 (`privkey.pem`) |
| `listen_port` | `int` | 필수 | `1 ~ 65535` (기본 `8080`) | 리스닝 포트. `1024` 미만 설정 시 기동 로그에 권장 경고(`Warn`) 출력 |
| `trusted_proxies` | `[]string` | 선택 | `[]` | `X-Forwarded-For` 헤더를 신뢰할 리버스 프록시 IP 또는 CIDR 목록. 비어 있으면 프록시 헤더를 신뢰하지 않고 직접 연결 IP(`RemoteAddr`)만 사용하며, 유효하지 않은 항목은 경고 로그 후 무시 |

### 알림 서버 설정 (`notify_api`)

| 필드 | 타입 | 설명 |
| :--- | :--- | :--- |
| `url` | `string` | `notify-server` 기본 URL |
| `app_key` | `string` | 인증용 App Key |
| `application_id` | `string` | 알림 출처 애플리케이션 ID |

## 3. 기본 등록 공급자 요약 (`rss-feed-server.json`)

기본 설정 파일에는 아래 5개 공급자가 사전 구성되어 있습니다.

| 피드 ID (`id`) | 사이트 유형 (`site`) | 공급자 이름 | 게시판 수 | 운영 구독 주소 |
| :--- | :--- | :--- | :---: | :--- |
| `ludypang` | `NaverCafe` | 네이버카페 > 여순광 돈되는 부동산 정보 | 17 | `https://rss.darkkaiser.com/ludypang.xml` |
| `yeosumam` | `NaverCafe` | 네이버카페 > 여수맘들 모여라 | 10 | `https://rss.darkkaiser.com/yeosumam.xml` |
| `dlsghkwlghks` | `NaverCafe` | 네이버카페 > 행복한 여수시민들 | 8 | `https://rss.darkkaiser.com/dlsghkwlghks.xml` |
| `yeosu-cityhall-news` | `YeosuCityHall` | 여수시청 | 6 | `https://rss.darkkaiser.com/yeosu-cityhall-news.xml` |
| `ssangbong-elementary-school-news` | `SsangbongElementarySchool` | 쌍봉초등학교 | 7 | `https://rss.darkkaiser.com/ssangbong-elementary-school-news.xml` |

## 4. 사이트별 `boards` 및 `data` 설정 규칙

### 4.1 `NaverCafe` (네이버 카페)
- `data.club_id` (**필수**, 문자열): 네이버 카페 고유 Club ID. 여러 Provider 간에 동일한 `club_id`를 중복 설정하면 검증 에러가 발생합니다.
- `data.crawling_delay_minutes` (선택, 정수, 기본값 `40`): 네이버 검색 색인 반영 지연을 고려해 당일 신규 게시글의 수집을 보류할 대기 시간(분). 생략하거나 `0` 이하를 입력하면 자동으로 `40`분이 적용됩니다.
- `boards[].type`: 사용하지 않음(`""`). `boards[].id`에는 네이버 카페 `menuId`를 지정합니다.

```json
{
  "id": "ludypang",
  "site": "NaverCafe",
  "config": {
    "id": "ludypang",
    "name": "네이버카페 > 여순광 돈되는 부동산 정보",
    "description": "여수 순천 광양 돈되는 부동산 정보 리얼 재테크 커뮤니티",
    "url": "https://cafe.naver.com/ludypang",
    "boards": [
      { "id": "222", "name": "부동산 고시/공고", "type": "", "category": "여순광 부동산 정보" }
    ],
    "archive_days": 90,
    "data": {
      "club_id": "12303558",
      "crawling_delay_minutes": 40
    }
  },
  "scheduler": { "time_spec": "0 */10 * * * *" }
}
```

### 4.2 `YeosuCityHall` (여수시청)
- `data`: 별도 항목 없음(`{}`).
- `boards[].id`: 여수시청 URL 경로 세그먼트(`/www/govt/news/{id}`).
- `boards[].type` (**필수**):
  - `L_1`: 일반 목록형 게시판 (공지사항 `notice`, 타기관소식 `other_news`)
  - `L_2`: 분류 포함 목록형 게시판 (보도/해명자료 `release`, 시험/채용공고 `recruit` — 제목 앞에 `[ 분류 ]` 자동 부착)
  - `P`: 포토뉴스형 게시판 (여수주요소식 `hotnews`)
  - `C`: 카드뉴스형 게시판 (카드뉴스 `card_news`)

```json
{
  "id": "yeosu-cityhall-news",
  "site": "YeosuCityHall",
  "config": {
    "id": "yeosu-cityhall-news",
    "name": "여수시청",
    "description": "여수시 관련 소식",
    "url": "https://www.yeosu.go.kr",
    "boards": [
      { "id": "hotnews", "name": "여수주요소식", "type": "P", "category": "열린시정 > 여수소식" },
      { "id": "notice", "name": "공지사항", "type": "L_1", "category": "열린시정 > 여수소식" },
      { "id": "release", "name": "보도/해명자료", "type": "L_2", "category": "열린시정 > 여수소식" },
      { "id": "card_news", "name": "카드뉴스", "type": "C", "category": "열린시정 > 여수소식" }
    ],
    "archive_days": 90,
    "data": {}
  },
  "scheduler": { "time_spec": "0 18,38,58 * * * *" }
}
```

### 4.3 `SsangbongElementarySchool` (여수 쌍봉초등학교)
- `data`: 별도 항목 없음(`{}`).
- `url`: `https://ys-ssangbong.jge.es.kr` (전남교육청 도메인 개편 반영).
- `boards[].id`: 게시판 메뉴/게시판 ID (`mi`, `bbsId` 파라미터로 사용).
- `boards[].type` (**필수**):
  - `L_1`: 일반 목록형 게시판 (공지사항 `156452`, 가정통신문 `156455`, 체험/행사활동안내 `156457`, 늘봄프로그램 `156473`, 학부모회 `156443`)
  - `P_1`: 포토 갤러리형 게시판 (학교앨범 `156453`, 늘봄갤러리 `156475`)

```json
{
  "id": "ssangbong-elementary-school-news",
  "site": "SsangbongElementarySchool",
  "config": {
    "id": "ssangbong-elementary-school-news",
    "name": "쌍봉초등학교",
    "description": "쌍봉초등학교 관련 소식",
    "url": "https://ys-ssangbong.jge.es.kr",
    "boards": [
      { "id": "156452", "name": "공지사항", "type": "L_1", "category": "알림마당" },
      { "id": "156453", "name": "학교앨범", "type": "P_1", "category": "알림마당" }
    ],
    "archive_days": 90,
    "data": {}
  },
  "scheduler": { "time_spec": "0 19,39,59 * * * *" }
}
```

## 5. Cron 스케줄 표현식 (`scheduler.time_spec`)

`cronx.StandardParser()`를 사용하므로 **초 단위까지 포함한 6개 필드**로 작성합니다.

```text
┌───────── 초 (0 - 59)
│ ┌─────── 분 (0 - 59)
│ │ ┌───── 시 (0 - 23)
│ │ │ ┌─── 일 (1 - 31)
│ │ │ │ ┌─ 월 (1 - 12)
│ │ │ │ │ ┌ 요일 (0 - 6, 일요일=0)
* * * * * *
```

- `0 */5 * * * *`: 매 5분마다 정각(0초)에 실행
- `0 18,38,58 * * * *`: 매시 18분, 38분, 58분 0초에 실행
- 이전 실행이 끝나지 않은 상태에서 다음 주기가 도래하면 `cron.SkipIfStillRunning`에 의해 중복 실행을 자동으로 건너뜁니다.
