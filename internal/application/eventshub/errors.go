package eventshub

import "errors"

var (
	ErrClosed         = errors.New("event hub closed")
	ErrNoTopics       = errors.New("at least one topic is required")
	ErrTooManyTopics  = errors.New("too many topics")
	ErrUnknownTopic   = errors.New("unknown topic")
	ErrDuplicateTopic = errors.New("duplicate topic")
)
