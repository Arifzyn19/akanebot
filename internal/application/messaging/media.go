package messaging

import (
	"fmt"
	"strings"

	"github.com/akane-bot/akane/internal/whatsapp"
)

// MediaLimits is the allow-list and size policy for outbound attachments.
// Zero/absent entries reject that kind or MIME by default.
type MediaLimits struct {
	MaxBytes    map[whatsapp.MediaKind]int64
	AllowedMIME map[whatsapp.MediaKind]map[string]bool
}

// DefaultMediaLimits is deliberately conservative and explicit.
func DefaultMediaLimits() MediaLimits {
	return MediaLimits{
		MaxBytes: map[whatsapp.MediaKind]int64{
			whatsapp.MediaImage:    5 << 20,  // 5 MiB
			whatsapp.MediaVideo:    16 << 20, // 16 MiB
			whatsapp.MediaAudio:    16 << 20,
			whatsapp.MediaDocument: 16 << 20,
		},
		AllowedMIME: map[whatsapp.MediaKind]map[string]bool{
			whatsapp.MediaImage: {
				"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true,
			},
			whatsapp.MediaVideo: {
				"video/mp4": true, "video/3gpp": true,
			},
			whatsapp.MediaAudio: {
				"audio/mpeg": true, "audio/ogg": true, "audio/mp4": true, "audio/amr": true, "audio/wav": true,
			},
			whatsapp.MediaDocument: {
				"application/pdf": true, "text/plain": true, "text/csv": true,
				"application/zip": true, "application/json": true,
				"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
				"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       true,
			},
		},
	}
}

// Validate checks kind, MIME allow-list, payload presence and size cap.
func (l MediaLimits) Validate(m whatsapp.Media) error {
	if len(m.Data) == 0 {
		return fmt.Errorf("%w: empty payload", ErrInvalidMedia)
	}
	max, ok := l.MaxBytes[m.Kind]
	if !ok {
		return fmt.Errorf("%w: unsupported kind %q", ErrInvalidMedia, m.Kind)
	}
	if int64(len(m.Data)) > max {
		return fmt.Errorf("%w: %d bytes exceeds %d for %s", ErrMediaTooBig, len(m.Data), max, m.Kind)
	}

	mime := strings.ToLower(strings.TrimSpace(m.MIME))
	allowed, ok := l.AllowedMIME[m.Kind]
	if !ok || !allowed[mime] {
		return fmt.Errorf("%w: %q for %s", ErrMIME, mime, m.Kind)
	}

	if m.Kind == whatsapp.MediaDocument && strings.ContainsAny(m.FileName, `/\`) {
		return fmt.Errorf("%w: file name must not contain path separators", ErrInvalidMedia)
	}
	return nil
}
