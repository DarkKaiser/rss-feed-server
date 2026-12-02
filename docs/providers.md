# 크롤러 Provider 가이드

이 문서는 현재 구현된 3개 크롤링 Provider의 동작 방식과, 새로운 사이트 크롤러를 추가하는 방법을 설명합니다.

## 1. 지원 Provider 비교

| 항목 | `NaverCafe` | `YeosuCityHall` | `SsangbongElementarySchool` |
| :--- | :--- | :--- | :--- |
| **패키지** | `provider/navercafe` | `provider/yeosucityhall` | `provider/ssangbonges` |
| **목록 수집 방식** | JSON API (`GET`) | HTML 파싱 (`GET`) | HTML 파싱 (`POST` Form) |
| **최대 탐색 페이지** | 10페이지 (페이지당 50건) | 3페이지 | 3페이지 |
| **본문 병렬 Worker** | 최대 3개 | 최대 2개 | 최대 2개 |
| **커서 관리 단위** | 사이트 전역 단일 커서 (`EmptyBoardID`) | 게시판별 개별 커서 (`boardID`) | 게시판별 개별 커서 (`boardID`) |
| **특수 처리** | 3단계 본문 폴백, 색인 지연 필터(`crawling_delay_minutes`) | 4종 게시판 타입, `inspectPageStatus` 상태 판별 | 조회 `POST` 재시도 허용(`WithRetryableRequest`), 비공개 `학교앨범(156453)` 썸네일 우회, 고정 공지(`td.mPre`) 스킵 |

## 2. Provider별 상세 동작

### 2.1 `NaverCafe` ([internal/service/crawl/provider/navercafe](../internal/service/crawl/provider/navercafe))
1. **목록 수집 (JSON API)**
   - `GET https://apis.naver.com/cafe-web/cafe2/ArticleListV2.json?search.clubid={clubID}&search.queryType=lastArticle&search.page={page}&search.perPage=50`
   - 답글(`replyArticle: true`)은 건너뜁니다.
   - 카페 전체글을 한 번에 순회하므로 설정에 없는 게시판의 글이라도 커서(`newCursor`)는 전진시키고, 설정에 등록된 게시판(`HasBoard`)의 글만 최종 수집 목록에 포함합니다.
2. **색인 반영 지연 필터 (`crawling_delay_minutes`)**
   - 작성 시각이 `현재 시각 - crawling_delay_minutes`(기본 40분) 이내인 당일 글은 아직 검색 색인에 반영되지 않았을 수 있어 수집과 커서 갱신을 다음 사이클로 보류합니다.
3. **3단계 본문 수집 폴백 전략**
   - **1순위 — 공식 JSON API (`crawlContentViaAPI`)**: `GET https://article.cafe.naver.com/gw/v4/cafes/{clubID}/articles/{articleID}` 호출. `contentHtml`에서 텍스트·이미지를 추출하고, 목록에서 시각이 누락된 과거 글의 `writeDate`를 보정합니다.
   - **2순위 — 모바일 게시글 HTML (`crawlContentViaPage`)**: 1순위 실패 또는 빈 본문 시 직접 HTML 조회.
   - **3순위 — 네이버 검색 결과 (`crawlContentViaSearch`)**: 비공개·접근 제한 등으로 직접 조회가 불가할 때 검색 스니펫으로 보완.
   - 모든 단계가 에러 없이 빈 본문이면 `provider.ErrContentUnavailable`을 반환해 불필요한 재시도를 중단합니다.

### 2.2 `YeosuCityHall` ([internal/service/crawl/provider/yeosucityhall](../internal/service/crawl/provider/yeosucityhall))
1. **목록 수집 (`GET`)**
   - `{url}/www/govt/news/{board_id}?page={page}`로 HTML을 조회합니다.
   - 4가지 게시판 유형(`L_1`, `L_2`, `P`, `C`)에 맞는 CSS 셀렉터를 적용하며, 리스트형에서는 상단 고정 공지(`tr.notice`)를 제외합니다.
2. **페이지 상태 정밀 판별 (`inspectPageStatus`)**
   - 게시글 행이 0건일 때 단순히 실패로 간주하지 않고, 공지글만 존재하는 경우·`td.data_none` 안내 행·부모 컨테이너(`articleGroupSelector`) 존재 여부를 교차 검증하여 **빈 게시판 / 마지막 페이지 도달 / 웹사이트 DOM 구조 변경(`pageStatusCSSError`)**을 정확히 구분합니다.
   - DOM 구조 변경이 감지되면 즉시 관리자 알림(`ReportError`)을 전송합니다.
