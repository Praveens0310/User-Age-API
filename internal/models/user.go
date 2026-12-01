package models

type CreateUserRequest struct {
	Name string `json:"name" validate:"required,max=100"`
	Dob  string `json:"dob" validate:"required,datetime=2006-01-02"`
}

type UpdateUserRequest struct {
	Name string `json:"name" validate:"required,max=100"`
	Dob  string `json:"dob" validate:"required,datetime=2006-01-02"`
}

type UserResponse struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	Dob  string `json:"dob"`
	Age  *int   `json:"age,omitempty"`
}

// ErrorResponse is the only error shape the API ever returns to clients.
// It carries a generic message plus the request ID so an incident can be
// traced in server logs; internal details are never included (OWASP A05,
// CWE-209: Information Exposure Through an Error Message).
type ErrorResponse struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id,omitempty"`
}
