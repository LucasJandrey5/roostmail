package providers

import (
	"context"
	"errors"
	"roostmail/backend/internal/inboxes"
	"testing"
)

func TestConfiguredInboxReservesConnectionBeforeDiscovery(t *testing.T) {
	s, _, actor := fixture(t)
	ctx := context.Background()
	owner := save(t, s, actor, "re_owner_fixture")
	other := save(t, s, actor, "re_other_fixture")
	name, address := "Sales", "sales@example.test"
	box, err := inboxes.NewService(s.db).Create(ctx, actor, inboxes.Input{ConnectionID: &owner.ID, Name: &name, Address: &address})
	if err != nil {
		t.Fatal(err)
	}
	remote := Mailbox{RemoteID: "remote-sales", Address: address, Name: "Discovered name"}
	if _, err = s.LinkMailbox(ctx, actor, other.ID, 1, remote); !errors.Is(err, errCode("provider_conflict")) {
		t.Fatal("configured inbox stolen", err)
	}
	linked, err := s.LinkMailbox(ctx, actor, owner.ID, 1, remote)
	if err != nil || linked.InboxID != box.ID {
		t.Fatal("owner failed to discover its configured inbox", err)
	}
	if _, err = s.db.Exec(ctx, `UPDATE mail_sources SET connection_id=$2::uuid WHERE inbox_id=$1::uuid`, box.ID, other.ID); err == nil {
		t.Fatal("database accepted another connection")
	}
	var retained string
	if err = s.db.QueryRow(ctx, `SELECT name FROM inboxes WHERE id=$1::uuid`, box.ID).Scan(&retained); err != nil || retained != name {
		t.Fatal("discovery renamed configured inbox", err)
	}
}
