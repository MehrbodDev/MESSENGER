package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/MehrbodDev/MESSENGER/backend/internal/repository/postgres"
	"github.com/MehrbodDev/MESSENGER/backend/internal/security/password"
	"github.com/google/uuid"
)

type mockUserRepository struct {
	user         *postgres.User
	passwordHash string
	err          error
	called       bool
}

func (m *mockUserRepository) Create(
	ctx context.Context,
	username string,
	displayName string,
	passwordHash string,
) (*postgres.User, error) {
	m.called = true
	m.passwordHash = passwordHash

	if m.err != nil {
		return nil, m.err
	}

	return m.user, nil
}

func (m *mockUserRepository) GetByUsername(
	ctx context.Context,
	username string,
) (*postgres.User, error) {
	if m.err != nil {
		return nil, m.err
	}

	return m.user, nil
}

func (m *mockUserRepository) GetPasswordHash(
	ctx context.Context,
	userID uuid.UUID,
) (string, error) {
	if m.err != nil {
		return "", m.err
	}

	return m.passwordHash, nil
}

func TestRegisterSuccess(t *testing.T) {
	mock := &mockUserRepository{
		user: &postgres.User{
			ID:          uuid.New(),
			Username:    "test_user",
			DisplayName: "Test User",
			Status:      "active",
		},
	}

	service := NewService(mock)

	user, err := service.Register(context.Background(), RegisterInput{
		Username:    " test_user ",
		DisplayName: " Test User ",
		Password:    "Correct-Horse-Battery-42!",
	})

	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if user == nil || user.ID == uuid.Nil {
		t.Fatal("Register() returned an invalid user")
	}

	if !mock.called {
		t.Fatal("repository was not called")
	}

	if mock.passwordHash == "" {
		t.Fatal("password hash is empty")
	}

	if mock.passwordHash == "Correct-Horse-Battery-42!" {
		t.Fatal("raw password was passed to repository")
	}

	ok, err := password.Verify(
		"Correct-Horse-Battery-42!",
		mock.passwordHash,
	)
	if err != nil || !ok {
		t.Fatal("stored hash does not verify the original password")
	}
}

func TestRegisterInvalidInput(t *testing.T) {
	tests := []RegisterInput{
		{Username: "ab", DisplayName: "Test", Password: "Password-123!"},
		{Username: "valid_user", DisplayName: "", Password: "Password-123!"},
		{Username: "valid_user", DisplayName: "Test", Password: ""},
		{Username: "valid_user", DisplayName: "Test", Password: string(make([]byte, 1025))},
	}

	for _, input := range tests {
		mock := &mockUserRepository{}
		service := NewService(mock)

		_, err := service.Register(context.Background(), input)

		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("expected ErrInvalidInput, got %v", err)
		}

		if mock.called {
			t.Error("repository called with invalid input")
		}
	}
}