3. **중복 판별 및 롤백 정책**
   - 정수 ID 비교를 우선하고, 변환 불가 시 문자열 길이 우선 사전순 비교로 폴백하며, 등록일(날짜 단위 `YYYY-MM-DD`)을 2차 안전망으로 사용합니다.
   - 특정 게시판의 페이지 수집이 실패하면 해당 게시판은 롤백하되, 나머지 정상 게시판은 격리 처리하여 계속 수집합니다.

### 2.3 `SsangbongElementarySchool` ([internal/service/crawl/provider/ssangbonges](../internal/service/crawl/provider/ssangbonges))
1. **POST 폼 방식 요청 (`fetchHTMLViaPostForm`)**
   - 대상 사이트 보안 정책상 GET 쿼리 요청을 허용하지 않으므로, 내부 URL(`.../selectNttList.do?mi={id}&bbsId={id}&currPage={page}`)을 `?` 기준으로 분리해 `application/x-www-form-urlencoded` 본문으로 `POST` 전송합니다.
   - 상세 페이지(`.../selectNttInfo.do?mi={id}&bbsId={id}&nttSn={articleID}`) 역시 동일한 방식으로 요청합니다.
   - 단순 페이지 조회 목적의 `POST` 요청이므로 `fetcher.WithRetryableRequest(ctx)`를 적용해, 일시적 TLS·네트워크 장애 시 `RetryFetcher`의 지수 백오프 재시도가 정상 동작하도록 구성합니다.
2. **게시판 유형 및 예외 처리**
   - `L_1`(목록형): 상단 고정 공지 행(`td.mPre`)을 스킵하여 커서 조기 종료 오작동을 방지합니다.
   - `P_1`(포토 갤러리형): 비공개 처리된 `학교앨범(156453)` 게시판은 상세 조회가 차단되어 있으므로 목록의 `span` 인라인 `background-image:url(...)` 썸네일을 본문으로 대체하고 작성자를 `쌍봉초등학교`로 고정합니다.
   - 본문 내 `data:image/` Base64 인라인 이미지는 모바일 RSS 리더 메모리 보호를 위해 제외합니다.

## 3. 신규 Provider 추가 개발 가이드

새로운 사이트 크롤러를 추가하려면 아래 절차를 따릅니다.

1. **사이트 상수 및 설정 검증 추가** ([internal/config/config_types.go](../internal/config/config_types.go))
   - `ProviderSite` 상수에 새 사이트 키를 추가합니다.
   - `ProviderConfig.validate()`의 `switch` 분기에 해당 사이트의 검증 로직(및 필요한 `data` 필드 검사)을 추가합니다.
2. **Provider 패키지 생성** (`internal/service/crawl/provider/<site>/`)
   - `*provider.Base`를 임베딩하는 `crawler` 구조체를 작성합니다.
   - `init()`에서 `provider.MustRegister(config.ProviderSite..., &provider.CrawlerConfig{NewCrawler: newCrawler})`로 팩토리를 등록합니다.
   - 전용 `data` 설정이 필요하면 `provider.Defaulter`/`provider.Validator`를 구현해 `provider.ParseSettings[T]`로 파싱합니다.
   - `c.SetCrawlArticles(c.crawlArticles)`를 바인딩합니다. 반환 게시글 슬라이스는 **오래된 글 → 최신 글 순서**로 정렬하여 DB 삽입 순서 일관성을 유지합니다.
   - 본문에 `<img>` 태그를 생성할 때는 반드시 `provider.SanitizeImageURL`을 통과시켜 위험한 URL 스킴(`javascript:`, `data:` 등)을 차단하고, 일부 RSS 리더 앱(예: Plenary)의 인라인 스타일 파싱 무한로딩을 방지하기 위해 `style` 속성 없이 `<img src="..." alt="...">` 형태로 생성합니다.
3. **크롤링 서비스에 자동 등록 연결** ([internal/service/crawl/service.go](../internal/service/crawl/service.go))
   - 상단 import에 `_ "github.com/darkkaiser/rss-feed-server/internal/service/crawl/provider/<site>"` blank import를 추가해 `init()` 등록이 실행되도록 합니다.
4. **단위 테스트 작성 및 검증**
   - `fetcher` 모킹 또는 `httptest.Server`를 활용해 목록 파싱, 본문 추출, 커서 조기 종료, DOM 변경 감지 케이스를 테스트하고 `go test ./...`로 검증합니다.
