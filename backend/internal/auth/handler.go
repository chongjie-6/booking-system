package auth

import (
	"booking-system/internal/user"
	"booking-system/pkg/auth"
	"booking-system/pkg/middleware"
	"booking-system/pkg/response"
	"errors"
	"log"
	"net/http"
	"time"
)

// cookie returns the named cookie's value, or "" if the request doesn't have it.
func cookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

// setCookie sets a secure, HTTP-only, SameSite=Lax cookie. A negative maxAge deletes it. Takes the writer and cookie fields; returns nothing.
func setCookie(w http.ResponseWriter, name, value, path string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: int(maxAge.Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// clientFrom reads the client's IP, user agent and device_id cookie ("" if missing) for the service layer.
func clientFrom(r *http.Request) clientInfo {
	return clientInfo{ip: middleware.ClientIP(r), userAgent: r.UserAgent(), deviceID: cookie(r, "device_id")}
}

// setAuthCookies sets the access_token, refresh_token and device_id cookies. Takes the writer and tokens; returns nothing.
// Call only after the refresh row is committed, so the client never holds a token the database doesn't know.
func setAuthCookies(w http.ResponseWriter, t authTokens) {
	setCookie(w, "access_token", t.access, "/", auth.AccessTTL)
	setCookie(w, "refresh_token", t.refresh, "/auth", auth.RefreshTTL)
	setCookie(w, "device_id", t.deviceID, "/auth", auth.DeviceTTL)
}

// clearAuthCookies expires the access_token and refresh_token cookies. Takes the writer; returns nothing.
func clearAuthCookies(w http.ResponseWriter) {
	setCookie(w, "access_token", "", "/", -1)
	setCookie(w, "refresh_token", "", "/auth", -1)
}

// Ping is a health check for the auth routes. Takes the request; responds 200 with {"message": "pong"}.
func Ping(w http.ResponseWriter, r *http.Request) {
	response.Ok(w, map[string]string{"message": "pong"}, nil)
}

// Register creates an account from a CreateUserRequest JSON body and emails a link to verify it. The user is signed in
// when they open the link (see VerifyEmail). Takes the request; responds 201 with the new user, or 400/409/500 on error.
func Register(w http.ResponseWriter, r *http.Request) {
	var req user.CreateUserRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	newUser, err := user.CreateUserService(r.Context(), req)
	if errors.Is(err, user.ErrEmailTaken) {
		response.Error(w, response.NewError(http.StatusConflict, "An account with this email already exists. Try signing in instead."))
		return
	}
	if err != nil {
		response.Error(w, response.ErrInternalServerError)
		return
	}
	// The account exists either way; if this fails, signing in sends another link.
	if err := SendVerificationEmailService(r.Context(), newUser.UserID, newUser.Email); err != nil {
		log.Printf("queue verification email: %v", err)
	}
	response.Created(w, newUser)
}

// RefreshToken swaps the refresh_token cookie for a new access + refresh pair.
// Takes the request; responds 200 with fresh auth cookies, or 401 if the token is unknown, expired or already used.
func RefreshToken(w http.ResponseWriter, r *http.Request) {
	refreshToken := cookie(r, "refresh_token")
	if refreshToken == "" {
		response.Error(w, response.ErrUnauthorized)
		return
	}

	tokens, err := RotateRefreshTokenService(r.Context(), refreshToken, clientFrom(r))
	if errors.Is(err, ErrRefreshExpired) {
		response.Error(w, response.ErrUnauthorized)
		return
	}
	if err != nil {
		log.Printf("refresh token: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}

	setAuthCookies(w, tokens)
	response.Ok(w, nil, nil)
}

// Logout revokes the refresh_token cookie and clears both auth cookies.
// Takes the request; responds 200 even with no cookie or an already-revoked token, or 500 if the revoke fails.
func Logout(w http.ResponseWriter, r *http.Request) {
	if refreshToken := cookie(r, "refresh_token"); refreshToken != "" {
		if err := RevokeRefreshTokenService(r.Context(), refreshToken); err != nil {
			log.Printf("logout: %v", err)
			response.Error(w, response.ErrInternalServerError)
			return
		}
	}
	clearAuthCookies(w)
	response.Ok(w, nil, nil)

}

// ChangePassword sets a new password, signs out every other session and re-signs this one.
// Takes the request (with "user" set by middleware.Auth); responds 200 with fresh cookies, or 400/403/500.
func ChangePassword(w http.ResponseWriter, r *http.Request) {
	u := middleware.User(r)

	var req ChangePasswordRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tokens, err := ChangePasswordService(r.Context(), u, req, clientFrom(r))
	if errors.Is(err, ErrWrongPassword) {
		response.Error(w, response.NewError(http.StatusForbidden, "Your current password is incorrect."))
		return
	}
	if err != nil {
		log.Printf("change password: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}

	setAuthCookies(w, tokens)
	response.Ok(w, nil, nil)
}

// ChangeEmail starts changing the signed-in user's email from a ChangeEmailRequest body, once their password checks out,
// by emailing a link to the new address; opening it makes the change. Takes the request (with "user" set by
// middleware.Auth); responds 200 with the user and their pendingEmail, or 400, 403 wrong password, 409 email taken, 500.
func ChangeEmail(w http.ResponseWriter, r *http.Request) {
	var req ChangeEmailRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	u, err := ChangeEmailService(r.Context(), middleware.User(r), req)
	if errors.Is(err, ErrWrongPassword) {
		response.Error(w, response.NewError(http.StatusForbidden, "Your current password is incorrect."))
		return
	}
	if errors.Is(err, user.ErrEmailTaken) {
		response.Error(w, response.NewError(http.StatusConflict, "Another account already uses this email."))
		return
	}
	if err != nil {
		log.Printf("change email: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}
	response.Ok(w, u, nil)
}

// DeleteAccount deletes the signed-in user's account from a DeleteAccountRequest body, once their password checks out,
// and clears this browser's auth cookies. Takes the request (with "user" set by middleware.Auth); responds 200, or 400,
// 403 wrong password, 409 upcoming bookings, 500.
func DeleteAccount(w http.ResponseWriter, r *http.Request) {
	var req DeleteAccountRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	err := DeleteAccountService(r.Context(), middleware.User(r), req.Password)
	if errors.Is(err, ErrWrongPassword) {
		response.Error(w, response.NewError(http.StatusForbidden, "Your password is incorrect."))
		return
	}
	if errors.Is(err, ErrUpcomingBookings) {
		response.Error(w, response.NewError(http.StatusConflict,
			"You have upcoming bookings. Cancel them, or wait until they've passed, before deleting your account."))
		return
	}
	if err != nil {
		log.Printf("delete account: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}
	clearAuthCookies(w)
	response.Ok(w, nil, nil)
}

// ForgotPassword emails a reset link if the ForgotPasswordRequest email has an account.
// Takes the request; responds 200 whether it does or not, so the response doesn't reveal which emails are registered, or 400/500.
func ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req ForgotPasswordRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if err := ForgotPasswordService(r.Context(), req.Email); err != nil {
		log.Printf("forgot password: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}
	response.Ok(w, nil, nil)
}

// ResetPassword sets a new password from a ResetPasswordRequest JSON body and signs out every session.
// Takes the request; responds 200 and clears this browser's auth cookies, 400 if the link is invalid, expired or used, or 500.
func ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req ResetPasswordRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	err := ResetPasswordService(r.Context(), req)
	if errors.Is(err, ErrResetTokenInvalid) {
		response.Error(w, response.NewError(http.StatusBadRequest, "This reset link is invalid or has expired. Please request a new one."))
		return
	}
	if err != nil {
		log.Printf("reset password: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}
	clearAuthCookies(w)
	response.Ok(w, nil, nil)
}

// Login signs the user in from a LoginRequest JSON body.
// Takes the request; responds 200 with auth cookies, 400 if the body is invalid, 401 for a wrong email or password, or 500 on error.
func Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}

	tokens, err := LoginUserService(r.Context(), req, clientFrom(r))
	if errors.Is(err, ErrInvalidCredentials) {
		response.Error(w, response.ErrUnauthorized)
		return
	}
	if errors.Is(err, ErrEmailNotVerified) {
		response.Error(w, response.NewError(http.StatusForbidden, "Verify your email to sign in. We've sent you a new link."))
		return
	}
	if err != nil {
		log.Printf("login: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}

	setAuthCookies(w, tokens)
	response.Ok(w, nil, nil)
}

// VerifyEmail verifies the email, or makes a pending change, and signs the user in from a VerifyEmailRequest body, sent
// by the page an emailed /#verify= link opens. Takes the request; responds 200 with auth cookies, 400 if the link is
// invalid, expired or used, 409 if another account took the pending address first, or 500.
func VerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req VerifyEmailRequest
	if err := response.Bind(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tokens, err := VerifyEmailService(r.Context(), req.Token, clientFrom(r))
	if errors.Is(err, ErrVerifyTokenInvalid) {
		response.Error(w, response.NewError(http.StatusBadRequest, "This link is invalid, used or expired. Sign in and we'll send you a new one."))
		return
	}
	if errors.Is(err, user.ErrEmailTaken) {
		response.Error(w, response.NewError(http.StatusConflict, "Another account started using this email after you asked to change to it, so your email hasn't changed."))
		return
	}
	if err != nil {
		log.Printf("verify email: %v", err)
		response.Error(w, response.ErrInternalServerError)
		return
	}
	setAuthCookies(w, tokens)
	response.Ok(w, nil, nil)
}
