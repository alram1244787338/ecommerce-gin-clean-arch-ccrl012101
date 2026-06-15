package usecase

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/api/handler/request"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/domain"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/repository/interfaces"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/service/otp"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/service/token"
	service "github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/usecase/interfaces"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/utils"
)

const (
	countryCode       = "+91"
	otpExpireDuration = time.Minute * 2
)

type authUseCase struct {
	authRepo interfaces.AuthRepository

	userRepo     interfaces.UserRepository
	adminRepo    interfaces.AdminRepository
	tokenService token.TokenService
	optAuth      otp.OtpAuth
}

func NewAuthUseCase(authRepo interfaces.AuthRepository, tokenService token.TokenService,
	userRepo interfaces.UserRepository, adminRepo interfaces.AdminRepository,
	optAuth otp.OtpAuth) service.AuthUseCase {
	return &authUseCase{
		userRepo:     userRepo,
		adminRepo:    adminRepo,
		tokenService: tokenService,
		authRepo:     authRepo,
		optAuth:      optAuth,
	}
}

const (
	AccessTokenDuration  = time.Minute * 20
	RefreshTokenDuration = time.Hour * 24 * 7
)

func (c *authUseCase) findUserByLogin(ctx context.Context, loginDetails request.Login) (domain.User, error) {
	switch {
	case loginDetails.Email != "":
		return c.userRepo.FindUserByEmail(ctx, loginDetails.Email)
	case loginDetails.UserName != "":
		return c.userRepo.FindUserByUserName(ctx, loginDetails.UserName)
	case loginDetails.Phone != "":
		return c.userRepo.FindUserByPhoneNumber(ctx, loginDetails.Phone)
	default:
		return domain.User{}, ErrEmptyLoginCredentials
	}
}

func (c *authUseCase) findUserByOtpLogin(ctx context.Context, loginDetails request.OTPLogin) (domain.User, error) {
	switch {
	case loginDetails.Email != "":
		return c.userRepo.FindUserByEmail(ctx, loginDetails.Email)
	case loginDetails.UserName != "":
		return c.userRepo.FindUserByUserName(ctx, loginDetails.UserName)
	case loginDetails.Phone != "":
		return c.userRepo.FindUserByPhoneNumber(ctx, loginDetails.Phone)
	default:
		return domain.User{}, ErrEmptyLoginCredentials
	}
}

func (c *authUseCase) findAdminByLogin(ctx context.Context, loginDetails request.Login) (domain.Admin, error) {
	switch {
	case loginDetails.Email != "":
		return c.adminRepo.FindAdminByEmail(ctx, loginDetails.Email)
	case loginDetails.UserName != "":
		return c.adminRepo.FindAdminByUserName(ctx, loginDetails.UserName)
	default:
		return domain.Admin{}, ErrEmptyLoginCredentials
	}
}

func buildOtpSession(userID uint, phone string) domain.OtpSession {
	return domain.OtpSession{
		OtpID:    uuid.NewString(),
		UserID:   userID,
		Phone:    phone,
		ExpireAt: time.Now().Add(otpExpireDuration),
	}
}

func (c *authUseCase) loadOtpSession(ctx context.Context, otpID string) (domain.OtpSession, error) {
	otpSession, err := c.authRepo.FindOtpSession(ctx, otpID)
	if err != nil {
		return domain.OtpSession{}, utils.PrependMessageToError(err, "failed to find otp session from database")
	}

	if time.Since(otpSession.ExpireAt) > 0 {
		return domain.OtpSession{}, ErrOtpExpired
	}

	return otpSession, nil
}

func (c *authUseCase) verifyOtpSession(ctx context.Context, otpVerifyDetails request.OTPVerify) (domain.OtpSession, error) {
	otpSession, err := c.loadOtpSession(ctx, otpVerifyDetails.OtpID)
	if err != nil {
		return domain.OtpSession{}, err
	}

	valid, err := c.optAuth.VerifyOtp(countryCode+otpSession.Phone, otpVerifyDetails.Otp)
	if err != nil {
		return domain.OtpSession{}, utils.PrependMessageToError(err, "failed to verify otp")
	}
	if !valid {
		return domain.OtpSession{}, ErrInvalidOtp
	}

	return otpSession, nil
}

