package methods

import "encoding/json"

// ErrorResponse is an error reply from a ledger server.
type ErrorResponse struct {
	ID           int    `json:"id,omitempty"`
	Status       string `json:"status,omitempty"`
	Type         string `json:"type,omitempty"`
	Error        string `json:"error,omitempty"`
	ErrorCode    string `json:"error_code,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
	ApiVersion   int16  `json:"api_version,omitempty"`
}

// UnmarshalJSON accepts numeric and string error codes from the server.
func (r *ErrorResponse) UnmarshalJSON(data []byte) error {
	type fields ErrorResponse
	decoded := struct {
		*fields
		Code json.RawMessage `json:"error_code"`
	}{fields: (*fields)(r)}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if len(decoded.Code) == 0 {
		return nil
	}
	if decoded.Code[0] == '"' || string(decoded.Code) == "null" {
		return json.Unmarshal(decoded.Code, &r.ErrorCode)
	}
	var code json.Number
	if err := json.Unmarshal(decoded.Code, &code); err != nil {
		return err
	}
	r.ErrorCode = code.String()
	return nil
}
