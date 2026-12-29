package chat

import (
	"context"

	"banyan/server/internal/platform/id"
)

// Poster lets another part of the server take part in chat as a member account.
type Poster struct{ routes *routes }

// OnMessage calls handle after each message that a person sends. handle must return at once.
func (p *Poster) OnMessage(handle func(workspaceID id.ID, message *MessageRecord)) {
	p.routes.onMessage = handle
}

// Post sends a message as actorID, with its live events and notifications.
func (p *Poster) Post(ctx context.Context, workspaceID, actorID id.ID, input SendInput) error {
	input.Online = p.routes.hub.Online(workspaceID)
	written, _, err := publish(ctx, p.routes, workspaceID, actorID, func(ctx context.Context) (*Written[MessageRecord], error) {
		return p.routes.store.SendMessage(ctx, workspaceID, actorID, input)
	})
	if err != nil {
		return err
	}
	PushChatMessage(p.routes.store.db, &written.Value)
	return nil
}

// OpenDm is the direct message of actorID and userID, new or not.
func (p *Poster) OpenDm(ctx context.Context, workspaceID, actorID, userID id.ID) (id.ID, error) {
	written, _, err := publish(ctx, p.routes, workspaceID, actorID, func(ctx context.Context) (*Written[ConversationRecord], error) {
		return p.routes.store.OpenDm(ctx, workspaceID, actorID, []id.ID{userID})
	})
	if err != nil {
		return id.ID{}, err
	}
	return written.Value.ID, nil
}