func (c *authUseCase) findRefreshSession(ctx context.Context, tokenID string) (domain.RefreshSession, error) {
	refreshSession, err := c.authRepo.FindRefreshSessionByTokenID(ctx, tokenID)
	if err != nil {
		return refreshSession, err
	}

	if refreshSession.TokenID == "" {
		return refreshSession, ErrRefreshSessionNotExist
	}

	if time.Since(refreshSession.ExpireAt) > 0 {
		return domain.RefreshSession{}, ErrRefreshSessionExpired
	}

	if refreshSession.IsBlocked {
		return domain.RefreshSession{}, ErrRefreshSessionBlocked
	}

	return refreshSession, nil
}

func (c *authUseCase) sendOtpAndStoreSession(ctx context.Context, otpSession domain.OtpSession) error {
	errChan := make(chan error, 2)
	wait := sync.WaitGroup{}
	wait.Add(2)

	go func() {
		defer wait.Done()
		_, err := c.optAuth.SentOtp(countryCode + otpSession.Phone)
		if err != nil {
			errChan <- utils.PrependMessageToError(err, "failed to send otp")
		}
	}()

	go func() {
		defer wait.Done()
		err := c.authRepo.SaveOtpSession(ctx, otpSession)
		if err != nil {
			errChan <- utils.PrependMessageToError(err, "failed to save otp session")
		}
	}()

	wait.Wait()
	close(errChan)

	for err := range errChan {
		if err != nil {
			return err
		}
	}

	return nil
}

func (c *authUseCase) hashUserPassword(signUpDetails domain.User) (domain.User, error) {
	hashPass, err := utils.GenerateHashFromPassword(signUpDetails.Password)
	if err != nil {
		return domain.User{}, utils.PrependMessageToError(err, "failed to hash the password")
	}

	signUpDetails.Password = string(hashPass)
	return signUpDetails, nil
}

func (c *authUseCase) findExistingUserForSignup(ctx context.Context, signUpDetails domain.User) (domain.User, error) {
	existUser, err := c.userRepo.FindUserByUserNameEmailOrPhoneNotID(ctx, signUpDetails)
	if err != nil {
		return domain.User{}, utils.PrependMessageToError(err, "failed to check user details already exist")
	}

	if existUser.ID != 0 && existUser.Verified {
		err = utils.CompareUserExistingDetails(existUser, signUpDetails)
		err = utils.AppendMessageToError(ErrUserAlreadyExit, err.Error())
		return domain.User{}, err
	}

	return existUser, nil
}

func (c *authUseCase) UserLogin(ctx context.Context, loginDetails request.Login) (uint, error) {
	user, err := c.findUserByLogin(ctx, loginDetails)
	if err != nil {
		if err == ErrEmptyLoginCredentials {
			return 0, err
		}
		return 0, utils.PrependMessageToError(err, "failed to find user from database")
	}

	if user.ID == 0 {
		return 0, ErrUserNotExist
	}

	if !user.Verified {
		return 0, ErrUserNotVerified
	}

	if user.BlockStatus {
		return 0, ErrUserBlocked
	}

	if err := utils.ComparePasswordWithHashedPassword(loginDetails.Password, user.Password); err != nil {
		return 0, ErrWrongPassword
	}

	return user.ID, nil
}

func (c *authUseCase) UserLoginOtpSend(ctx context.Context, loginDetails request.OTPLogin) (string, error) {
	user, err := c.findUserByOtpLogin(ctx, loginDetails)
	if err != nil {
		if err == ErrEmptyLoginCredentials {
			return "", err
		}
		return "", utils.PrependMessageToError(err, "failed to find user from database")
	}

	if user.ID == 0 {
		return "", ErrUserNotExist
	}

	if user.BlockStatus {
		return "", ErrUserBlocked
	}

	otpSession := buildOtpSession(user.ID, user.Phone)
	if err := c.sendOtpAndStoreSession(ctx, otpSession); err != nil {
		return "", err
	}

	return otpSession.OtpID, nil
}

func (c *authUseCase) LoginOtpVerify(ctx context.Context, otpVerifyDetails request.OTPVerify) (uint, error) {
	otpSession, err := c.verifyOtpSession(ctx, otpVerifyDetails)
	if err != nil {
		return 0, err
	}

	return otpSession.UserID, nil
}

