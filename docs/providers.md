# 크롤러 Provider 가이드

이 문서는 현재 구현된 3개 크롤링 Provider의 동작 방식, 공통 크롤링 유틸리티, 그리고 새로운 사이트 크롤러를 추가하는 개발 절차를 설명합니다.

## 1. 지원 Provider 비교

| 항목 | `NaverCafe` | `YeosuCityHall` | `SsangbongElementarySchool` |
| :--- | :--- | :--- | :--- |
| **패키지** | `provider/navercafe` | `provider/yeosucityhall` | `provider/ssangbonges` |
| **목록 수집 방식** | JSON API (`GET`) | HTML 파싱 (`GET`) | HTML 파싱 (`POST` Form) |
| **최대 탐색 페이지** | 10페이지 (페이지당 50건) | 3페이지 | 3페이지 |
| **본문 병렬 Worker** | 최대 3개 | 최대 2개 | 최대 2개 |
| **커서 관리 단위** | 사이트 전역 단일 커서 (`EmptyBoardID`) | 게시판별 개별 커서 (`boardID`) | 게시판별 개별 커서 (`boardID`) |
| **특수 처리** | 3단계 본문 폴백, 색인 지연 필터(`crawling_delay_minutes`), 답글 스킵 | 4종 게시판 타입, `inspectPageStatus` 상태 판별, `새로운글` 배지 제거 | 조회 `POST` 재시도 허용(`WithRetryableRequest`), 비공개 `학교앨범(156453)` 썸네일 우회, 고정 공지(`td.mPre`) 스킵 |

## 2. 공통 크롤링 유틸리티 (`internal/service/crawl/provider`)

모든 Provider는 `*provider.Base`를 임베딩하여 아래 공통 기능을 일관되게 재사용합니다.

- **작성일 정규화 (`ParseCreatedAt`, [date_parser.go](../internal/service/crawl/provider/date_parser.go))**:
  - 시각 포맷(`HH:MM:SS`, `HH:MM`): 오늘 날짜와 합성하되, 자정 직후 전날 글(`23:50` 등)을 수집해 합성 결과가 현재 시각보다 미래가 되면 자동으로 24시간을 차감해 교정합니다.
  - 날짜 포맷(`yyyy-MM-dd`, `yyyy.MM.dd.`): 크롤링 시점에 따라 정렬 순서가 역전되는 현상을 막기 위해 시각을 결정론적으로 `00:00:00`에 고정합니다.
- **이미지 URL 보안 정제 (`SanitizeImageURL`, [sanitizer.go](../internal/service/crawl/provider/sanitizer.go))**:
  - 상대 경로(`/path/img.jpg`) 및 프로토콜 상대 경로(`//cdn...`)를 기준 URL 대비 절대 URL로 정규화하고, 최종 스킴이 `http`/`https`인 경우만 허용합니다(`javascript:`, `data:image/`, `vbscript:`, `file:` 등 XSS 벡터 및 대용량 Base64 이미지 차단).
  - 일부 RSS 리더 앱(예: Plenary)의 인라인 스타일 파싱 무한로딩을 방지하기 위해 `style` 속성 없이 `<img src="..." alt="...">` 형태로만 본문에 추가합니다.
- **병렬 본문 수집 및 단락 (`CrawlArticleContentsConcurrently`, [base.go](../internal/service/crawl/provider/base.go))**:
  - `errgroup` Worker Pool로 동시성을 제한하며, 개별 게시글당 최대 3회 선형 백오프(`500ms`, `1000ms`) 재시도를 수행합니다.
  - 비공개·권한 부족 등 영구 접근 불가 상태(`provider.ErrContentUnavailable`)는 즉시 재시도를 단락(Short-circuit)합니다.
  - 본문 수집 중 타임아웃·종료 시그널이 발생해도, 1단계에서 확보한 목록(제목·링크)과 커서는 롤백하지 않고 보존하여 무한 재시도(Poison Pill)를 방지합니다.

## 3. Provider별 상세 동작

### 3.1 `NaverCafe` ([internal/service/crawl/provider/navercafe](../internal/service/crawl/provider/navercafe))
1. **목록 수집 (JSON API)**
   - `GET https://apis.naver.com/cafe-web/cafe2/ArticleListV2.json?search.clubid={clubID}&search.queryType=lastArticle&search.page={page}&search.perPage=50`
   - 답글(`replyArticle: true`)은 건너뛰며, 상세 페이지 링크는 `{url}/ArticleRead.nhn?articleid={articleID}&clubid={clubID}`로 조립합니다.
   - 카페 전체글을 한 번에 순회하므로 설정에 없는 게시판의 글이라도 전역 커서(`newCursor`, DB 저장 시 `b_id=''`)는 전진시키고, 설정에 등록된 게시판(`HasBoard`)의 글만 최종 수집 목록에 포함합니다.
   - 페이지 조회 실패 시 데이터 누락·중복 탐색 꼬임을 막기 위해 전체 사이클을 롤백합니다.
