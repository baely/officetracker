package v1

import (
	"log/slog"
	"strings"

	"github.com/baely/officetracker/pkg/model"
)

// Limits on a feedback submission. Runes, not bytes.
const (
	maxFeedbackMessage = 4000
	maxFeedbackContact = 200
	maxFeedbackPage    = 200
)

// PostFeedback stores a piece of feedback or a bug report from the signed-in
// user.
func (i *Service) PostFeedback(req model.PostFeedbackRequest) (model.PostFeedbackResponse, error) {
	fb := req.Data
	fb.Message = strings.TrimSpace(fb.Message)
	fb.Contact = strings.TrimSpace(fb.Contact)
	fb.Page = strings.TrimSpace(fb.Page)

	switch fb.Kind {
	case model.FeedbackKindFeedback, model.FeedbackKindBug:
	default:
		return model.PostFeedbackResponse{}, &model.BadRequestError{Message: "Unknown feedback type"}
	}
	if fb.Message == "" {
		return model.PostFeedbackResponse{}, &model.BadRequestError{Message: "Message is required"}
	}
	if len([]rune(fb.Message)) > maxFeedbackMessage {
		return model.PostFeedbackResponse{}, &model.BadRequestError{Message: "Message is too long"}
	}
	if len([]rune(fb.Contact)) > maxFeedbackContact {
		return model.PostFeedbackResponse{}, &model.BadRequestError{Message: "Contact is too long"}
	}
	if runes := []rune(fb.Page); len(runes) > maxFeedbackPage {
		fb.Page = string(runes[:maxFeedbackPage])
	}

	if err := i.db.SaveFeedback(req.Meta.UserID, fb); err != nil {
		return model.PostFeedbackResponse{}, err
	}
	// The message itself stays in the database; the log only notes its arrival.
	slog.Info("feedback received", "kind", fb.Kind, "user_id", req.Meta.UserID)
	return model.PostFeedbackResponse{}, nil
}