func (c *authUseCase) AdminLogin(ctx context.Context, loginDetails request.Login) (uint, error) {
	admin, err := c.findAdminByLogin(ctx, loginDetails)
	if err != nil {
		if err == ErrEmptyLoginCredentials {
			return 0, err
		}
		return 0, utils.PrependMessageToError(err, "failed to find admin")
	}

	if admin.ID == 0 {
		return 0, ErrUserNotExist
	}

	if err := utils.ComparePasswordWithHashedPassword(loginDetails.Password, admin.Password); err != nil {
		return 0, ErrWrongPassword
	}

	return admin.ID, nil
}

func (c *authUseCase) GenerateAccessToken(ctx context.Context, tokenParams service.GenerateTokenParams) (string, error) {
	tokenReq := token.GenerateTokenRequest{
		UserID:   tokenParams.UserID,
		UsedFor:  tokenParams.UserType,
		ExpireAt: time.Now().Add(AccessTokenDuration),
	}

	tokenRes, err := c.tokenService.GenerateToken(tokenReq)

	return tokenRes.TokenString, err
}

func (c *authUseCase) GenerateRefreshToken(ctx context.Context, tokenParams service.GenerateTokenParams) (string, error) {
	expireAt := time.Now().Add(RefreshTokenDuration)
	tokenReq := token.GenerateTokenRequest{
		UserID:   tokenParams.UserID,
		UsedFor:  tokenParams.UserType,
		ExpireAt: expireAt,
	}
	tokenRes, err := c.tokenService.GenerateToken(tokenReq)
	if err != nil {
		return "", err
	}

	err = c.authRepo.SaveRefreshSession(ctx, domain.RefreshSession{
		UserID:       tokenParams.UserID,
		TokenID:      tokenRes.TokenID,
		RefreshToken: tokenRes.TokenString,
		ExpireAt:     expireAt,
	})
	if err != nil {
		return "", err
	}
	log.Printf("successfully refresh token created and refresh session stored in database")
	return tokenRes.TokenString, nil
}

func (c *authUseCase) VerifyAndGetRefreshTokenSession(ctx context.Context, refreshToken string, usedFor token.UserType) (domain.RefreshSession, error) {
	verifyReq := token.VerifyTokenRequest{
		TokenString: refreshToken,
		UsedFor:     usedFor,
	}
	verifyRes, err := c.tokenService.VerifyToken(verifyReq)
	if err != nil {
		return domain.RefreshSession{}, utils.PrependMessageToError(ErrInvalidRefreshToken, err.Error())
	}

	return c.findRefreshSession(ctx, verifyRes.TokenID)
}

func (c *authUseCase) UserSignUp(ctx context.Context, signUpDetails domain.User) (string, error) {
	existUser, err := c.findExistingUserForSignup(ctx, signUpDetails)
	if err != nil {
		return "", err
	}

	userID := existUser.ID
	if userID == 0 {
		signUpDetails, err = c.hashUserPassword(signUpDetails)
		if err != nil {
			return "", err
		}

		userID, err = c.userRepo.SaveUser(ctx, signUpDetails)
		if err != nil {
			return "", utils.PrependMessageToError(err, "failed to save user details")
		}
	}

	otpSession := buildOtpSession(userID, signUpDetails.Phone)
	if err := c.sendOtpAndStoreSession(ctx, otpSession); err != nil {
		return "", err
	}

	return otpSession.OtpID, nil
}

func (c *authUseCase) SingUpOtpVerify(ctx context.Context,
	otpVerifyDetails request.OTPVerify) (userID uint, err error) {
	otpSession, err := c.verifyOtpSession(ctx, otpVerifyDetails)
	if err != nil {
		return 0, err
	}

	err = c.userRepo.UpdateVerified(ctx, otpSession.UserID)
	if err != nil {
		return 0, utils.PrependMessageToError(err, "failed to update user verified on database")
	}

	return otpSession.UserID, nil
}

func (c *authUseCase) GoogleLogin(ctx context.Context, user domain.User) (userID uint, err error) {
	existUser, err := c.userRepo.FindUserByEmail(ctx, user.Email)
	if err != nil {
		return userID, fmt.Errorf("failed to get user details with given email \nerror:%v", err.Error())
	}

	if existUser.ID != 0 {
		return existUser.ID, nil
	}

	user.UserName = utils.GenerateRandomUserName(user.FirstName)

	userID, err = c.userRepo.SaveUser(ctx, user)
	if err != nil {
		return userID, fmt.Errorf("failed to save user details \nerror:%v", err.Error())
	}

	return userID, nil
}
