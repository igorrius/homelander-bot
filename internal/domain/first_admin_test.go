package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestFirstAdminProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	first := e.mkUser("+380500000099", admin, func(u *domain.User) { u.Source = domain.SourceBootstrap })
	ch := e.link(first, "999")
	second := e.mkUser("+380500000098", admin)
	if err := e.users.Disable(ctx, first.ID, actor(second)); !errors.Is(err, domain.ErrFirstAdmin) {
		t.Errorf("disable err = %v", err)
	}
	if err := e.roles.Unassign(ctx, first.ID, e.role(domain.RoleKeyAdmin).ID, actor(second)); !errors.Is(err, domain.ErrFirstAdmin) {
		t.Errorf("revoke err = %v", err)
	}
	if err := e.users.UnlinkChannel(ctx, first.ID, ch.ID, actor(second)); !errors.Is(err, domain.ErrFirstAdmin) {
		t.Errorf("unlink err = %v", err)
	}
	if got := e.get(first.ID); got.Status != domain.StatusActive || !got.IsAdministrator() {
		t.Errorf("first admin changed: %+v", got)
	}
	if err := e.users.Disable(ctx, second.ID, actor(first)); err != nil {
		t.Errorf("disable other admin = %v", err)
	}
}