2. **중복 판별 및 색인 반영 지연 필터 (`crawling_delay_minutes`)**
   - 먼저 정수 ID(`parsedArticleID <= parsedLastCursor`)로 중복 여부를 판별합니다.
   - 작성 시각이 `00:00:00`이 아닌 당일 글 중 `현재 시각 - crawling_delay_minutes`(기본 40분) 이후에 등록된 글은 아직 검색 색인에 반영되지 않았을 수 있어 수집과 `newCursor` 갱신을 모두 다음 사이클로 보류합니다.
   - 추가로 날짜 단위(`YYYY-MM-DD`) 비교를 2차 안전망으로 적용해 이미 수집한 과거 날짜 구간 진입 시 즉시 탐색을 종료합니다.
3. **3단계 본문 수집 폴백 전략**
   - **1순위 — 공식 JSON API (`crawlContentViaAPI`)**: `GET https://article.cafe.naver.com/gw/v4/cafes/{clubID}/articles/{articleID}` 호출. `contentHtml`에서 텍스트·이미지를 추출하고, 목록에서 시각이 누락된 과거 글(`00:00:00`)의 `writeDate`(Unix 밀리초)를 보정합니다.
   - **2순위 — 상세 게시글 HTML (`crawlContentViaPage`)**: 1순위 실패 또는 빈 본문 시 상세 페이지의 `#tbody` 영역을 직접 파싱합니다(`#tbody` 미존재 시 로그인 필요 페이지로 간주해 `ErrContentUnavailable`).
   - **3순위 — 네이버 검색 결과 (`crawlContentViaSearch`)**: 비공개·접근 제한 등으로 직접 조회가 불가할 때 통합 검색 결과의 요약문(`a.total_dsc`)과 대표 썸네일(`a.thumb_single`)로 보완합니다.
   - 모든 단계가 `401/403`(`Unauthorized`/`Forbidden`)이거나 시스템 오류 없이 빈 본문이면 `provider.ErrContentUnavailable`을 반환해 불필요한 재시도를 중단합니다. 단, 앞선 단계에서 일시적 오류(재시도 대상)가 이미 기록된 경우에는 뒤 단계의 `ErrContentUnavailable`로 덮어쓰지 않고 일시적 오류를 보존합니다.

### 3.2 `YeosuCityHall` ([internal/service/crawl/provider/yeosucityhall](../internal/service/crawl/provider/yeosucityhall))
1. **목록 수집 (`GET`)**
   - `{url}/www/govt/news/{board_id}?page={page}`로 HTML을 조회합니다.
   - 4가지 게시판 유형(`L_1`, `L_2`, `P`, `C`)에 맞는 CSS 셀렉터를 적용하며, 리스트형에서는 상단 고정 공지(`tr.notice`)를 제외하고 제목의 `새로운글`/`새글` 배지 DOM과 접두어를 제거합니다.
   - `L_2` 유형은 `td.list_cate`의 분류를 읽어 제목 앞에 `[ 분류 ] ` 접두어를 자동으로 붙입니다. `C`(카드뉴스) 유형은 공유 버튼(`li.share_btn > a`)의 `data-url`에서 상세 링크를 추출합니다.
   - 상세 페이지 본문은 `div.contbox > div.viewbox` 컨테이너에서 텍스트와 이미지를 추출합니다.
2. **페이지 상태 정밀 판별 (`inspectPageStatus`)**
   - 게시글 행이 0건(또는 안내 행 1건)일 때 단순히 실패로 간주하지 않고, 공지글만 존재하는 경우(`tr.notice`)·`td.data_none` 안내 행·부모 컨테이너(`articleGroupSelector`) 존재 여부를 교차 검증하여 **빈 게시판 / 마지막 페이지 도달(`page > 1`) / 웹사이트 DOM 구조 변경(`pageStatusCSSError`) / 미지원 타입(`pageStatusTypeError`)**을 정확히 구분합니다.
   - DOM 구조 변경이 감지되면 즉시 관리자 알림(`ReportError`)을 전송합니다.
3. **중복 판별, 격리 및 롤백 정책**
   - 정수 ID(`int64`) 대소 비교를 우선하고, 변환 불가 시 문자열 길이 우선 사전순 비교로 폴백하며, 등록일(날짜 단위 `YYYY-MM-DD`)을 2차 안전망으로 사용합니다.
   - `articles-first` 정책(항상 슬라이스 추가 후 커서 갱신)과 개별 행 파싱 실패 스킵(Poison Pill 방지)을 적용합니다.
   - 특정 게시판의 페이지 수집이 실패하면 해당 게시판만 롤백하고, 나머지 정상 게시판은 격리 처리하여 계속 수집합니다.

