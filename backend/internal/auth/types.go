package auth

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword" validate:"required"`
	NewPassword     string `json:"newPassword" validate:"required,min=8,max=72"`
}

type ChangeEmailRequest struct {
	CurrentPassword string `json:"currentPassword" validate:"required"`
	Email           string `json:"email" validate:"required,email"`
}

type DeleteAccountRequest struct {
	Password string `json:"password" validate:"required"`
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=8,max=72"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type ResetPasswordRequest struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"newPassword" validate:"required,min=8,max=72"`
}

type VerifyEmailRequest struct {
	Token string `json:"token" validate:"required"`
}

// clientInfo is what the handler reads off the request for the service: IP, user agent and device_id cookie ("" if missing).
type clientInfo struct {
	ip, userAgent, deviceID string
}

// verifiedUser is who a verification link signs in, with the email it verified and the one that replaced (the same if
// it wasn't a change).
type verifiedUser struct {
	userID, userRole, oldEmail, email string
}

// authTokens holds the values setAuthCookies writes to the client.
type authTokens struct {
	access, refresh, deviceID string
}
