package service

import (
	"context"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/khaingminhtun/express-bus-microservices/pkg/httpx"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/domain"
	"github.com/khaingminhtun/express-bus-microservices/services/auth-admin-service/internal/core/ports"
)

const maxAvatarSize = 5 * 1024 * 1024

type ProfileService struct {
	store   ports.Store
	storage ports.Storage
	bucket  string
}

func NewProfileService(store ports.Store, storage ports.Storage, bucket string) *ProfileService {
	return &ProfileService{store: store, storage: storage, bucket: bucket}
}

// Local Myanmar mobile numbers use the 09 prefix. Store them and international
// numbers as a leading plus followed by digits.
func normalizePhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(raw)
	switch {
	case strings.HasPrefix(phone, "09"):
		phone = "+95" + phone[1:]
	case strings.HasPrefix(phone, "00"):
		phone = "+" + phone[2:]
	case strings.HasPrefix(phone, "959"):
		phone = "+" + phone
	}
	if len(phone) < 9 || len(phone) > 16 || phone[0] != '+' || phone[1] == '0' {
		return "", domain.ValidationField("phone", "Enter a Myanmar mobile number or an international number with its country code.")
	}
	for _, digit := range phone[1:] {
		if digit < '0' || digit > '9' {
			return "", domain.ValidationField("phone", "Enter a Myanmar mobile number or an international number with its country code.")
		}
	}
	return phone, nil
}

func fillProfile(user *domain.User, name, phone string) {
	if strings.TrimSpace(user.FullName) == "" {
		user.FullName = name
	}
	if user.Phone == "" {
		user.Phone = phone
	}
}

func (s *ProfileService) Me(ctx context.Context, id string) (domain.Profile, error) {
	var profile domain.Profile
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		var err error
		profile.User, err = activeUser(tx, id)
		return err
	})
	if err != nil {
		return domain.Profile{}, httpx.Wrap("read user profile", err)
	}
	if profile.AvatarObjectKey != "" {
		profile.AvatarURL, err = s.storage.PresignGetURL(ctx, s.bucket, profile.AvatarObjectKey, presignTTL)
	}
	return profile, httpx.Wrap("presign avatar download", err)
}

func avatarPrefix(id string) string { return "avatars/" + id + "/" }

func (s *ProfileService) UploadURL(ctx context.Context, id, contentType string, size int64) (domain.Upload, error) {
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif", "image/avif":
	default:
		return domain.Upload{}, domain.ValidationField("content_type", "Use JPEG, PNG, WebP, GIF, or AVIF.")
	}
	if size <= 0 || size > maxAvatarSize {
		return domain.Upload{}, domain.ValidationField("content_length", "Avatar size must be between 1 byte and 5 MiB.")
	}
	if err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		_, err := activeUser(tx, id)
		return err
	}); err != nil {
		return domain.Upload{}, httpx.Wrap("check avatar upload access", err)
	}
	objectID, err := uuid.NewV7()
	if err != nil {
		return domain.Upload{}, httpx.Wrap("generate avatar object ID", err)
	}
	key := avatarPrefix(id) + objectID.String()
	url, err := s.storage.PresignPutURL(ctx, s.bucket, key, contentType, size, presignTTL)
	if err != nil {
		return domain.Upload{}, httpx.Wrap("presign avatar upload", err)
	}
	return domain.Upload{ObjectKey: key, URL: url}, nil
}

func (s *ProfileService) Update(ctx context.Context, id string, update domain.ProfileUpdate) error {
	var phone string
	if update.Phone != nil {
		var err error
		phone, err = normalizePhone(*update.Phone)
		if err != nil {
			return err
		}
	}
	if update.AvatarObjectKey != nil {
		key := *update.AvatarObjectKey
		if !strings.HasPrefix(key, avatarPrefix(id)) || path.Clean(key) != key || strings.ContainsAny(key, "\\\x00") {
			return domain.ErrInvalidAvatarKey
		}
	}
	err := s.store.WithinTx(ctx, func(tx ports.Tx) error {
		user, err := activeUser(tx, id)
		if err != nil {
			return err
		}
		if update.FullName != nil {
			user.FullName = strings.TrimSpace(*update.FullName)
		}
		if update.Phone != nil {
			user.Phone = phone
		}
		if update.AvatarObjectKey != nil {
			user.AvatarObjectKey = *update.AvatarObjectKey
		}
		return tx.SaveUser(user)
	})
	return httpx.Wrap("update user profile", err)
}
