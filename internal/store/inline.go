package store

import "context"

// InlineOf reads the images a kept message's body shows, with the bytes of those fetched.
func (s *Store) InlineOf(ctx context.Context, id string) ([]Inline, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.cid, i.type, i.attachment, i.data
		FROM inline i JOIN messages m USING (message) WHERE m.id = ? ORDER BY i.cid`, id)
	if err != nil {
		return nil, err
	}
	var list []Inline
	for rows.Next() {
		var in Inline
		if err := rows.Scan(&in.CID, &in.Type, &in.Attachment, &in.Data); err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, in)
	}
	return list, closeRows(rows)
}

// KeepInline keeps the bytes of an image a message's body shows, once fetched.
func (s *Store) KeepInline(ctx context.Context, id, cid string, data []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE inline SET data = ?
		WHERE cid = ? AND message = (SELECT message FROM messages WHERE id = ?)`, data, cid, id)
	return err
}
