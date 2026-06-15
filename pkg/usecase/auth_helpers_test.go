package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/api/handler/request"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/domain"
	"github.com/nikhilnarayanan623/ecommerce-gin-clean-arch/pkg/mock/mockrepo"
	"github.com/stretchr/testify/assert"
)

func TestFindUserByLogin(t *testing.T) {
	tests := []struct {
		name       string
		login      request.Login
		buildStub  func(mockRepo *mockrepo.MockUserRepository)
		expected   domain.User
		expectedErr error
	}{
		{
			name:  "empty credentials",
			login: request.Login{},
			buildStub: func(mockRepo *mockrepo.MockUserRepository) {
			},
			expected:    domain.User{},
			expectedErr: ErrEmptyLoginCredentials,
		},
		{
			name:  "find by email",
			login: request.Login{Email: "user@example.com"},
			buildStub: func(mockRepo *mockrepo.MockUserRepository) {
				mockRepo.EXPECT().FindUserByEmail(gomock.Any(), "user@example.com").Return(domain.User{ID: 11, Email: "user@example.com"}, nil)
			},
			expected:    domain.User{ID: 11, Email: "user@example.com"},
			expectedErr: nil,
		},
		{
			name:  "find by phone",
			login: request.Login{Phone: "9999999999"},
			buildStub: func(mockRepo *mockrepo.MockUserRepository) {
				mockRepo.EXPECT().FindUserByPhoneNumber(gomock.Any(), "9999999999").Return(domain.User{ID: 22, Phone: "9999999999"}, nil)
			},
			expected:    domain.User{ID: 22, Phone: "9999999999"},
			expectedErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctl := gomock.NewController(t)
			defer ctl.Finish()

			userRepo := mockrepo.NewMockUserRepository(ctl)
			tt.buildStub(userRepo)

			usecase := &authUseCase{userRepo: userRepo}
			user, err := usecase.findUserByLogin(context.Background(), tt.login)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.expected, user)
		})
	}
}

func TestBuildOtpSession(t *testing.T) {
	before := time.Now()
	session := buildOtpSession(7, "8888888888")
	after := time.Now()

	assert.NotEmpty(t, session.OtpID)
	assert.Equal(t, uint(7), session.UserID)
	assert.Equal(t, "8888888888", session.Phone)
	assert.True(t, session.ExpireAt.After(before.Add(otpExpireDuration-time.Second)))
	assert.True(t, session.ExpireAt.Before(after.Add(otpExpireDuration+time.Second)))
}
