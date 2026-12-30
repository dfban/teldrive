package telegramstore

import (
	"context"
	"errors"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

type forwardInvoker struct {
	posted []int
	groups []int
}

func (i *forwardInvoker) Invoke(_ context.Context, input bin.Encoder, output bin.Decoder) error {
	switch r := input.(type) {
	case *tg.ChannelsGetChannelsRequest:
		id := r.ID[0].(*tg.InputChannel).ChannelID
		channel := &tg.Channel{ID: id, Broadcast: true}
		channel.SetAdminRights(tg.ChatAdminRights{PostMessages: id == 99})
		output.(*tg.MessagesChatsBox).Chats = &tg.MessagesChats{Chats: []tg.ChatClass{channel}}
	case *tg.ChannelsGetMessagesRequest:
		msgs := &tg.MessagesChannelMessages{}
		for _, raw := range r.ID {
			id := raw.(*tg.InputMessageID).ID
			msgs.Messages = append(msgs.Messages, &tg.Message{ID: id, Noforwards: id == 777, Media: &tg.MessageMediaDocument{Document: &tg.Document{ID: int64(id)}}})
		}
		output.(*tg.MessagesMessagesBox).Messages = msgs
	case *tg.MessagesSendMultiMediaRequest:
		if r.Peer.(*tg.InputPeerChannel).ChannelID != 99 {
			return errors.New("wrong target")
		}
		i.groups = append(i.groups, len(r.MultiMedia))
		for _, m := range r.MultiMedia {
			i.posted = append(i.posted, int(m.Media.(*tg.InputMediaDocument).ID.(*tg.InputDocument).ID))
		}
		output.(*tg.UpdatesBox).Updates = &tg.Updates{}
	case *tg.MessagesForwardMessagesRequest:
		if r.ToPeer.(*tg.InputPeerChannel).ChannelID != 99 || len(r.RandomID) != len(r.ID) {
			return errors.New("invalid forward")
		}
		i.posted = append(i.posted, r.ID...)
		output.(*tg.UpdatesBox).Updates = &tg.Updates{}
	default:
		return errors.New("unexpected RPC")
	}
	return nil
}

func TestForwardParts(t *testing.T) {
	fake := new(forwardInvoker)
	account, err := NewGotdAccount(channelSelectionRunner{api: tg.NewClient(fake)})
	if err != nil {
		t.Fatal(err)
	}
	parts := []ForwardPart{{1, 42}, {1, 43}, {2, 7}}
	if _, err := account.ForwardParts(context.Background(), 1, 98, parts); !errors.Is(err, ErrInvalidChannel) || len(fake.posted) != 0 {
		t.Fatalf("unauthorized forward: %v", err)
	}
	n, err := account.ForwardParts(context.Background(), 1, 99, parts)
	if err != nil || n != 3 || len(fake.posted) != 3 || fake.posted[0] != 42 || fake.posted[1] != 43 || fake.posted[2] != 7 {
		t.Fatalf("forwarded %v (%d), error %v", fake.posted, n, err)
	}
	if len(fake.groups) != 1 || fake.groups[0] != 3 {
		t.Fatal(fake.groups)
	}
	many := make([]ForwardPart, 21)
	for i := range many {
		many[i] = ForwardPart{1, int64(i + 1)}
	}
	fake.groups = nil
	n, err = account.ForwardParts(context.Background(), 1, 99, many)
	if err != nil || n != 21 || len(fake.groups) != 3 || fake.groups[0] != 10 || fake.groups[1] != 9 || fake.groups[2] != 2 {
		t.Fatalf("groups: %v, err: %v", fake.groups, err)
	}
	n, err = account.ForwardParts(context.Background(), 1, 99, []ForwardPart{{1, 42}, {1, 777}})
	if err == nil || n != 0 || len(fake.groups) != 3 {
		t.Fatal("protected message was sent")
	}
	n, err = account.ForwardParts(context.Background(), 1, 99, parts[:1])
	if err != nil || n != 1 || len(fake.groups) != 3 {
		t.Fatal("single forward failed", err)
	}
}
