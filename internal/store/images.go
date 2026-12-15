package store

import (
	"context"
	"strings"
)

// The senders whose remote images the user said to show (ADR 0007). Their mail shows its
// images, minus trackers, when it is opened. The list stays on this machine, in the account's
// own database.

// ShowsImagesFrom says whether the user said to show the remote images in mail from address.
func (s *Store) ShowsImagesFrom(ctx context.Context, address string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM images_from WHERE address = ?`, strings.ToLower(address)).Scan(&n)
	return n > 0, err
}

// ShowImagesFrom says to show, or no longer to show, the remote images in mail from address.
func (s *Store) ShowImagesFrom(ctx context.Context, address string, show bool) error {
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" {
		return nil
	}
	query := `DELETE FROM images_from WHERE address = ?`
	if show {
		query = `INSERT INTO images_from (address) VALUES (?) ON CONFLICT DO NOTHING`
	}
	_, err := s.db.ExecContext(ctx, query, address)
	return err
}
