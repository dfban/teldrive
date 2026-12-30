package telegramstore

import (
	"context"
	"crypto/rand"
	"encoding/binary"

	"github.com/gotd/td/tg"
)

type ForwardPart struct {
	ChannelID int64
	MessageID int64
}

// ForwardParts preserves part order even when a file spans storage channels.
func (a *GotdAccount) ForwardParts(ctx context.Context, userID, target int64, parts []ForwardPart) (int, error) {
	if userID <= 0 || target <= 0 || len(parts) == 0 {
		return 0, ErrInvalidRequest
	}
	for _, p := range parts {
		if p.ChannelID <= 0 || p.MessageID <= 0 || p.MessageID > 1<<31-1 {
			return 0, ErrInvalidRequest
		}
	}
	sent := 0
	err := a.runner.Run(ctx, userID, OperationManage, func(ctx context.Context, api *tg.Client) error {
		dst, err := fullChannel(ctx, api, target)
		if err != nil {
			return err
		}
		if dst.ID != target || !canPost(dst) {
			return ErrInvalidChannel
		}
		peer := &tg.InputPeerChannel{ChannelID: target, AccessHash: dst.AccessHash}
		for sent < len(parts) {
			size := min(10, len(parts)-sent)
			// Keep the last two items together instead of leaving a singleton.
			if len(parts)-sent == 11 {
				size = 9
			}
			group := parts[sent : sent+size]
			if size == 1 {
				src, err := inputChannel(ctx, api, group[0].ChannelID)
				if err != nil {
					return err
				}
				var b [8]byte
				if _, err := rand.Read(b[:]); err != nil {
					return err
				}
				_, err = api.MessagesForwardMessages(ctx, &tg.MessagesForwardMessagesRequest{
					FromPeer: &tg.InputPeerChannel{ChannelID: src.ChannelID, AccessHash: src.AccessHash},
					ToPeer:   peer, ID: []int{int(group[0].MessageID)}, RandomID: []int64{int64(binary.BigEndian.Uint64(b[:]))},
				})
				if err != nil {
					return err
				}
			} else if err := sendAlbum(ctx, api, peer, group); err != nil {
				return err
			}
			sent += size
		}
		return nil
	})
	return sent, err
}

func sendAlbum(ctx context.Context, api *tg.Client, peer *tg.InputPeerChannel, parts []ForwardPart) error {
	bySource := make(map[int64][]tg.InputMessageClass)
	for _, p := range parts {
		bySource[p.ChannelID] = append(bySource[p.ChannelID], &tg.InputMessageID{ID: int(p.MessageID)})
	}
	items := make(map[ForwardPart]*tg.Message)
	for id, ids := range bySource {
		channel, err := fullChannel(ctx, api, id)
		if err != nil {
			return err
		}
		if channel.ID != id || channel.Noforwards {
			return ErrInvalidChannel
		}
		response, err := api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
			Channel: channel.AsInput(), ID: ids,
		})
		if err != nil {
			return err
		}
		messages, ok := response.AsModified()
		if !ok {
			return ErrMessageNotFound
		}
		for _, raw := range messages.GetMessages() {
			if m, ok := raw.(*tg.Message); ok && !m.Noforwards {
				items[ForwardPart{id, int64(m.ID)}] = m
			}
		}
	}
	req := &tg.MessagesSendMultiMediaRequest{Peer: peer}
	for _, p := range parts {
		m := items[p]
		if m == nil {
			return ErrMessageNotFound
		}
		doc, ok := messageDocument(m)
		if !ok {
			return ErrDocumentNotFound
		}
		var b [8]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		req.MultiMedia = append(req.MultiMedia, tg.InputSingleMedia{
			Media: &tg.InputMediaDocument{ID: &tg.InputDocument{
				ID: doc.ID, AccessHash: doc.AccessHash, FileReference: doc.FileReference,
			}},
			RandomID: int64(binary.BigEndian.Uint64(b[:])),
			Message:  m.Message, Entities: m.Entities,
		})
	}
	_, err := api.MessagesSendMultiMedia(ctx, req)
	return err
}
