package model

type HashPasswordRequest struct {
	Password string `json:"password" validate:"required,min=8,max=256"`
}

type HashPasswordResponse struct {
	Hash string `json:"hash"`
}
