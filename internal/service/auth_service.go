package service

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"wordflow/internal/apperr"
	"wordflow/internal/auth"
	"wordflow/internal/model"
	"wordflow/internal/repository"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{3,32}$`)

type AuthService struct {
	users *repository.UserRepository
	jwt   *auth.Manager
}

func NewAuthService(users *repository.UserRepository, jwt *auth.Manager) *AuthService {
	return &AuthService{users: users, jwt: jwt}
}

type AuthResult struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	User      any       `json:"user"`
}

// Register 校验入参、哈希密码并创建用户，成功后直接返回登录态。
func (s *AuthService) Register(username, password, email string) (*AuthResult, error) {
	username = strings.TrimSpace(username)
	if !usernamePattern.MatchString(username) {
		return nil, apperr.BadRequest("用户名需为 3-32 位字母、数字或下划线")
	}
	if l := utf8.RuneCountInString(password); l < 6 || l > 72 {
		return nil, apperr.BadRequest("密码长度需为 6-72 位")
	}
	email = strings.TrimSpace(email)
	if email != "" {
		if _, err := mail.ParseAddress(email); err != nil {
			return nil, apperr.BadRequest("邮箱格式不正确")
		}
	}

	if _, err := s.users.FindByUsername(username); err == nil {
		return nil, apperr.Conflict("用户名已被占用")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("密码哈希失败: %w", err)
	}
	user := &model.User{Username: username, PasswordHash: string(hash), Email: email}
	if err := s.users.Create(user); err != nil {
		// 并发注册同一用户名时，由唯一索引兜底。
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, apperr.Conflict("用户名已被占用")
		}
		return nil, fmt.Errorf("创建用户失败: %w", err)
	}
	return s.issueToken(user)
}

func (s *AuthService) Login(username, password string) (*AuthResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, apperr.BadRequest("用户名和密码不能为空")
	}
	user, err := s.users.FindByUsername(username)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return nil, apperr.Unauthorized("用户名或密码错误")
	}
	return s.issueToken(user)
}

func (s *AuthService) GetUser(id uint) (*model.User, error) {
	user, err := s.users.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperr.Unauthorized("用户不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}
	return user, nil
}

func (s *AuthService) issueToken(user *model.User) (*AuthResult, error) {
	token, expiresAt, err := s.jwt.Generate(user.ID)
	if err != nil {
		return nil, fmt.Errorf("签发 token 失败: %w", err)
	}
	return &AuthResult{Token: token, ExpiresAt: expiresAt, User: user}, nil
}
