package dto

import "time"

type UpdateProfileRequest struct {
	FirstName   *string    `json:"first_name" binding:"omitempty,max=50"`
	LastName    *string    `json:"last_name" binding:"omitempty,max=50"`
	Phone       *string    `json:"phone" binding:"omitempty,max=20"`
	Country     *string    `json:"country" binding:"omitempty,max=100"`
	DateOfBirth *time.Time `json:"date_of_birth" binding:"omitempty"`
	AvatarURL   *string    `json:"avatar_url" binding:"omitempty,url,max=500"`
}
