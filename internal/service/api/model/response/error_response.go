package response

// ErrorResponse API 오류 응답
type ErrorResponse struct {
	// ResultCode HTTP 상태 코드 (예: 400, 404, 429, 500)
	ResultCode int `json:"result_code" example:"404"`

	// Message 에러 메시지
	Message string `json:"message" example:"요청하신 식별자(unknown-feed)에 해당하는 RSS 피드 제공자 정보를 찾을 수 없습니다. 올바른 주소인지 확인해 주시기 바랍니다."`
}