func TestRegisterUsernameTaken(t *testing.T) {
	mock := &mockUserRepository{
		err: postgres.ErrUsernameTaken,
	}

	service := NewService(mock)

	_, err := service.Register(context.Background(), RegisterInput{
		Username:    "existing_user",
		DisplayName: "Existing User",
		Password:    "Password-123!",
	})

	if !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestRegisterRepositoryError(t *testing.T) {
	repositoryError := errors.New("database unavailable")

	mock := &mockUserRepository{
		err: repositoryError,
	}

	service := NewService(mock)

	_, err := service.Register(context.Background(), RegisterInput{
		Username:    "valid_user",
		DisplayName: "Valid User",
		Password:    "Password-123!",
	})

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestRegisterRepositoryInvalidInput(t *testing.T) {
	mock := &mockUserRepository{
		err: postgres.ErrInvalidUserInput,
	}

	service := NewService(mock)

	_, err := service.Register(context.Background(), RegisterInput{
		Username:    "valid_user",
		DisplayName: "Valid User",
		Password:    "Password-123!",
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestLoginSuccess(t *testing.T) {
	hash, err := password.Hash("Correct-Horse-Battery-42!")
	if err != nil {
		t.Fatal(err)
	}

	mock := &mockUserRepository{
		user: &postgres.User{
			ID:       uuid.New(),
			Username: "test_user",
			Status:   "active",
		},
		passwordHash: hash,
	}

	service := NewService(mock)

	user, err := service.Login(context.Background(), LoginInput{
		Username: "test_user",
		Password: "Correct-Horse-Battery-42!",
	})

	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	if user == nil || user.ID != mock.user.ID {
		t.Fatal("Login() returned the wrong user")
	}
}

func TestLoginWrongPassword(t *testing.T) {
	hash, err := password.Hash("Correct-Horse-Battery-42!")
	if err != nil {
		t.Fatal(err)
	}

	mock := &mockUserRepository{
		user: &postgres.User{
			ID:       uuid.New(),
			Username: "test_user",
			Status:   "active",
		},
		passwordHash: hash,
	}

	service := NewService(mock)

	_, err = service.Login(context.Background(), LoginInput{
		Username: "test_user",
		Password: "Wrong-Password-123!",
	})

	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("expected ErrInvalidLogin, got %v", err)
	}
}

func TestLoginInactiveUser(t *testing.T) {
	mock := &mockUserRepository{
		user: &postgres.User{
			ID:       uuid.New(),
			Username: "disabled_user",
			Status:   "disabled",
		},
	}

	service := NewService(mock)

	_, err := service.Login(context.Background(), LoginInput{
		Username: "disabled_user",
		Password: "Password-123!",
	})

	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("expected ErrInvalidLogin, got %v", err)
	}
}

func TestLoginUserNotFound(t *testing.T) {
	mock := &mockUserRepository{
		err: postgres.ErrUserNotFound,
	}

	service := NewService(mock)

	_, err := service.Login(context.Background(), LoginInput{
		Username: "missing_user",
		Password: "Password-123!",
	})

	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("expected ErrInvalidLogin, got %v", err)
	}
}

func TestLoginRepositoryError(t *testing.T) {
	repositoryError := errors.New("database unavailable")

	mock := &mockUserRepository{
		err: repositoryError,
	}

	service := NewService(mock)

	_, err := service.Login(context.Background(), LoginInput{
		Username: "test_user",
		Password: "Password-123!",
	})

	if !errors.Is(err, repositoryError) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestLoginNilUser(t *testing.T) {
	mock := &mockUserRepository{
		user: nil,
	}

	service := NewService(mock)

	_, err := service.Login(context.Background(), LoginInput{
		Username: "test_user",
		Password: "Password-123!",
	})

	if !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("expected ErrInvalidLogin, got %v", err)
	}
}

func TestServiceWithoutRepository(t *testing.T) {
	service := NewService(nil)

	_, registerErr := service.Register(context.Background(), RegisterInput{
		Username:    "valid_user",
		DisplayName: "Valid User",
		Password:    "Password-123!",
	})

	if !errors.Is(registerErr, ErrInvalidService) {
		t.Fatalf("Register(): expected ErrInvalidService, got %v", registerErr)
	}

	_, loginErr := service.Login(context.Background(), LoginInput{
		Username: "valid_user",
		Password: "Password-123!",
	})

	if !errors.Is(loginErr, ErrInvalidService) {
		t.Fatalf("Login(): expected ErrInvalidService, got %v", loginErr)
	}
}

func TestNilService(t *testing.T) {
	var service *Service

	_, registerErr := service.Register(context.Background(), RegisterInput{})
	if !errors.Is(registerErr, ErrInvalidService) {
		t.Fatalf("Register(): expected ErrInvalidService, got %v", registerErr)
	}

	_, loginErr := service.Login(context.Background(), LoginInput{})
	if !errors.Is(loginErr, ErrInvalidService) {
		t.Fatalf("Login(): expected ErrInvalidService, got %v", loginErr)
	}
}