### 3.3 `SsangbongElementarySchool` ([internal/service/crawl/provider/ssangbonges](../internal/service/crawl/provider/ssangbonges))
1. **POST 폼 방식 요청 (`fetchHTMLViaPostForm`)**
   - 대상 사이트 보안 정책상 GET 쿼리 요청을 허용하지 않으므로, 내부 URL(`.../selectNttList.do?mi={id}&bbsId={id}&currPage={page}`)을 `?` 기준으로 분리해 `application/x-www-form-urlencoded` 본문으로 `POST` 전송합니다.
   - 상세 페이지(`.../selectNttInfo.do?mi={id}&bbsId={id}&nttSn={articleID}`) 역시 동일한 방식으로 요청합니다.
   - 서버 상태를 변경하지 않는 단순 조회 목적의 `POST` 요청이므로 `fetcher.WithRetryableRequest(ctx)`를 적용해, 일시적 TLS·네트워크 장애 시 `RetryFetcher`의 지수 백오프 재시도가 정상 동작하도록 구성합니다.
2. **게시판 유형 및 예외 처리**
   - `L_1`(목록형): 상단 고정 공지 행(`td.mPre`)을 스킵하여 커서 조기 종료 오작동을 방지하고, 스크린 리더용 `작성자`/`등록일` 접두어와 후행 점(`.`)을 정규화합니다.
   - `P_1`(포토 갤러리형): `a.selectNttInfo`의 `title`·`data-param` 속성에서 제목과 ID를 추출합니다. 목록에 없는 작성자는 상세 페이지 메타 영역(`div.bbs_ViewA > ul.bbsV_data > li`)에서 보완하며, 접근 불가 시 `쌍봉초등학교`로 대체합니다.
   - **비공개 `학교앨범(156453)` 우회**: 상세 조회가 차단되어 있으므로 목록의 `div.img > span` 인라인 `background-image:url(...)` 썸네일을 `<img>` 본문으로 선행 채우고 작성자를 `쌍봉초등학교`로 고정해 불필요한 상세 요청을 자동 스킵합니다.
   - 상세 페이지 본문은 `div.bbs_ViewA > div.bbsV_cont`의 직계 자식 텍스트와 `<img>` 태그에서 추출합니다.

## 4. 신규 Provider 추가 개발 가이드

새로운 사이트 크롤러를 추가하려면 아래 절차를 따릅니다.

1. **사이트 상수 및 설정 검증 추가** ([internal/config/config_types.go](../internal/config/config_types.go))
   - `ProviderSite` 상수에 새 사이트 키를 추가합니다.
   - `ProviderConfig.validate()`의 `switch` 분기에 해당 사이트의 검증 로직(및 필요한 `data` 필드 검사)을 추가합니다.
2. **Provider 패키지 생성** (`internal/service/crawl/provider/<site>/`)
   - `*provider.Base`를 임베딩하는 `crawler` 구조체를 작성하고, `provider.NewBase(params, maxPageCount)`로 초기화합니다.
   - `init()`에서 `provider.MustRegister(config.ProviderSite..., &provider.CrawlerConfig{NewCrawler: newCrawler})`로 팩토리를 등록합니다.
   - 전용 `data` 설정이 필요하면 `provider.Defaulter`/`provider.Validator`를 구현해 `provider.ParseSettings[T]`로 파싱합니다.
   - `c.SetCrawlArticles(c.crawlArticles)`를 바인딩합니다. 반환 게시글 슬라이스는 **오래된 글 → 최신 글 순서**로 정렬하여 DB 삽입 순서 일관성을 유지합니다.
   - 본문 순수 텍스트에는 `html.EscapeString`을 적용해 잠재적 XSS·태그 오파싱을 방지하고, `<img>` 태그 생성 시에는 반드시 `provider.SanitizeImageURL`로 URL을 검증·정규화하고 `html.EscapeString`으로 이스케이프하며, RSS 리더 앱 호환성을 위해 `style` 속성 없이 `<img src="..." alt="...">` 형태로 생성합니다.
3. **크롤링 서비스에 자동 등록 연결** ([internal/service/crawl/service.go](../internal/service/crawl/service.go))
   - 상단 import에 `_ "github.com/darkkaiser/rss-feed-server/internal/service/crawl/provider/<site>"` blank import를 추가해 `init()` 등록이 실행되도록 합니다.
4. **대시보드 UI 라벨·테마 매핑 추가 (선택)** ([internal/service/api/views/funcs.go](../internal/service/api/views/funcs.go))
   - `siteLabel()`과 `siteTheme()`의 `switch` 분기에 새 `ProviderSite`의 한글 표시 이름과 카드 테마 키를 추가합니다(미등록 시 원문 사이트 키와 기본 `default` 테마로 폴백).
5. **단위 테스트 작성 및 검증**
   - `fetcher/mocks` 또는 `httptest.Server`를 활용해 목록 파싱, 본문 추출, 커서 조기 종료, DOM 변경 감지, `ErrContentUnavailable` 단락 케이스를 테스트하고 `go test ./cmd/... ./internal/...`로 검증합니다.
