package manager

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stashapp/stash/pkg/user"
)

func dbReady() error { return nil }

func TestUserServiceFailsClosedWhenUsersCannotBeLoaded(t *testing.T) {
	db := mocks.NewDatabase()
	// every attempt fails - errors are not cached, so each call retries
	db.User.On("All", mock.Anything).Return(nil, errors.New("database is locked"))

	s := NewUserService(db.Repository(), nil, dbReady)

	// authentication must stay required ...
	assert.True(t, s.HasUsers())

	// ... and nobody may be resolved, in particular not as the System user
	_, found := s.Principal("viewer")
	assert.False(t, found, "principal must not be resolved when users cannot be loaded")
	assert.False(t, s.ValidateUserCredentials("viewer", "secret"))
	_, found = s.UsernameForAPIKey("key")
	assert.False(t, found)

	_, err := s.List()
	assert.Error(t, err)

	db.AssertExpectations(t)
}

func TestUserServiceRetriesAfterLoadError(t *testing.T) {
	db := mocks.NewDatabase()
	// Principal loads twice (HasUsers and the lookup) - both fail
	db.User.On("All", mock.Anything).Return(nil, errors.New("database is locked")).Twice()
	db.User.On("All", mock.Anything).Return([]*models.User{
		{ID: 2, Username: "viewer", Role: user.RoleViewer},
	}, nil).Once()

	s := NewUserService(db.Repository(), nil, dbReady)

	_, found := s.Principal("viewer")
	assert.False(t, found)

	// the error is not cached
	p, found := s.Principal("viewer")
	assert.True(t, found)
	assert.Equal(t, user.RoleViewer, p.Role)

	db.AssertExpectations(t)
}

func TestUserServiceWithoutUsers(t *testing.T) {
	db := mocks.NewDatabase()
	db.User.On("All", mock.Anything).Return([]*models.User{}, nil).Once()

	s := NewUserService(db.Repository(), nil, dbReady)

	// authentication is not configured - everybody is the System user
	assert.False(t, s.HasUsers())
	p, found := s.Principal("anyone")
	assert.True(t, found)
	assert.Equal(t, user.System, p)
}

func TestUserServiceDatabaseNotReady(t *testing.T) {
	db := mocks.NewDatabase()
	s := NewUserService(db.Repository(), nil, func() error { return errors.New("migration required") })

	// the legacy credentials apply until the database is migrated
	assert.False(t, s.HasUsers())
	_, err := s.List()
	assert.NoError(t, err)
	db.AssertExpectations(t)
}
