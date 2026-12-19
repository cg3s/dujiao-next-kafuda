package application

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	admincontract "github.com/dujiao-next/internal/modules/identity/admin/contract"
	"github.com/dujiao-next/internal/modules/identity/memberview/domain"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
)

const Prefix = "mv1_"
const Lifetime = 10 * time.Minute

var ErrDenied = errors.New("storefront session denied")

type Repository interface {
	Create(*domain.Session) error
	Lookup(string) (*domain.Session, error)
	Revoke(uint, time.Time) error
}
type Service struct {
	Store  Repository
	Admins admincontract.Store
	Users  usercontract.Store
	Allow  func(adminID, userID uint) bool
	Audit  func(row *domain.Session, username, requestID string, start bool) error
	Now    func() time.Time
}
type View struct {
	Session         *domain.Session
	Username, Email string
}

func digest(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Check both principals and the live permission on every request, independently
// of the normal JWT cache. The member's login and last-login state are untouched.
func (s *Service) validate(row *domain.Session, start bool, now time.Time) (*View, error) {
	if row == nil || row.AdminID == 0 || row.UserID == 0 || row.RevokedAt != nil || !row.ExpiresAt.After(now) || row.AdminIssuedAt.IsZero() {
		return nil, ErrDenied
	}
	a, err := s.Admins.GetByID(row.AdminID)
	if err != nil || a == nil || a.DeletedAt != nil || a.TokenVersion != row.AdminVersion ||
		(a.TokenInvalidBefore != nil && row.AdminIssuedAt.Unix() < a.TokenInvalidBefore.Unix()) ||
		(!a.IsSuper && (s.Allow == nil || !s.Allow(a.ID, row.UserID))) {
		return nil, ErrDenied
	}
	u, err := s.Users.GetByID(row.UserID)
	if err != nil || u == nil || u.DeletedAt != nil || u.Status != constants.UserStatusActive ||
		(u.TokenInvalidBefore != nil && row.CreatedAt.Before(*u.TokenInvalidBefore)) ||
		(!start && u.TokenVersion != row.UserVersion) {
		return nil, ErrDenied
	}
	row.UserVersion = u.TokenVersion
	return &View{Session: row, Username: a.Username, Email: u.Email}, nil
}

func (s *Service) Start(adminID, userID uint, version uint64, issued, expires time.Time, requestID string) (string, *domain.Session, error) {
	now := s.Now().UTC()
	if limit := now.Add(Lifetime); expires.After(limit) {
		expires = limit
	}
	row := &domain.Session{AdminID: adminID, UserID: userID, AdminVersion: version, AdminIssuedAt: issued.UTC(), CreatedAt: now, ExpiresAt: expires.UTC()}
	view, err := s.validate(row, true, now)
	if err != nil {
		return "", nil, err
	}
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return "", nil, err
	}
	token := Prefix + base64.RawURLEncoding.EncodeToString(key[:])
	row.Digest = digest(token)
	if err = s.Store.Create(row); err != nil {
		return "", nil, err
	}
	if err = s.Audit(row, view.Username, requestID, true); err != nil {
		_ = s.Store.Revoke(row.ID, now)
		return "", nil, err
	}
	return token, row, nil
}

func (s *Service) Authenticate(token string) (*View, error) {
	if len(token) != len(Prefix)+base64.RawURLEncoding.EncodedLen(32) || !strings.HasPrefix(token, Prefix) {
		return nil, ErrDenied
	}
	row, err := s.Store.Lookup(digest(token))
	if err != nil {
		return nil, ErrDenied
	}
	return s.validate(row, false, s.Now().UTC())
}

func (s *Service) End(v *View, requestID string) error {
	if err := s.Store.Revoke(v.Session.ID, s.Now().UTC()); err != nil {
		return err
	}
	return s.Audit(v.Session, v.Username, requestID, false)
}
